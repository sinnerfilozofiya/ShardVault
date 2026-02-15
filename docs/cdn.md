# CDN Integration Strategy

This document describes how to expose ShardVault object storage through a CDN for production: public read paths, private buckets via signed URLs, cache behavior, and abuse mitigation.

## 1. Overview

- **Origin**: The Media Service (or MinIO API behind it) is the origin. Clients never talk to MinIO directly from the public internet; they use presigned URLs or the Media Service API.
- **Public read**: For immutable, public assets (e.g. avatars, emoji), configure the CDN to cache GETs by path. Origin returns `Cache-Control` and the object is served from the edge.
- **Private read**: For user-specific or sensitive content, the Media Service issues **presigned GET URLs** with short expiry. The CDN can cache per-URL (each URL is unique due to signature and expiry) or pass through to origin.

## 2. Public Read via CDN

### Origin configuration

- Point CDN origin to the **Media Service** (e.g. `https://media.example.com`) or to an internal MinIO gateway that only serves GET when the request includes a valid presigned URL or path-based token.
- Recommended: Use the Media Service as the only public entrypoint. For “public” paths (e.g. `/v1/public/objects/{path}`), the Media Service checks permissions and returns a **redirect** to a presigned URL, or the CDN is configured to cache by path and the Media Service responds with `Cache-Control` and the object stream (proxy to MinIO).

### Cache-Control

Set `Cache-Control` on object metadata and/or when generating responses:

- **Immutable public assets** (e.g. emoji, stickers): `public, max-age=31536000, immutable`
- **User content that may change** (e.g. profile picture): `public, max-age=3600` or `private, max-age=3600`
- **Private/signed**: `private, max-age=0` or short `max-age` so the CDN does not cache across users

The Media Service can set these when storing metadata (e.g. in PostgreSQL) and return them in response headers when serving or when generating presigned URLs (via response-content-disposition and response-cache-control in S3 presign options where supported).

### CDN configuration (conceptual)

- **Cache key**: By path (e.g. `/v1/public/objects/bucket/key`) for public; by full URL for signed GETs if you want per-URL caching.
- **Origin request policy**: Forward necessary headers (e.g. `Host`, `Authorization` if you validate at origin).
- **TTL**: Respect `Cache-Control` from origin; override only if needed for compliance.

## 3. Private Bucket and Signed URLs

- All buckets in MinIO are **private** (no public read). Access is only via presigned URLs or IAM.
- The Media Service generates **presigned GET** URLs with configurable expiry (e.g. 1 hour). The client (or CDN) uses the URL to fetch the object from MinIO (or from CDN if CDN is configured to use the presigned URL as origin and cache per-URL).
- **Presigned PUT**: For uploads, the Media Service generates short-lived presigned PUT (or multipart part) URLs; clients upload directly to MinIO. Optionally, the CDN can be in front of MinIO for uploads (many CDNs support PUT and forward to origin); otherwise, clients hit MinIO (or an upload endpoint) directly.

## 4. Go Code: Presigned URLs

Presigned URLs are generated in the Media Service using the MinIO Go SDK (GET/PUT) and query params for multipart part uploads.

### Download (GET)

- **Location**: `internal/media/presign.go` — `PresignDownload(ctx, bucket, key)`.
- **Usage**: Handler looks up object metadata and permissions, then calls `PresignDownload` and returns the URL to the client. Client (or CDN) uses the URL to GET the object from MinIO.

### Upload (PUT)

- **Location**: `internal/media/presign.go` — `PresignUpload(ctx, bucket, key, opts)` with optional `ContentType`.
- **Usage**: Handler validates size/type, then returns the presigned PUT URL. Client uploads with `PUT url` and optional `Content-Type` header.

### Multipart part

- **Location**: `internal/media/presign.go` — `PresignPart(ctx, bucket, key, uploadID, partNumber)`.
- **Usage**: Used by the multipart flow to issue presigned URLs for each part (resumable uploads). Query params `uploadId` and `partNumber` are included in the presigned URL.

### Configuration

- **Presign TTLs**: `PRESIGN_UPLOAD_TTL` (e.g. 15m), `PRESIGN_DOWNLOAD_TTL` (e.g. 1h). Loaded in `internal/config/config.go`.

## 5. Cache-Control in the Service

- Store desired `Cache-Control` per object or per bucket in metadata (e.g. in PostgreSQL). When generating a presigned GET, some S3 implementations allow adding `response-cache-control` to the presigned URL so that the response from MinIO includes that header; if supported, set it there.
- Alternatively, serve the object through the Media Service (stream from MinIO to client) and set `Cache-Control` on the response. Then the CDN caches based on the Media Service response.

## 6. Large File Streaming

- MinIO supports **Range** requests. For large files, clients can send `Range: bytes=0-` or partial ranges. The CDN should pass `Range` to the origin and either cache by range or stream through without caching for very large files.
- Presigned GET URLs work with Range: the client adds the `Range` header to the same presigned URL.

## 7. Protecting Against Abuse

- **Rate limiting**: Apply rate limits (per user or per IP) on the Media Service endpoints that generate presigned URLs (upload and download). This prevents abuse of presign generation.
- **Short expiry**: Keep presigned URL TTLs short (e.g. 15 minutes for upload, 1 hour for download) to limit replay.
- **Bucket policy**: Ensure no public read on buckets; all access via presigned URLs or IAM.
- **Optional WAF**: Put a WAF in front of the CDN or the Media Service to block known bad patterns and limit request rates.

## 8. Recommended CDN Setup Summary

1. **Origin**: Media Service (and/or MinIO only for internal or upload path).
2. **Public content**: Path-based caching with `Cache-Control` from origin; immutable assets with long `max-age`.
3. **Private content**: Presigned GET URLs generated by the Media Service; CDN can cache per-URL or pass through.
4. **Upload**: Presigned PUT/multipart from Media Service; clients upload to MinIO (or to CDN if it supports PUT to origin).
5. **Abuse**: Rate limit presign endpoints, short TTLs, private buckets, optional WAF.

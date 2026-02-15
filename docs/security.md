# Production Hardening Checklist

Use this checklist to harden ShardVault (MinIO + Media Service) for production.

## 1. TLS

- [ ] **MinIO**: Serve MinIO over TLS. Terminate TLS at an Ingress in front of MinIO, or configure MinIO with server certificates (e.g. from a Kubernetes Secret). Internal pod-to-pod traffic can use cluster-internal TLS or a trusted network.
- [ ] **Media Service**: Serve the Media Service over TLS (Ingress or sidecar). Do not expose it on plain HTTP in production.
- [ ] **Encryption in transit**: Ensure client → CDN → origin and application → MinIO use TLS everywhere.

## 2. Internal vs External Endpoints

- [ ] **MinIO**: Expose MinIO only on internal ClusterIP (or within the cluster network). Do not expose MinIO API directly to the public internet. External access only via the Media Service (presigned URLs) or via a dedicated gateway with auth.
- [ ] **Media Service**: This is the only public API for presigned URLs and upload/download flows. Put it behind an Ingress with TLS and optional WAF.

## 3. Network Policies

- [ ] **Default deny**: Use Kubernetes NetworkPolicies to deny all ingress/egress to the namespace by default.
- [ ] **MinIO**: Allow ingress only from the Media Service (and optional admin/console) to MinIO API (port 9000) and console (9001 if enabled). Allow MinIO pods to talk to each other (distributed mode).
- [ ] **Media Service**: Allow ingress from Ingress controller or load balancer; egress to MinIO and PostgreSQL.

## 4. Bucket Policies and IAM

- [ ] **Buckets**: All buckets **private**. No public read/write. Access only via presigned URLs or IAM.
- [ ] **MinIO IAM**: Create a dedicated service account (or use root only for bootstrap) for the Media Service with a minimal policy: read/write only to the required bucket(s). Do not use root credentials in production for the app.
- [ ] **Bucket policy**: Explicitly deny public access if supported; allow only the service account and presigned access.

## 5. Credentials

- [ ] **Secrets**: Load MinIO credentials (and DB DSN) from environment or mounted Kubernetes Secrets. Never commit credentials to the repo.
- [ ] **Rotation**: Plan for credential rotation; use short-lived credentials or a secret manager where possible.
- [ ] **Media Service**: Use `MINIO_ACCESS_KEY`/`MINIO_SECRET_KEY` (or `MINIO_ROOT_USER`/`MINIO_ROOT_PASSWORD`) from a Secret; same for `DATABASE_DSN`.

## 6. Rate Limiting

- [ ] **Presign endpoints**: Apply rate limiting (per user or per IP) on upload-url, download-url, and multipart init/part-url endpoints to prevent abuse.
- [ ] **Implementation**: Use Ingress annotations (e.g. nginx rate limit) or middleware in the Media Service.

## 7. Audit Logging

- [ ] **MinIO**: Enable MinIO audit (webhook or log) for bucket/object operations if required for compliance.
- [ ] **Media Service**: Log presign generation, delete, and multipart init/complete (without logging full URLs or secrets). Use structured logging (e.g. slog) and ship logs to a central store.

## 8. Encryption at Rest

- [ ] **MinIO**: Use MinIO SSE-S3 or SSE-KMS for server-side encryption at rest, and/or rely on underlying storage encryption (e.g. EBS encryption, encrypted PVCs).
- [ ] **PostgreSQL**: Use encryption at rest for the database (e.g. provider-managed encryption).

## 9. Encryption in Transit

- [ ] **All links**: TLS for client → CDN, CDN → origin, Media Service → MinIO, Media Service → PostgreSQL. No plain HTTP in production.

## 10. Security Headers and WAF

- [ ] **Headers**: Set security headers (e.g. X-Content-Type-Options, CSP) on the Media Service or at the Ingress.
- [ ] **WAF**: Optional WAF in front of the CDN or Ingress to block known bad patterns and limit request rates.

## 11. Minimal Permissions

- [ ] **Service account**: Media Service uses a MinIO user with only the minimum permissions (read/write to the media bucket; no admin).
- [ ] **DB user**: Use a dedicated DB user with only the required table permissions (SELECT, INSERT, UPDATE, DELETE on objects and multipart_uploads; no DDL).

## 12. Checklist Summary

| Area              | Action |
|-------------------|--------|
| TLS               | MinIO and Media Service over TLS; encryption in transit everywhere |
| Exposure          | MinIO internal only; Media Service is the only public API |
| Network policies  | Deny by default; allow only required paths (Media → MinIO, etc.) |
| Buckets           | All private; access via presigned URLs or IAM |
| Credentials       | From env/Secret; no credentials in repo; plan rotation |
| Rate limiting     | On presign and upload completion endpoints |
| Audit             | MinIO audit + Media Service logging |
| Encryption at rest| MinIO SSE and/or storage encryption; DB encryption |
| IAM               | Minimal service account for Media Service |

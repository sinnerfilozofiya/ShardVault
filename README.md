# ShardVault

ShardVault is a production-grade, distributed, S3-compatible object storage system built for Kubernetes. It supports horizontal scaling, erasure coding, and multi-node clustering for high availability and durability. Designed for large-scale real-time platforms (Discord-like), it integrates with CDNs, supports presigned URLs, multipart and resumable uploads, and secure object storage.

## Components

- **MinIO cluster** (Helm): Distributed MinIO with erasure coding, 4–8 nodes, PersistentVolumes, anti-affinity, and health probes.
- **Media Service** (Go): API that issues presigned upload/download URLs, stores object metadata in PostgreSQL, validates size/type, supports multipart and resumable uploads, and deletes objects safely.

## Quick Start

### Deploy MinIO (Kubernetes)

**Easiest (single pod, e.g. minikube):**
```bash
kubectl create namespace shardvault
helm install shardvault-minio deploy/helm/shardvault-minio -n shardvault -f deploy/helm/shardvault-minio/values-standalone.yaml
```

**Light distributed (4 pods):**
```bash
kubectl create namespace shardvault
helm install shardvault-minio deploy/helm/shardvault-minio -n shardvault
```

Use `values-production.yaml` for production (6+ replicas, larger storage, required anti-affinity).

### Run Media Service (Go)

Copy the example env file, set required values, then run:

```bash
cp .env.example .env
# Edit .env: MINIO_ENDPOINT, MINIO_ACCESS_KEY, MINIO_SECRET_KEY, DATABASE_DSN
export $(grep -v '^#' .env | xargs)
go run ./cmd/mediaservice
```

See [.env.example](.env.example) for all options and [docs/getting-started.md](docs/getting-started.md) for Helm, .env, and monitoring.

API: `POST /upload-url`, `POST /upload/confirm`, `GET /download-url`, `DELETE /object`, and multipart: `POST /multipart/init`, `POST /multipart/part-url`, `POST /multipart/complete`, `POST /multipart/abort`. Health: `GET /health`.

**Test UI:** With the media service running, open **http://localhost:8080/** in a browser to upload images and view them by key.

**Benchmark:** Run load tests against the media service (upload flow and download-url). See [docs/benchmarking.md](docs/benchmarking.md). Example: `go run ./cmd/benchmark -uploads 100 -concurrency 4`

## Documentation

- [Architecture](docs/architecture.md) — Storage design, MinIO, erasure coding, K8s topology.
- [CDN Integration](docs/cdn.md) — Public/private access, presigned URLs, cache-control, abuse mitigation.
- [Operations](docs/operations.md) — Replication, scaling, failure handling, backups, rolling upgrades.
- [Security](docs/security.md) — Production hardening checklist (TLS, network policies, IAM, rate limiting, audit).

## Repository Layout

- `cmd/mediaservice/` — Media Service entrypoint.
- `internal/config/` — Configuration (env).
- `internal/media/` — Handlers, presign, multipart, delete, validation.
- `internal/minioclient/` — MinIO client and health.
- `internal/s3client/` — AWS S3 client (MinIO endpoint) for multipart APIs.
- `internal/repository/` — PostgreSQL metadata and migrations.
- `deploy/helm/shardvault-minio/` — Helm chart for distributed MinIO.

## License

See repository license file.

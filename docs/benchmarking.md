# Benchmarking ShardVault

How to run benchmarks for the media service and (optionally) MinIO storage.

## 1. Media service benchmark (Go tool)

A small CLI in `cmd/benchmark` hits the media service API: **upload flow** (presign → PUT → confirm) and **download-url** (GET presigned URL). It reports throughput (ops/s) and latency percentiles (p50, p95, p99).

### Prerequisites

- Media service running (e.g. `go run ./cmd/mediaservice` with MinIO and Postgres).
- Base URL (default `http://localhost:8080`).

### Upload benchmark

Full upload cycle: request presigned URL → PUT object to MinIO → confirm with media service.

```bash
# 100 uploads, 4 concurrent workers, 10 KB payload (default)
go run ./cmd/benchmark -base http://localhost:8080 -uploads 100

# Larger payload and more concurrency
go run ./cmd/benchmark -base http://localhost:8080 -uploads 200 -concurrency 8 -size 102400

# Run for 30 seconds instead of a fixed count
go run ./cmd/benchmark -base http://localhost:8080 -uploads 1 -concurrency 8 -duration 30s
```

### Download-URL benchmark

Measures only GET `/download-url` (presign generation). You need an existing object key.

```bash
# First upload one object (or use a key you know exists)
go run ./cmd/benchmark -base http://localhost:8080 -uploads 1 -key-prefix bench/

# Then benchmark download-url for that key (use the key from upload output or bench/sample)
go run ./cmd/benchmark -base http://localhost:8080 -downloads 500 -concurrency 10 bench/1739123456789-0
```

Or pass the key as first positional argument:

```bash
go run ./cmd/benchmark -base http://localhost:8080 -downloads 200 images/photo.jpg
```

### All options

| Flag | Description | Default |
|------|-------------|---------|
| `-base` | Media service base URL | `http://localhost:8080` |
| `-concurrency` | Concurrent workers | `4` |
| `-uploads` | Number of upload cycles (0 = skip) | `0` |
| `-downloads` | Number of download-url requests (0 = skip) | `0` |
| `-size` | Payload size in bytes for uploads | `10240` (10 KB) |
| `-key-prefix` | Object key prefix for uploads | `bench/` |
| `-user` | User ID for API | `bench-user` |
| `-duration` | Run for this duration (e.g. `30s`) | (off) |

### Example output

```
--- Upload benchmark (presign -> PUT -> confirm), size=10240 bytes, concurrency=4 ---
Completed: 100 uploads in 12.34s, 8.1 uploads/s, 0 errors
Latency ms: p50=45 p95=120 p99=180
```

---

## 2. MinIO storage benchmark (warp / s3bench)

To measure **raw MinIO** throughput (without the media service), use MinIO’s own tools.

### MinIO Warp

[warp](https://github.com/minio/warp) is MinIO’s S3 benchmark. Run it against your MinIO endpoint (e.g. via port-forward).

```bash
# Port-forward MinIO if it’s in Kubernetes
kubectl port-forward -n shardvault svc/shardvault-minio 9000:9000

# Mixed GET/PUT benchmark, 4 clients, 1-minute run
warp mixed --host localhost:9000 --access-key minioadmin --secret-key minioadmin --duration 1m --concurrent 4
```

### s3bench

Generic S3 benchmark; point it at your MinIO endpoint and bucket for PUT/GET throughput and latency.

---

## 3. What to look for

- **Media service:** uploads/s and download-url req/s; p50/p95/p99 latency. If latency grows with concurrency, tune DB pool size, MinIO client, or add more media service replicas.
- **MinIO (warp/s3bench):** object throughput and bandwidth. If you’re bottlenecked on storage, add nodes/drives or use faster disks.
- **End-to-end:** run the Go benchmark with increasing `-concurrency` and `-size` to find where throughput flattens or errors appear.

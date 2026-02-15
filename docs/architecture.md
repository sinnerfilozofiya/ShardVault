# ShardVault Architecture

ShardVault is a production-grade, distributed, S3-compatible object storage system for large-scale real-time communication platforms (Discord-like). This document describes the storage architecture, deployment model, and system design.

## 1. Storage Architecture Overview

### 1.1 Why MinIO

- **S3 API compatibility**: Full S3 API subset; AWS SDK for Go and MinIO Go SDK work without custom adapters. CDN and tooling integrate directly.
- **Kubernetes-native**: Official Helm chart and Operator support; designed for StatefulSets and PersistentVolumeClaims.
- **Erasure coding built-in**: EC is core to MinIO—no separate replication layer. Better space efficiency than N-way replication at similar durability.
- **Single binary, Go-friendly**: Simple operations and aligns with the Go media service layer.

**Alternatives considered**: Ceph (RGW) is more complex and better when block/FS are needed in the same cluster. SeaweedFS and Garage are lighter but have less mature S3 ecosystems for Discord-like scale.

### 1.2 Distributed MinIO Internals

- **Distributed mode**: MinIO is started with multiple *drives* (mount paths). Each server process can serve multiple drives; the set of all drives across all nodes forms one logical *pool*.
- **Erasure set**: Per object, data is split into *data* and *parity* shards. Each erasure set is one object’s worth of shards spread across different drives (and nodes). MinIO uses deterministic placement so no single node holds all shards of an object.
- **No external metadata store**: MinIO uses on-disk format and in-memory state only; no etcd/Consul. Consistency is achieved by **strict quorum**: a majority of drives in an erasure set must acknowledge writes.
- **Gateway mode** is not used; we use **distributed server mode** only.

### 1.3 Erasure Coding vs Replication

| Aspect       | Erasure coding (e.g. EC:4)              | N-way replication              |
| ------------ | ---------------------------------------- | ------------------------------ |
| Space        | 4 data + 2 parity ≈ 1.5x                 | 3-way = 3x                     |
| Durability   | Tolerates 2 drive/node failures per set  | Tolerates N-1 replica failures |
| Read repair  | Reconstruct from parity                  | Copy from healthy replica      |
| Write load   | Higher (encode + write N shards)         | Lower (write N copies)         |
| Best for     | Large objects, cost/durability balance   | Very low latency, simple ops   |

For a Discord-like platform (images, videos, attachments), **erasure coding** is recommended.

### 1.4 Shard Layout and Sizing

- **Erasure set size**: **EC:4** (4 data + 2 parity) or **EC:8** (8 data + 4 parity). More parity increases failure tolerance and requires more nodes.
- **Rule**: Total number of *drives* in the pool must be a multiple of the erasure set size (e.g. 6 for EC:4, 12 for EC:8).
- **Recommendation**: Start with **EC:4** (6 drives minimum). For 4–8 nodes: 1–2 drives per node (e.g. 6 nodes × 1 drive, or 4 nodes × 2 drives).

### 1.5 Scaling Nodes

- **Expand pool**: Add new server pools (new sets of drives). Existing data is not re-sharded; new writes use expanded capacity. Use the same erasure set size in the new pool.
- **Horizontal scaling**: Add a new pool (new `MINIO_SERVER_URL`) and use site or bucket replication to spread load.

### 1.6 Split-Brain Prevention

- **Quorum**: Write quorum = (N/2)+1 drives per erasure set. If fewer than quorum are available, writes fail; no divergent writes.
- **Deployment**: One MinIO process per node; pod anti-affinity so replicas are on different nodes; PersistentVolumes for stable drive identity.
- **No shared storage**: Each node uses local or network-attached disks (PVCs), not a single NFS volume.

### 1.7 Failure Recovery

- **Drive failure**: EC allows reads and repair from remaining shards. Replace drive and run healing (`mc admin heal` or heal-on-read).
- **Node failure**: If quorum remains, cluster stays writable. Replace node, attach new PVC(s), re-add to pool.
- **Multiple failures**: If failures exceed parity (e.g. 3 in EC:4), objects in affected sets are lost. Mitigate with sufficient parity, multiple nodes, and backup/replication.

### 1.8 Network Requirements

- **Latency**: Low, stable inter-node latency (same AZ or region).
- **Bandwidth**: Size for peak write throughput × (data + parity) and read-repair traffic.
- **Ports**: MinIO API (9000), console (9001); pod-to-pod access on these ports.

## 2. Kubernetes Deployment Model

- **StatefulSet**: One pod per MinIO “node”; each pod has one or more PVCs (drives). Headless Service provides stable DNS (`minio-0.minio-headless`, etc.).
- **Single StatefulSet**: All pods form one distributed cluster via `MINIO_SERVER_URL` listing all peers.
- **Storage**: One PVC per drive per pod; StorageClass with `volumeBindingMode: WaitForFirstConsumer`; consider `Retain` reclaim policy for production.
- **Anti-affinity**: Spread pods across nodes (`topologyKey: kubernetes.io/hostname`).
- **Probes**: Readiness/liveness on `/minio/health/live` (or `/minio/health/ready`). Rolling updates with at most one pod down at a time to preserve quorum.

See [deploy/helm/shardvault-minio/](../../deploy/helm/shardvault-minio/) for the Helm chart.

## 3. High Availability and Data Durability

- **EC:4**: 4 data + 2 parity → tolerate 2 failures per set; minimum 6 drives.
- **EC:8**: 8 data + 4 parity → tolerate 4 failures; minimum 12 drives.
- **Quorum**: Write requires strict majority of shards; read requires at least data shards (e.g. 4 of 6 for EC:4).
- **Backup**: Application-level (PostgreSQL metadata + object store); object-level (MinIO mirror or bucket replication to another cluster/bucket).
- **Cross-region**: MinIO bucket replication (async) for DR and read distribution.

## 4. Component Diagram

```mermaid
flowchart LR
  subgraph clients [Clients]
    WebApp[Web/Mobile]
  end
  subgraph edge [Edge]
    CDN[CDN]
  end
  subgraph app [Application Layer]
    MediaSvc[Media Service]
  end
  subgraph storage [Storage]
    MinIO[MinIO Cluster]
  end
  subgraph data [Data]
  PG[(PostgreSQL)]
  end
  WebApp --> CDN
  WebApp --> MediaSvc
  CDN --> MediaSvc
  MediaSvc --> MinIO
  MediaSvc --> PG
```

## 5. Data Flow

- **Upload**: Client requests presigned upload URL from Media Service → Media Service validates, stores metadata in PostgreSQL, returns presigned PUT/multipart URL → Client uploads directly to MinIO (or via CDN if configured).
- **Download**: Client requests download URL → Media Service checks permissions, looks up metadata, returns presigned GET URL → Client (or CDN) fetches from MinIO.
- **Delete**: Client calls Media Service delete → Media Service soft-deletes in DB and calls MinIO DeleteObject.

## 6. References

- [Operations](operations.md) — Replication, scaling, failure handling.
- [CDN Integration](cdn.md) — Presigned URLs, cache-control, CDN strategy.
- [Security](security.md) — Production hardening checklist.

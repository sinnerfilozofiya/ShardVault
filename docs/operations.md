# Operations: Replication, Scaling, and Failure Handling

This document covers how to add capacity, replicate between sites, and handle failures for the ShardVault MinIO cluster and Media Service.

## 1. Erasure Coding and Quorum

- **Erasure set**: MinIO splits each object into data + parity shards (e.g. EC:4 = 4 data + 2 parity). Total drives in the pool must be a multiple of 4, 6, 8, 10, or 12.
- **Write quorum**: A write succeeds only when a **majority** of shards in the set are written (e.g. 4 of 6 for EC:4). If fewer than quorum are available, writes fail; no split-brain.
- **Read**: Any subset with at least **data shards** (e.g. 4 of 6) can serve a read. Below that, the object is unreadable until repair.
- **Failure tolerance**: With EC:4 you can lose up to **2** drives (or nodes) per erasure set; with EC:8, up to **4**.

## 2. Adding Capacity (Single Pool)

### More drives in the same pool

- MinIO supports **expanding** by adding new **server pools** (new sets of drives). Existing data is **not** re-sharded; new writes use the expanded capacity.
- Add a new pool with the same erasure set size (e.g. another 6 or 8 drives). Follow MinIO docs for “expand” (new `MINIO_SERVER_URL` or new pool join).
- In Kubernetes: add more StatefulSet replicas and/or more PVCs per pod so that the **total drive count** is still valid (multiple of 4, 6, 8, etc.). If you add a second pool, you must configure MinIO to join the new nodes/pool (see MinIO documentation for your version).

### Scaling the Media Service

- The Media Service is stateless. Scale by increasing the number of replicas (Deployment) and load-balancing traffic. No change to MinIO required.

## 3. Replication Strategy

### Bucket replication (async)

- Use **MinIO bucket replication** to replicate one bucket to another (same cluster or different cluster/region). Configure in MinIO (Console or `mc admin`). Replication is **async**; typical lag is seconds to minutes.
- Use for DR and for read distribution: write to primary, replicate to DR or to a second region; reads can be served from the replica.

### Cross-region

- Deploy a second MinIO cluster in another region. Configure bucket replication from the primary bucket to a bucket on the secondary cluster. Application can route reads to the nearest region (e.g. via DNS or API gateway) and use the local MinIO for presigned URLs.

## 4. Failure Handling

### Drive failure

- Erasure coding allows reads and **heal-on-read** from remaining shards. Replace the failed drive (e.g. new PVC and re-attach to the pod, or replace the node).
- Run **heal** to repair: `mc admin heal myminio` or MinIO’s built-in healing. MinIO can also heal on read.

### Node failure

- If **quorum** is still available (e.g. 4 of 6 nodes up for EC:4), the cluster remains writable. Replace the failed node: remove the pod/node from the StatefulSet, create a new pod (and new PVCs if needed), and ensure `MINIO_SERVER_URL` still lists all current nodes. For a single StatefulSet, replacing the pod with the same ordinal and new PVCs may require MinIO “expand” or “replace” procedures; see MinIO docs.

### Multiple failures beyond parity

- If more than **parity** drives (or nodes) fail in the same erasure set (e.g. 3 failures in EC:4), **objects in that set are lost**. Mitigation: use EC:8 for higher tolerance, spread nodes across AZs, and use **bucket replication** to a second cluster for critical data.

### Recovery procedure (high level)

1. Identify failed drive(s) or node(s).
2. If quorum is lost: restore from backup (bucket replication target or mirror) and/or replace nodes and reattach storage.
3. If quorum is present: replace failed drive/node, run healing, and verify cluster health.

## 5. Rolling Upgrades

- **MinIO**: Use StatefulSet rolling update with **maxUnavailable: 0** or update **one pod at a time** so that quorum is never lost (e.g. for 6 nodes with EC:4, never take more than 2 nodes down at once; ideally one at a time).
- **Media Service**: Standard rolling deploy; no quorum constraints.

## 6. Backup

- **Application-level**: PostgreSQL holds object metadata; back up PostgreSQL regularly. Object store can be repopulated from metadata + re-upload if needed (expensive).
- **Object-level**: Use **MinIO mirror** (`mc mirror`) or **bucket replication** to a separate bucket or cluster. Schedule mirrors or use continuous replication for critical buckets.
- **Snapshot**: If using cloud block storage (e.g. EBS) for PVCs, take volume snapshots. Restore by creating new PVCs from snapshots and re-joining the cluster (procedure must be documented and tested).

## 7. Monitoring and Alerts

- Monitor MinIO cluster health (e.g. MinIO Prometheus metrics), drive/node availability, and quorum. Alert when a node or drive is down or when write/read errors spike.
- Monitor Media Service: latency, presign and upload/download errors, DB and MinIO connectivity (health endpoint).

## 8. Multi-Region / DR

- **Active-passive**: Primary cluster in one region; replicate to DR cluster. On failover, repoint DNS (and Media Service config) to the DR MinIO endpoint.
- **Active-active**: Two (or more) clusters; writes go to local cluster; bucket replication keeps them in sync. Route reads to nearest region (latency-based or geo DNS). Document failover and reverse-replication steps for DR.

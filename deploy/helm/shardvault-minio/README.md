# ShardVault MinIO Helm Chart

Distributed MinIO (S3-compatible) for ShardVault. Defaults are light so it runs on minikube.

## Requirements

- Kubernetes >= 1.21
- Total drives (replicaCount × drivesPerNode) must be 4, 6, 8, 10, or 12 for erasure sets (e.g. 4 or 6).

## Install (get running quickly)

**Option 1 – Single pod (easiest, no distributed mode):**
```bash
helm install shardvault-minio ./shardvault-minio -n shardvault --create-namespace -f deploy/helm/shardvault-minio/values-standalone.yaml
```

**Option 2 – Default (4 pods, light, distributed):**
```bash
helm install shardvault-minio ./shardvault-minio -n shardvault --create-namespace
```

With custom values:
```bash
helm install shardvault-minio ./shardvault-minio -n shardvault -f my-values.yaml
```

## Configuration

| Parameter | Description | Default |
| --------- | ----------- | ------- |
| replicaCount | Number of MinIO pods (nodes) | 4 (use 1 with values-standalone.yaml) |
| drivesPerNode | PVCs (drives) per pod | 1 |
| existingSecret | Secret name for rootUser/rootPassword (keys: rootUser, rootPassword) | "" |
| storageClass | StorageClass for PVCs | "" (default) |
| persistence.size | Size per drive | 1Gi |
| antiAffinity | required / preferred / none | preferred |
| networkPolicy.enabled | Restrict traffic to MinIO | false |

## Production

- Set `existingSecret` to a Secret containing `rootUser` and `rootPassword`. Do not use minio.auth in values.
- Use a StorageClass with `reclaimPolicy: Retain` for data PVCs.
- Keep replicaCount × drivesPerNode >= 6 for EC:4. Rolling upgrade with maxUnavailable 0 or one pod at a time.

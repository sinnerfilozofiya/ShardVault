# Getting Started: Helm, .env, and Monitoring

## 1. Example .env file

The Media Service reads configuration from **environment variables**. Use the example file as a template:

```bash
cp .env.example .env
# Edit .env and set at least:
#   - MINIO_ENDPOINT, MINIO_ACCESS_KEY, MINIO_SECRET_KEY (or MINIO_ROOT_USER / MINIO_ROOT_PASSWORD)
#   - DATABASE_DSN
```

**Required:**

- **MINIO_ENDPOINT** – MinIO API URL (in Kubernetes: `http://shardvault-minio.shardvault.svc.cluster.local:9000`).
- **MINIO_ACCESS_KEY** / **MINIO_SECRET_KEY** – Same values as the MinIO Helm secret (`rootUser` / `rootPassword`). Can use **MINIO_ROOT_USER** / **MINIO_ROOT_PASSWORD** instead.
- **MINIO_BUCKET** – Bucket name (e.g. `shardvault`).
- **DATABASE_DSN** – PostgreSQL connection string (e.g. `postgres://user:pass@host:5432/dbname?sslmode=disable`).

**Load .env and run:**

```bash
export $(grep -v '^#' .env | xargs)
go run ./cmd/mediaservice
```

On Windows (PowerShell): set each variable from .env manually or use a script that reads .env and sets env vars.

**MinIO in minikube, media service on your machine:** the hostname `minio` or `shardvault-minio` only resolves inside the cluster. Either port-forward MinIO to localhost and use `MINIO_ENDPOINT=localhost:9000` in `.env`, or run the media service inside the cluster. Example:

```bash
# Terminal 1: forward MinIO API to localhost
kubectl port-forward -n shardvault svc/shardvault-minio 9000:9000

# Terminal 2: .env with MINIO_ENDPOINT=localhost:9000, then
export $(grep -v '^#' .env | xargs)
go run ./cmd/mediaservice
```

---

## 2. What is Helm?

**Helm** is the “package manager” for Kubernetes. Instead of applying many raw YAML files by hand, you use a **Chart** (a packaged app with templates and default values).

- **Chart** – A folder (e.g. `deploy/helm/shardvault-minio/`) containing:
  - `Chart.yaml` – name, version
  - `values.yaml` – default settings (replicas, image, storage size, etc.)
  - `templates/` – Kubernetes YAML templates that use those values

- **Install** – Helm turns the chart + your values into real Kubernetes resources (StatefulSet, Services, Secrets, etc.) and applies them:

  ```bash
  helm install shardvault-minio deploy/helm/shardvault-minio -n shardvault --create-namespace
  ```

  **Minikube / get running:** use `-f deploy/helm/shardvault-minio/values-standalone.yaml` for a single MinIO pod (no distributed mode), or use the default install (4 pods, light resources) which runs on one node with `antiAffinity: preferred`.

- **Upgrade** – Change values and upgrade:

  ```bash
  helm upgrade shardvault-minio deploy/helm/shardvault-minio -n shardvault -f my-values.yaml
  ```

- **Uninstall** – Remove the release and its resources:

  ```bash
  helm uninstall shardvault-minio -n shardvault
  ```

So: **Helm = install/upgrade/rollback of your MinIO (or any) app on Kubernetes with one command**, instead of editing many YAML files yourself.

---

## 3. Monitoring your MinIO and Kubernetes resources

You can monitor the same way you monitor “resources and services” you created: see what’s running, if it’s healthy, and how much CPU/memory it uses.

### 3.1 Basic Kubernetes commands (pods, services, resources)

These work for **any** namespace; use `-n shardvault` for MinIO.

**List pods (your “servers” for MinIO):**

```bash
kubectl get pods -n shardvault
```

You should see `shardvault-minio-0`, `shardvault-minio-1`, … (one per replica). Check `STATUS` (Running) and `READY` (e.g. 1/1).

**List services (how you reach MinIO):**

```bash
kubectl get svc -n shardvault
```

You’ll see something like `shardvault-minio` (API) and `shardvault-minio-headless` (used by the StatefulSet).

**See resource usage (CPU/memory) of those pods:**

```bash
kubectl top pods -n shardvault
```

Shows live CPU and memory per pod. (Requires a metrics server in the cluster.)

**Describe a pod (events, state, restarts):**

```bash
kubectl describe pod shardvault-minio-0 -n shardvault
```

**View logs of one MinIO pod:**

```bash
kubectl logs -n shardvault shardvault-minio-0 -f
```

**List PersistentVolumeClaims (storage used by MinIO):**

```bash
kubectl get pvc -n shardvault
```

**One-liner: pods + their node and status:**

```bash
kubectl get pods -n shardvault -o wide
```

### 3.2 Kubernetes Dashboard (GUI)

If you want a **web UI** to see the same things (pods, services, deployments, events):

1. Install the official Kubernetes Dashboard (see [Kubernetes docs](https://kubernetes.io/docs/tasks/access/application-cluster/web-ui-dashboard/)).
2. Access it (often via `kubectl proxy` or your cloud’s ingress).
3. In the dashboard you can:
   - Select namespace `shardvault`
   - See **Workloads** → Pods (your MinIO pods), StatefulSets, etc.
   - See **Storage** → PersistentVolumeClaims
   - See **Discovery and Load Balancing** → Services
   - Click a resource to see details, events, and logs

So you **monitor Kubernetes for MinIO** the same way you monitor other resources: **pods = “servers”**, **services = “entrypoints”**, **PVCs = “disks”**.

### 3.3 MinIO Console (MinIO’s own UI)

MinIO has a built-in **Console** (port 9001) for storage-specific monitoring:

- Buckets, objects, usage
- Server/drive health
- Configuration

If you enabled it in Helm (`console.enabled: true`), you can port-forward and open in browser:

```bash
kubectl port-forward -n shardvault svc/shardvault-minio 9001:9001
# Open http://localhost:9001 and log in with MinIO root user / password
```

So:

- **Kubernetes (kubectl / Dashboard)** → monitor **pods, services, CPU/memory, PVCs, logs, events**.
- **MinIO Console** → monitor **buckets, objects, and MinIO server/drive health**.

### 3.4 Optional: Prometheus + Grafana

For **graphs and alerts** (CPU, memory, disk, request rates over time):

- **Prometheus** – scrapes metrics (many clusters already have it).
- **Grafana** – dashboards on top of Prometheus (and others).

MinIO exposes Prometheus metrics. You’d:

1. Add a ServiceMonitor or scrape config so Prometheus scrapes MinIO’s metrics endpoint.
2. Import or create a Grafana dashboard for MinIO.

This is optional; **kubectl + Dashboard + MinIO Console** are enough to “monitor the resources and services you created” for MinIO on Kubernetes.

---

## Quick reference

| What you want to see        | Command or tool                          |
|----------------------------|------------------------------------------|
| Pods (MinIO “servers”)     | `kubectl get pods -n shardvault`         |
| Services                   | `kubectl get svc -n shardvault`         |
| CPU/Memory usage           | `kubectl top pods -n shardvault`        |
| Logs                       | `kubectl logs -n shardvault shardvault-minio-0 -f` |
| Storage (PVCs)             | `kubectl get pvc -n shardvault`         |
| Events / why pod failed    | `kubectl describe pod <name> -n shardvault` |
| GUI for K8s resources      | Kubernetes Dashboard (namespace shardvault) |
| MinIO buckets/health       | MinIO Console (port 9001, port-forward)  |

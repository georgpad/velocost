# VeloCost

**Real-time, multi-cloud Kubernetes FinOps without the PromQL bottlenecks.**

VeloCost replaces Prometheus/PromQL cardinality limits with a lightweight Go in-cluster agent streaming binary Protobuf telemetry over gRPC into a central ClickHouse OLAP FinOps Engine and a high-density Next.js + ECharts dashboard.

![VeloCost FinOps Command Center](docs/screenshots/01-overview.jpg)

---

## Dashboard Screenshots

### Cost Allocation Explorer
Slice costs across all 12 Kubernetes cluster components (`Namespace`, `Workload`, `Controller Kind`, `Service`, `Pod`, `Container`, `Node`, `Instance Type`, `Zone`, `Storage Class`, `Capacity`, `Cluster`) with explicit **Idle Slack** attribution and custom time windows.

![Cost Allocation Explorer](docs/screenshots/02-allocations.jpg)

### Clusters & Node Topology
Multi-cloud cluster health, Spot/Reserved/Autopilot/On-Prem capacity mix, interactive CPU-vs-Memory-vs-Cost utilization matrix, and live node hardware inventory.

![Clusters & Node Topology](docs/screenshots/03-clusters.png)

### GPU & AI FinOps Intelligence
NVIDIA DCGM telemetry across H100, A100, L4, and A10G fleets — SM utilization, VRAM saturation, live power draw (kW), and idle GPU waste detection.

![GPU & AI FinOps Intelligence](docs/screenshots/04-gpu-finops.jpg)

### Workload Rightsizing Engine
Native ClickHouse P50 / P95 / P99 quantile analysis across Conservative, Balanced, and Aggressive profiles with copy-ready GitOps YAML diffs and `kubectl patch` commands.

![Workload Rightsizing Engine](docs/screenshots/05-rightsizing.jpg)

### Cost & Egress Anomaly Detection
Automated rolling 24h baseline vs real-time burn-rate anomaly alerts for compute spikes and cross-AZ / internet egress surges.

![Cost & Egress Anomaly Detection](docs/screenshots/06-anomalies.png)

### Cloud Pricing & Live Rate Sync
Instant-on-deploy + monthly automatic live cloud pricing sync (AWS, Azure, GCP) persisted in ClickHouse across pod restarts, plus custom rate cards and FOCUS 1.0 CSV export.

![Cloud Pricing & Live Rate Sync](docs/screenshots/07-pricing.jpg)

---

## Architecture

```text
+-------------------------------------------------------------------+
|                   TARGET CLUSTERS (EKS, GKE, AKS, On-Prem)        |
|                                                                   |
|  [Kubelet / cAdvisor] ---> +-------------------+                  |
|  [Kubernetes API] -------> |  Go Cluster Agent | (eBPF optional)  |
|  [DCGM Exporter (GPU)] --> +---------+---------+                  |
+--------------------------------------|----------------------------+
                                       | gRPC / Protobuf (TLS)
                                       v
+-------------------------------------------------------------------+
|                     CENTRAL FINOPS ENGINE                         |
|                                                                   |
|  +------------------+    +-------------------+    +------------+  |
|  | Ingestion API    | -> |   ClickHouse DB   | <- | Cloud Sync |  |
|  | (Go gRPC Server) |    | (Time-Series/OLAP)|    | (FOCUS/API)|  |
|  +------------------+    +---------+---------+    +------------+  |
|                                    |                              |
|                          +---------v---------+                    |
|                          | Allocation Engine |                    |
|                          | & Rightsizer      |                    |
|                          +---------+---------+                    |
|                                    | REST API (/api/v1)           |
|                          +---------v---------+                    |
|                          |   Next.js Web UI  |                    |
|                          +-------------------+                    |
+-------------------------------------------------------------------+
```

## Project Layout

```text
velocost/
├── agent/                  # Lightweight in-cluster collector (Go: client-go, DCGM, gRPC + multi-cluster simulator)
├── engine/                 # Core allocation math, ClickHouse OLAP schema, gRPC ingestion & REST API (Go)
├── ui/                     # Next.js 15 + Tailwind CSS + ECharts 5 FinOps dashboard
├── deploy/
│   └── helm/velocost/      # Production Helm chart for deploying Agent, Engine, and UI
├── ee/                     # Enterprise extension hooks (SSO/OIDC, FOCUS billing reconciliation, PR bots)
├── docker-compose.yml      # Local full-stack environment (ClickHouse + Engine + Simulated Fleet + UI)
└── README.md
```

## Key Capabilities

- **Sub-50ms Multi-Dimensional Cost Allocation**: Slice costs by all 12 Kubernetes cluster components (`namespace`, `controller`, `controller_kind`, `service`, `pod`, `container`, `node`, `instance_type`, `zone`, `storage_class`, `capacity_type`, `cluster`) across CPU, Memory, GPU, Persistent Volumes, Cross-AZ / Internet Egress, and explicit Node Idle Slack — with custom From–To date ranges and configurable auto-refresh.
- **Deep Cluster & Node Topology**: Inspect per-node utilization scatter plots, Spot/Reserved/On-Demand/Owned capacity mix, architecture (`amd64` / `arm64`), Kubelet version, OS image, pod density, and live DCGM hardware power & VRAM telemetry.
- **Dedicated GPU & AI FinOps**: Monitor NVIDIA H100, A100, L4, and A10G fleets with SM utilization, VRAM saturation, DCGM wattage, and automatic idle GPU waste detection.
- **Native ClickHouse P50 / P95 / P99 Rightsizing**: Switch between Conservative, Balanced, and Aggressive risk profiles to flag over-provisioned workloads, OOM/throttling risks, and idle GPUs — complete with copy-ready GitOps YAML diffs and `kubectl patch` commands.
- **Automated Cost & Egress Anomaly Detection**: Continuously compares recent burn rates against rolling 24h baselines per workload and flags compute or network egress spikes.
- **Cloud Rate Cards & FOCUS 1.0 Export**: Multi-cloud AWS, GCP, Azure, and On-Prem Bare Metal pricing catalog with live custom rate-card overrides, carbon footprint estimates (`gCO2e`), and one-click FinOps FOCUS 1.0 CSV export.

---

## Quick Start (Local Stack via Docker Compose)

### Option A — Demo Simulator Mode (instant 4-cluster live telemetry)

Start ClickHouse, the Go FinOps Engine, the multi-cluster live simulator agent (EKS, GKE AI, AKS EU, On-Prem Bare Metal with 24h backfill), and the Next.js + ECharts UI:

```bash
docker compose up --build -d
```

### Option B — Stream Real Data from Your Own Kubernetes Cluster Locally

Mount your local `~/.kube/config` to scrape real Nodes, Pods, PVCs, Kubelet `/stats/summary` (or `metrics-server`), and DCGM GPU metrics:

```bash
VELOCOST_CLUSTER_ID=my-cluster docker compose -f docker-compose.yml -f docker-compose.k8s.yml up --build -d
```

Once running:
- **Web Dashboard**: http://localhost:3000
- **Engine REST API**: http://localhost:8080/api/v1/overview
- **Engine Health**: http://localhost:8080/healthz
- **gRPC Telemetry Endpoint**: `localhost:9090`
- **ClickHouse HTTP Interface**: http://localhost:8123

## Deploying to a Real Kubernetes Cluster via ArgoCD

1. Push this repo to GitHub (`main` branch) — `.github/workflows/release.yml` automatically builds and publishes multi-arch (`amd64`/`arm64`) images to `ghcr.io/georgpad/velocost-{agent,engine,ui}:latest`. *(Make the GHCR packages public or add `global.imagePullSecrets` in `values.yaml`.)*
2. Apply the ArgoCD Application manifest:

```bash
kubectl apply -f deploy/argocd/application.yaml
```

ArgoCD deploys **ClickHouse** (`StatefulSet` + PVC), **VeloCost Engine**, **VeloCost UI**, and the **VeloCost Agent** (with RBAC for Kubelet `/stats/summary`, `metrics.k8s.io`, Nodes, Pods, and PVCs). Provider (`aws`/`gcp`/`azure`/`onprem`) and region are auto-detected from your nodes.

To add **additional spoke clusters** reporting into your central VeloCost Engine, deploy only the agent:

```bash
helm upgrade --install velocost-agent ./deploy/helm/velocost \
  --namespace velocost --create-namespace \
  --set clickhouse.enabled=false \
  --set engine.enabled=false \
  --set ui.enabled=false \
  --set agent.clusterId="eks-prod-us-east-1" \
  --set agent.engineGrpcAddr="velocost-grpc.example.com:9090"
```

## REST API Reference

| Endpoint | Description |
| --- | --- |
| `GET /healthz` | Engine & ClickHouse liveness check |
| `GET /api/v1/overview?window=24h&cluster=all` | Executive KPIs, time-series, and spend distributions |
| `GET /api/v1/clusters?window=24h` | Connected cluster health, telemetry flags, and burn rates |
| `GET /api/v1/clusters/{id}/details?window=24h` | Deep cluster view with node inventory & namespace breakdown |
| `GET /api/v1/allocations?window=24h&aggregate=namespace` | Multi-dimensional OLAP cost allocation query |
| `GET /api/v1/nodes?window=24h&cluster=all` | Cross-cluster node hardware & cost explorer |
| `GET /api/v1/gpu?window=24h&cluster=all` | GPU fleet DCGM metrics & per-workload GPU efficiency |
| `GET /api/v1/rightsizing?window=24h&profile=balanced` | P50/P95/P99 rightsizing recommendations + YAML/`kubectl` patches |
| `GET /api/v1/anomalies?window=7d` | Detected cost & network egress anomalies |
| `POST /api/v1/anomalies/{id}/ack` | Acknowledge an anomaly |
| `GET /api/v1/pricing` / `POST /api/v1/pricing` | List or override cloud & on-prem rate cards |
| `GET /api/v1/export/focus?window=24h` | Download FinOps FOCUS 1.0 CSV report |

## License

VeloCost is licensed under the **Apache License 2.0** — see [LICENSE](./LICENSE) and [NOTICE](./NOTICE) for full terms and attribution requirements.

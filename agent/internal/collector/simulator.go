package collector

import (
	"fmt"
	"math"
	"math/rand"
	"time"

	telemetryv1 "github.com/velocost/velocost/agent/gen/telemetry/v1"
)

type simNodeSpec struct {
	Name         string
	Zone         string
	InstanceType string
	CapacityType string
	Arch         string
	OSImage      string
	KubeletVer   string
	CPUCap       float64
	MemCapGiB    float64
	GPUCount     uint32
	GPUModel     string
	GPUMemGiB    float64
}

type simWorkloadSpec struct {
	NodeName       string
	Namespace      string
	ControllerKind string
	ControllerName string
	ContainerName  string
	Replicas       int
	Team           string
	Env            string
	CPUReq         float64
	CPULim         float64
	CPUUseRatio    float64 // average usage/request ratio
	MemReqGiB      float64
	MemLimGiB      float64
	MemUseRatio    float64
	GPUReq         float64
	GPUUtilBase    float64
	GPUVRAMGiB     float64
	PVGiB          float64
	PVClass        string
	CrossAZMBHr    float64
	EgressMBHr     float64
	SpikeRecent    bool // injects realistic anomaly spike in recent 2 hours
	EgressSpike    bool // injects network egress spike in recent 2 hours
}

type simClusterSpec struct {
	Info      *telemetryv1.ClusterInfo
	Nodes     []simNodeSpec
	Workloads []simWorkloadSpec
}

// FleetSimulator produces realistic multi-cloud cluster telemetry (EKS, GKE, AKS, On-Prem)
// with diurnal traffic patterns, over/under-provisioning, idle GPUs, and cost anomalies.
type FleetSimulator struct {
	clusters []simClusterSpec
	rng      *rand.Rand
}

func NewFleetSimulator() *FleetSimulator {
	return &FleetSimulator{
		clusters: buildFleetSpecs(),
		rng:      rand.New(rand.NewSource(42)),
	}
}

func (s *FleetSimulator) GenerateAt(ts time.Time, windowSec uint32, isRecentSpikeWindow bool) []*telemetryv1.TelemetryBatch {
	batches := make([]*telemetryv1.TelemetryBatch, 0, len(s.clusters))
	hourAngle := (float64(ts.Hour()) + float64(ts.Minute())/60.0) / 24.0 * 2.0 * math.Pi
	diurnal := 0.85 + 0.22*math.Sin(hourAngle-1.2) // realistic day/night load curve

	const gib = 1024.0 * 1024.0 * 1024.0
	const mib = 1024.0 * 1024.0
	hours := float64(windowSec) / 3600.0

	for _, cl := range s.clusters {
		nodeCPUUse := make(map[string]float64)
		nodeMemUse := make(map[string]uint64)
		nodePods := make(map[string]uint32)
		nodeGPUUtilSum := make(map[string]float64)
		nodeGPUCountUsed := make(map[string]float64)
		nodeGPUVRAM := make(map[string]uint64)
		nodeGPUModel := make(map[string]string)

		for _, n := range cl.Nodes {
			nodeGPUModel[n.Name] = n.GPUModel
		}

		containers := make([]*telemetryv1.ContainerMetric, 0, 64)
		var totalPods uint32

		for _, w := range cl.Workloads {
			replicas := w.Replicas
			if w.SpikeRecent && isRecentSpikeWindow {
				replicas = int(math.Ceil(float64(w.Replicas) * 1.9))
			}

			for r := 0; r < replicas; r++ {
				totalPods++
				nodePods[w.NodeName]++
				jitter := 0.90 + s.rng.Float64()*0.20

				cpuMult := diurnal * jitter
				if w.SpikeRecent && isRecentSpikeWindow {
					cpuMult *= 1.55
				}
				cpuUsage := math.Max(0.02, w.CPUReq*w.CPUUseRatio*cpuMult)
				if w.CPULim > 0 && cpuUsage > w.CPULim {
					cpuUsage = w.CPULim * 0.98
				}

				memJitter := 0.93 + s.rng.Float64()*0.14
				memUsageGiB := math.Max(0.05, w.MemReqGiB*w.MemUseRatio*memJitter)
				if w.MemLimGiB > 0 && memUsageGiB > w.MemLimGiB {
					memUsageGiB = w.MemLimGiB * 0.97
				}

				gpuUtil := 0.0
				var gpuMemBytes uint64
				if w.GPUReq > 0 {
					gpuUtil = math.Min(99.0, math.Max(2.0, w.GPUUtilBase*diurnal*jitter))
					gpuMemBytes = uint64(w.GPUVRAMGiB * (0.88 + s.rng.Float64()*0.12) * gib)
					nodeGPUUtilSum[w.NodeName] += gpuUtil * w.GPUReq
					nodeGPUCountUsed[w.NodeName] += w.GPUReq
					nodeGPUVRAM[w.NodeName] += gpuMemBytes
				}

				crossAZMB := w.CrossAZMBHr * hours * diurnal * jitter
				egressMB := w.EgressMBHr * hours * diurnal * jitter
				if w.EgressSpike && isRecentSpikeWindow {
					crossAZMB *= 3.8
					egressMB *= 4.6
				}

				nodeCPUUse[w.NodeName] += cpuUsage
				nodeMemUse[w.NodeName] += uint64(memUsageGiB * gib)

				podName := fmt.Sprintf("%s-%02d", w.ControllerName, r+1)
				if w.ControllerKind == "Deployment" {
					podName = fmt.Sprintf("%s-7d9f%x-%02d", w.ControllerName, (r+3)*17, r+1)
				}

				containers = append(containers, &telemetryv1.ContainerMetric{
					NodeName:               w.NodeName,
					Namespace:              w.Namespace,
					ControllerKind:         w.ControllerKind,
					ControllerName:         w.ControllerName,
					PodName:                podName,
					ContainerName:          w.ContainerName,
					CpuRequestCores:        w.CPUReq,
					CpuLimitCores:          w.CPULim,
					CpuUsageCores:          cpuUsage,
					MemRequestBytes:        uint64(w.MemReqGiB * gib),
					MemLimitBytes:          uint64(w.MemLimGiB * gib),
					MemUsageBytes:          uint64(memUsageGiB * gib),
					GpuRequest:             w.GPUReq,
					GpuUsagePct:            gpuUtil,
					GpuMemUsedBytes:        gpuMemBytes,
					GpuModel:               nodeGPUModel[w.NodeName],
					PvBytes:                uint64(w.PVGiB * gib),
					PvStorageClass:         w.PVClass,
					NetRxBytes:             uint64((crossAZMB + egressMB + 120*hours) * mib),
					NetTxBytes:             uint64((crossAZMB + egressMB + 80*hours) * mib),
					NetCrossAzBytes:        uint64(crossAZMB * mib),
					NetInternetEgressBytes: uint64(egressMB * mib),
					Labels: map[string]string{
						"app.kubernetes.io/name": w.ControllerName,
						"team":                   w.Team,
						"env":                    w.Env,
					},
				})
			}
		}

		var totalGPUs uint32
		nodes := make([]*telemetryv1.NodeMetric, 0, len(cl.Nodes))
		for _, n := range cl.Nodes {
			totalGPUs += n.GPUCount
			cpuAlloc := n.CPUCap * 0.94
			memAlloc := uint64(n.MemCapGiB * 0.92 * gib)

			cpuUse := math.Min(cpuAlloc*0.95, nodeCPUUse[n.Name]+0.35)
			memUse := nodeMemUse[n.Name] + uint64(math.Round(1.4*gib))
			if memUse > memAlloc {
				memUse = uint64(float64(memAlloc) * 0.94)
			}

			var gpuUtil, gpuPower float64
			if n.GPUCount > 0 {
				if used := nodeGPUCountUsed[n.Name]; used > 0 {
					gpuUtil = nodeGPUUtilSum[n.Name] / float64(n.GPUCount)
				}
				// Realistic DCGM power draw (idle ~65W + active up to ~480W per H100/A100, ~180W per L4/A10G)
				perGPUPeak := 350.0
				if n.GPUModel == "NVIDIA H100-80GB" {
					perGPUPeak = 580.0
				} else if n.GPUModel == "NVIDIA L4" || n.GPUModel == "NVIDIA A10G" {
					perGPUPeak = 175.0
				}
				gpuPower = float64(n.GPUCount) * (62.0 + (gpuUtil/100.0)*(perGPUPeak-62.0))
			}

			nodes = append(nodes, &telemetryv1.NodeMetric{
				NodeName:            n.Name,
				ProviderId:          fmt.Sprintf("%s:///%s/%s", cl.Info.Provider, n.Zone, n.Name),
				Region:              cl.Info.Region,
				Zone:                n.Zone,
				InstanceType:        n.InstanceType,
				CapacityType:        n.CapacityType,
				Architecture:        n.Arch,
				OsImage:             n.OSImage,
				KubeletVersion:      n.KubeletVer,
				CpuCapacityCores:    n.CPUCap,
				CpuAllocatableCores: cpuAlloc,
				CpuUsageCores:       cpuUse,
				MemCapacityBytes:    uint64(n.MemCapGiB * gib),
				MemAllocatableBytes: memAlloc,
				MemUsageBytes:       memUse,
				GpuCount:            n.GPUCount,
				GpuModel:            n.GPUModel,
				GpuUtilizationPct:   gpuUtil,
				GpuMemUsedBytes:     nodeGPUVRAM[n.Name],
				GpuMemTotalBytes:    uint64(n.GPUMemGiB * gib),
				GpuPowerWatts:       gpuPower,
				Ready:               true,
				PodCount:            nodePods[n.Name],
				Labels: map[string]string{
					"topology.kubernetes.io/zone":   n.Zone,
					"node.kubernetes.io/instance-type": n.InstanceType,
					"velocost.io/capacity-type":     n.CapacityType,
				},
			})
		}

		infoCopy := &telemetryv1.ClusterInfo{
			ClusterId:    cl.Info.ClusterId,
			DisplayName:  cl.Info.DisplayName,
			Provider:     cl.Info.Provider,
			Region:       cl.Info.Region,
			K8SVersion:   cl.Info.K8SVersion,
			AgentVersion: AgentVersion,
			DcgmEnabled:  cl.Info.DcgmEnabled,
			EbpfEnabled:  cl.Info.EbpfEnabled,
			NodeCount:    uint32(len(nodes)),
			PodCount:     totalPods,
			GpuCount:     totalGPUs,
			Labels:       cl.Info.Labels,
		}

		batches = append(batches, &telemetryv1.TelemetryBatch{
			Cluster:         infoCopy,
			TimestampUnixMs: ts.UTC().UnixMilli(),
			WindowSeconds:   windowSec,
			Nodes:           nodes,
			Containers:      containers,
		})
	}
	return batches
}

func buildFleetSpecs() []simClusterSpec {
	return []simClusterSpec{
		// 1. AWS EKS Production
		{
			Info: &telemetryv1.ClusterInfo{
				ClusterId:   "eks-prod-us-east-1",
				DisplayName: "EKS Production US-East",
				Provider:    "aws",
				Region:      "us-east-1",
				K8SVersion:  "v1.31.2-eks",
				DcgmEnabled: true,
				EbpfEnabled: true,
				Labels:      map[string]string{"env": "production", "tier": "tier-0"},
			},
			Nodes: []simNodeSpec{
				{Name: "ip-10-0-11-42.ec2.internal", Zone: "us-east-1a", InstanceType: "m6i.4xlarge", CapacityType: "reserved", Arch: "amd64", OSImage: "Bottlerocket 1.29", KubeletVer: "v1.31.2", CPUCap: 16, MemCapGiB: 64},
				{Name: "ip-10-0-12-19.ec2.internal", Zone: "us-east-1b", InstanceType: "m6i.4xlarge", CapacityType: "on-demand", Arch: "amd64", OSImage: "Bottlerocket 1.29", KubeletVer: "v1.31.2", CPUCap: 16, MemCapGiB: 64},
				{Name: "ip-10-0-14-88.ec2.internal", Zone: "us-east-1a", InstanceType: "c7g.4xlarge", CapacityType: "spot", Arch: "arm64", OSImage: "AL2023 ARM64", KubeletVer: "v1.31.2", CPUCap: 16, MemCapGiB: 32},
				{Name: "ip-10-0-15-91.ec2.internal", Zone: "us-east-1c", InstanceType: "c7g.4xlarge", CapacityType: "spot", Arch: "arm64", OSImage: "AL2023 ARM64", KubeletVer: "v1.31.2", CPUCap: 16, MemCapGiB: 32},
				{Name: "ip-10-0-20-104.ec2.internal", Zone: "us-east-1b", InstanceType: "r6i.4xlarge", CapacityType: "on-demand", Arch: "amd64", OSImage: "Bottlerocket 1.29", KubeletVer: "v1.31.2", CPUCap: 16, MemCapGiB: 128},
				{Name: "ip-10-0-30-77.ec2.internal", Zone: "us-east-1a", InstanceType: "g5.4xlarge", CapacityType: "on-demand", Arch: "amd64", OSImage: "AL2023 GPU", KubeletVer: "v1.31.2", CPUCap: 16, MemCapGiB: 64, GPUCount: 1, GPUModel: "NVIDIA A10G", GPUMemGiB: 24},
				{Name: "ip-10-0-40-12.ec2.internal", Zone: "us-east-1c", InstanceType: "p4d.24xlarge", CapacityType: "reserved", Arch: "amd64", OSImage: "AL2023 GPU", KubeletVer: "v1.31.2", CPUCap: 96, MemCapGiB: 1152, GPUCount: 8, GPUModel: "NVIDIA A100-SXM4-40GB", GPUMemGiB: 320},
			},
			Workloads: []simWorkloadSpec{
				{NodeName: "ip-10-0-11-42.ec2.internal", Namespace: "payments", ControllerKind: "Deployment", ControllerName: "payment-ledger", ContainerName: "ledger", Replicas: 4, Team: "fintech-core", Env: "production", CPUReq: 2.0, CPULim: 4.0, CPUUseRatio: 0.72, MemReqGiB: 6.0, MemLimGiB: 8.0, MemUseRatio: 0.76, PVGiB: 100, PVClass: "io2", CrossAZMBHr: 650, EgressMBHr: 120},
				{NodeName: "ip-10-0-12-19.ec2.internal", Namespace: "checkout", ControllerKind: "Deployment", ControllerName: "checkout-api", ContainerName: "api", Replicas: 5, Team: "fintech-core", Env: "production", CPUReq: 1.5, CPULim: 3.0, CPUUseRatio: 0.64, MemReqGiB: 4.0, MemLimGiB: 6.0, MemUseRatio: 0.68, CrossAZMBHr: 920, EgressMBHr: 480},
				{NodeName: "ip-10-0-20-104.ec2.internal", Namespace: "search-engine", ControllerKind: "StatefulSet", ControllerName: "elasticsearch-data", ContainerName: "es-node", Replicas: 3, Team: "platform-eng", Env: "production", CPUReq: 4.0, CPULim: 6.0, CPUUseRatio: 0.19, MemReqGiB: 28.0, MemLimGiB: 32.0, MemUseRatio: 0.28, PVGiB: 1200, PVClass: "gp3", CrossAZMBHr: 1800, EgressMBHr: 45},
				{NodeName: "ip-10-0-14-88.ec2.internal", Namespace: "data-pipeline", ControllerKind: "Deployment", ControllerName: "spark-executor", ContainerName: "executor", Replicas: 4, Team: "data-eng", Env: "production", CPUReq: 3.0, CPULim: 4.0, CPUUseRatio: 0.34, MemReqGiB: 6.0, MemLimGiB: 8.0, MemUseRatio: 0.42, CrossAZMBHr: 4200, EgressMBHr: 320},
				{NodeName: "ip-10-0-15-91.ec2.internal", Namespace: "data-pipeline", ControllerKind: "StatefulSet", ControllerName: "kafka-ingester", ContainerName: "ingester", Replicas: 3, Team: "data-eng", Env: "production", CPUReq: 1.5, CPULim: 4.0, CPUUseRatio: 0.96, MemReqGiB: 4.0, MemLimGiB: 8.0, MemUseRatio: 0.94, PVGiB: 500, PVClass: "gp3", CrossAZMBHr: 2900, EgressMBHr: 90},
				{NodeName: "ip-10-0-12-19.ec2.internal", Namespace: "observability", ControllerKind: "StatefulSet", ControllerName: "prometheus-thanos", ContainerName: "thanos", Replicas: 2, Team: "sre-infra", Env: "production", CPUReq: 2.0, CPULim: 4.0, CPUUseRatio: 0.52, MemReqGiB: 10.0, MemLimGiB: 16.0, MemUseRatio: 0.61, PVGiB: 800, PVClass: "gp3", CrossAZMBHr: 1500, EgressMBHr: 600, SpikeRecent: true},
				{NodeName: "ip-10-0-30-77.ec2.internal", Namespace: "ml-inference", ControllerKind: "Deployment", ControllerName: "fraud-scorer", ContainerName: "triton", Replicas: 1, Team: "ai-platform", Env: "production", CPUReq: 6.0, CPULim: 8.0, CPUUseRatio: 0.58, MemReqGiB: 24.0, MemLimGiB: 32.0, MemUseRatio: 0.65, GPUReq: 1, GPUUtilBase: 69.0, GPUVRAMGiB: 16.5, CrossAZMBHr: 380, EgressMBHr: 65},
				{NodeName: "ip-10-0-40-12.ec2.internal", Namespace: "ml-inference", ControllerKind: "Deployment", ControllerName: "embeddings-v2", ContainerName: "vllm-embed", Replicas: 4, Team: "ai-platform", Env: "production", CPUReq: 8.0, CPULim: 12.0, CPUUseRatio: 0.62, MemReqGiB: 64.0, MemLimGiB: 96.0, MemUseRatio: 0.58, GPUReq: 2, GPUUtilBase: 76.0, GPUVRAMGiB: 58.0, CrossAZMBHr: 840, EgressMBHr: 140},
				{NodeName: "ip-10-0-11-42.ec2.internal", Namespace: "kube-system", ControllerKind: "Deployment", ControllerName: "coredns", ContainerName: "coredns", Replicas: 2, Team: "sre-infra", Env: "production", CPUReq: 0.5, CPULim: 1.0, CPUUseRatio: 0.44, MemReqGiB: 0.5, MemLimGiB: 1.0, MemUseRatio: 0.48},
			},
		},
		// 2. GCP GKE AI / LLM Cluster
		{
			Info: &telemetryv1.ClusterInfo{
				ClusterId:   "gke-ai-us-central1",
				DisplayName: "GKE AI & LLM Platform",
				Provider:    "gcp",
				Region:      "us-central1",
				K8SVersion:  "v1.31.3-gke.1050",
				DcgmEnabled: true,
				EbpfEnabled: true,
				Labels:      map[string]string{"env": "ai-prod", "accelerator": "h100"},
			},
			Nodes: []simNodeSpec{
				{Name: "gke-ai-h100-pool-01", Zone: "us-central1-a", InstanceType: "a3-highgpu-8g", CapacityType: "reserved", Arch: "amd64", OSImage: "COS 117 GPU", KubeletVer: "v1.31.3", CPUCap: 208, MemCapGiB: 1872, GPUCount: 8, GPUModel: "NVIDIA H100-80GB", GPUMemGiB: 640},
				{Name: "gke-ai-l4-pool-01", Zone: "us-central1-b", InstanceType: "g2-standard-16", CapacityType: "spot", Arch: "amd64", OSImage: "COS 117 GPU", KubeletVer: "v1.31.3", CPUCap: 16, MemCapGiB: 64, GPUCount: 1, GPUModel: "NVIDIA L4", GPUMemGiB: 24},
				{Name: "gke-ai-l4-pool-02", Zone: "us-central1-c", InstanceType: "g2-standard-16", CapacityType: "on-demand", Arch: "amd64", OSImage: "COS 117 GPU", KubeletVer: "v1.31.3", CPUCap: 16, MemCapGiB: 64, GPUCount: 1, GPUModel: "NVIDIA L4", GPUMemGiB: 24},
				{Name: "gke-ai-cpu-pool-01", Zone: "us-central1-a", InstanceType: "n2-standard-16", CapacityType: "on-demand", Arch: "amd64", OSImage: "COS 117", KubeletVer: "v1.31.3", CPUCap: 16, MemCapGiB: 64},
				{Name: "gke-ai-cpu-pool-02", Zone: "us-central1-b", InstanceType: "e2-standard-8", CapacityType: "spot", Arch: "amd64", OSImage: "COS 117", KubeletVer: "v1.31.3", CPUCap: 8, MemCapGiB: 32},
			},
			Workloads: []simWorkloadSpec{
				{NodeName: "gke-ai-h100-pool-01", Namespace: "llm-serving", ControllerKind: "Deployment", ControllerName: "vllm-llama3-70b", ContainerName: "vllm", Replicas: 2, Team: "ai-platform", Env: "ai-prod", CPUReq: 24.0, CPULim: 32.0, CPUUseRatio: 0.71, MemReqGiB: 180.0, MemLimGiB: 256.0, MemUseRatio: 0.74, GPUReq: 2, GPUUtilBase: 82.0, GPUVRAMGiB: 142.0, CrossAZMBHr: 1200, EgressMBHr: 860},
				{NodeName: "gke-ai-h100-pool-01", Namespace: "training-jobs", ControllerKind: "Job", ControllerName: "rlhf-finetune-idle", ContainerName: "trainer", Replicas: 2, Team: "ai-platform", Env: "ai-prod", CPUReq: 32.0, CPULim: 48.0, CPUUseRatio: 0.14, MemReqGiB: 240.0, MemLimGiB: 320.0, MemUseRatio: 0.22, GPUReq: 2, GPUUtilBase: 11.5, GPUVRAMGiB: 38.0, PVGiB: 2000, PVClass: "pd-ssd"},
				{NodeName: "gke-ai-l4-pool-01", Namespace: "vector-db", ControllerKind: "StatefulSet", ControllerName: "qdrant-cluster", ContainerName: "qdrant", Replicas: 1, Team: "ai-platform", Env: "ai-prod", CPUReq: 6.0, CPULim: 12.0, CPUUseRatio: 0.56, MemReqGiB: 32.0, MemLimGiB: 48.0, MemUseRatio: 0.68, GPUReq: 1, GPUUtilBase: 54.0, GPUVRAMGiB: 14.0, PVGiB: 1500, PVClass: "pd-ssd", CrossAZMBHr: 2200, EgressMBHr: 1850, EgressSpike: true},
				{NodeName: "gke-ai-l4-pool-02", Namespace: "llm-serving", ControllerKind: "Deployment", ControllerName: "reranker-bge", ContainerName: "reranker", Replicas: 1, Team: "ai-platform", Env: "ai-prod", CPUReq: 6.0, CPULim: 8.0, CPUUseRatio: 0.42, MemReqGiB: 24.0, MemLimGiB: 32.0, MemUseRatio: 0.49, GPUReq: 1, GPUUtilBase: 39.0, GPUVRAMGiB: 11.0},
				{NodeName: "gke-ai-cpu-pool-01", Namespace: "feature-store", ControllerKind: "Deployment", ControllerName: "feast-online", ContainerName: "feast", Replicas: 3, Team: "data-eng", Env: "ai-prod", CPUReq: 4.0, CPULim: 6.0, CPUUseRatio: 0.21, MemReqGiB: 16.0, MemLimGiB: 20.0, MemUseRatio: 0.26, CrossAZMBHr: 950, EgressMBHr: 120},
				{NodeName: "gke-ai-cpu-pool-02", Namespace: "kube-system", ControllerKind: "DaemonSet", ControllerName: "gke-metrics-agent", ContainerName: "agent", Replicas: 2, Team: "sre-infra", Env: "ai-prod", CPUReq: 0.5, CPULim: 1.0, CPUUseRatio: 0.48, MemReqGiB: 1.0, MemLimGiB: 2.0, MemUseRatio: 0.52},
			},
		},
		// 3. Azure AKS EU-West Production
		{
			Info: &telemetryv1.ClusterInfo{
				ClusterId:   "aks-eu-west-prod",
				DisplayName: "AKS Europe Production",
				Provider:    "azure",
				Region:      "westeurope",
				K8SVersion:  "v1.30.7-aks",
				DcgmEnabled: true,
				EbpfEnabled: false,
				Labels:      map[string]string{"env": "production", "compliance": "gdpr"},
			},
			Nodes: []simNodeSpec{
				{Name: "aks-corepool-21890-vmss000000", Zone: "westeurope-1", InstanceType: "Standard_D8s_v5", CapacityType: "reserved", Arch: "amd64", OSImage: "Azure Linux 3.0", KubeletVer: "v1.30.7", CPUCap: 8, MemCapGiB: 32},
				{Name: "aks-corepool-21890-vmss000001", Zone: "westeurope-2", InstanceType: "Standard_D8s_v5", CapacityType: "on-demand", Arch: "amd64", OSImage: "Azure Linux 3.0", KubeletVer: "v1.30.7", CPUCap: 8, MemCapGiB: 32},
				{Name: "aks-mempool-33102-vmss000000", Zone: "westeurope-1", InstanceType: "Standard_E16s_v5", CapacityType: "spot", Arch: "amd64", OSImage: "Azure Linux 3.0", KubeletVer: "v1.30.7", CPUCap: 16, MemCapGiB: 128},
				{Name: "aks-gpupool-99410-vmss000000", Zone: "westeurope-3", InstanceType: "Standard_NC24ads_A100_v4", CapacityType: "on-demand", Arch: "amd64", OSImage: "Ubuntu 22.04 GPU", KubeletVer: "v1.30.7", CPUCap: 24, MemCapGiB: 220, GPUCount: 1, GPUModel: "NVIDIA A100-80GB", GPUMemGiB: 80},
			},
			Workloads: []simWorkloadSpec{
				{NodeName: "aks-corepool-21890-vmss000000", Namespace: "core-banking", ControllerKind: "Deployment", ControllerName: "ledger-service", ContainerName: "ledger", Replicas: 3, Team: "fintech-core", Env: "production", CPUReq: 1.5, CPULim: 3.0, CPUUseRatio: 0.78, MemReqGiB: 6.0, MemLimGiB: 8.0, MemUseRatio: 0.74, PVGiB: 250, PVClass: "managed-premium", CrossAZMBHr: 540, EgressMBHr: 180},
				{NodeName: "aks-corepool-21890-vmss000001", Namespace: "api-gateway", ControllerKind: "Deployment", ControllerName: "envoy-ingress", ContainerName: "envoy", Replicas: 4, Team: "platform-eng", Env: "production", CPUReq: 1.0, CPULim: 2.0, CPUUseRatio: 0.65, MemReqGiB: 2.0, MemLimGiB: 4.0, MemUseRatio: 0.58, CrossAZMBHr: 1100, EgressMBHr: 980},
				{NodeName: "aks-mempool-33102-vmss000000", Namespace: "analytics", ControllerKind: "Deployment", ControllerName: "clickhouse-etl", ContainerName: "etl", Replicas: 3, Team: "data-eng", Env: "production", CPUReq: 4.0, CPULim: 6.0, CPUUseRatio: 0.25, MemReqGiB: 32.0, MemLimGiB: 48.0, MemUseRatio: 0.31, PVGiB: 600, PVClass: "managed-csi", CrossAZMBHr: 1650, EgressMBHr: 210, SpikeRecent: true},
				{NodeName: "aks-gpupool-99410-vmss000000", Namespace: "analytics", ControllerKind: "Deployment", ControllerName: "risk-model-gpu", ContainerName: "scorer", Replicas: 1, Team: "fintech-core", Env: "production", CPUReq: 8.0, CPULim: 16.0, CPUUseRatio: 0.55, MemReqGiB: 64.0, MemLimGiB: 96.0, MemUseRatio: 0.62, GPUReq: 1, GPUUtilBase: 61.0, GPUVRAMGiB: 46.0},
			},
		},
		// 4. On-Prem Bare Metal DC1
		{
			Info: &telemetryv1.ClusterInfo{
				ClusterId:   "onprem-baremetal-dc1",
				DisplayName: "Frankfurt DC1 Bare Metal",
				Provider:    "onprem",
				Region:      "dc-frankfurt-1",
				K8SVersion:  "v1.31.1",
				DcgmEnabled: true,
				EbpfEnabled: true,
				Labels:      map[string]string{"env": "production", "datacenter": "fra-dc1"},
			},
			Nodes: []simNodeSpec{
				{Name: "fra-bm-epyc-01", Zone: "rack-a01", InstanceType: "bm-epyc-64c-256g", CapacityType: "owned", Arch: "amd64", OSImage: "Talos Linux 1.8", KubeletVer: "v1.31.1", CPUCap: 64, MemCapGiB: 256},
				{Name: "fra-bm-epyc-02", Zone: "rack-a02", InstanceType: "bm-epyc-64c-256g", CapacityType: "owned", Arch: "amd64", OSImage: "Talos Linux 1.8", KubeletVer: "v1.31.1", CPUCap: 64, MemCapGiB: 256},
				{Name: "fra-bm-h100-01", Zone: "rack-b04", InstanceType: "bm-h100-4x", CapacityType: "owned", Arch: "amd64", OSImage: "Ubuntu 24.04 GPU", KubeletVer: "v1.31.1", CPUCap: 96, MemCapGiB: 512, GPUCount: 4, GPUModel: "NVIDIA H100-80GB", GPUMemGiB: 320},
			},
			Workloads: []simWorkloadSpec{
				{NodeName: "fra-bm-epyc-01", Namespace: "hpc-sim", ControllerKind: "Job", ControllerName: "monte-carlo-worker", ContainerName: "sim", Replicas: 6, Team: "research-compute", Env: "production", CPUReq: 8.0, CPULim: 10.0, CPUUseRatio: 0.84, MemReqGiB: 28.0, MemLimGiB: 36.0, MemUseRatio: 0.79, PVGiB: 400, PVClass: "local-nvme"},
				{NodeName: "fra-bm-epyc-02", Namespace: "batch-etl", ControllerKind: "CronJob", ControllerName: "nightly-warehouse", ContainerName: "dbt-runner", Replicas: 4, Team: "data-eng", Env: "production", CPUReq: 8.0, CPULim: 12.0, CPUUseRatio: 0.27, MemReqGiB: 36.0, MemLimGiB: 48.0, MemUseRatio: 0.31, PVGiB: 900, PVClass: "ceph-rbd"},
				{NodeName: "fra-bm-epyc-02", Namespace: "internal-platform", ControllerKind: "Deployment", ControllerName: "argocd-repo-server", ContainerName: "repo-server", Replicas: 2, Team: "sre-infra", Env: "production", CPUReq: 2.0, CPULim: 4.0, CPUUseRatio: 0.45, MemReqGiB: 6.0, MemLimGiB: 8.0, MemUseRatio: 0.52},
				{NodeName: "fra-bm-h100-01", Namespace: "hpc-sim", ControllerKind: "StatefulSet", ControllerName: "physics-diffusion-gpu", ContainerName: "diffusion", Replicas: 2, Team: "research-compute", Env: "production", CPUReq: 20.0, CPULim: 32.0, CPUUseRatio: 0.68, MemReqGiB: 128.0, MemLimGiB: 192.0, MemUseRatio: 0.72, GPUReq: 2, GPUUtilBase: 79.0, GPUVRAMGiB: 130.0},
			},
		},
	}
}

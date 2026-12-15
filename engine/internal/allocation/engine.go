package allocation

import (
	"math"
	"strings"
	"time"

	telemetryv1 "github.com/velocost/velocost/engine/gen/telemetry/v1"
	"github.com/velocost/velocost/engine/internal/pricing"
	"github.com/velocost/velocost/engine/internal/store"
)

// Engine converts raw cluster node & container telemetry batches into
// priced node snapshots and container cost allocations with explicit idle,
// network, storage, GPU, carbon, and automatic GKE Autopilot attribution.
type Engine struct {
	catalog *pricing.Catalog
}

func NewEngine(catalog *pricing.Catalog) *Engine {
	return &Engine{catalog: catalog}
}

type ProcessedBatch struct {
	Cluster    store.ClusterRow
	Nodes      []store.NodeSnapshotRow
	Containers []store.ContainerAllocationRow
}

// Process computes cost allocation for a telemetry batch.
func (e *Engine) Process(batch *telemetryv1.TelemetryBatch) ProcessedBatch {
	ts := time.UnixMilli(batch.GetTimestampUnixMs()).UTC()
	if batch.GetTimestampUnixMs() == 0 {
		ts = time.Now().UTC()
	}
	winSec := batch.GetWindowSeconds()
	if winSec == 0 {
		winSec = 60
	}
	hours := float64(winSec) / 3600.0

	cInfo := batch.GetCluster()
	clusterID := cInfo.GetClusterId()
	provider := cInfo.GetProvider()
	region := cInfo.GetRegion()

	clusterRow := store.ClusterRow{
		ClusterID:    clusterID,
		DisplayName:  firstNonEmpty(cInfo.GetDisplayName(), clusterID),
		Provider:     firstNonEmpty(provider, "onprem"),
		Region:       firstNonEmpty(region, "default"),
		K8sVersion:   cInfo.GetK8SVersion(),
		AgentVersion: cInfo.GetAgentVersion(),
		DCGMEnabled:  cInfo.GetDcgmEnabled(),
		EBPFEnabled:  cInfo.GetEbpfEnabled(),
		NodeCount:    cInfo.GetNodeCount(),
		PodCount:     cInfo.GetPodCount(),
		GPUCount:     cInfo.GetGpuCount(),
		Labels:       nonNilMap(cInfo.GetLabels()),
		LastSeen:     ts,
	}

	type nodeContext struct {
		idx           int
		row           store.NodeSnapshotRow
		rate          pricing.NodeRateBreakdown
		allocCPU      float64
		allocMemBytes float64
		allocGPU      float64
		autopilot     bool
		autopilotSpot bool
	}

	nodeMap := make(map[string]*nodeContext, len(batch.GetNodes()))
	nodeRows := make([]store.NodeSnapshotRow, 0, len(batch.GetNodes()))

	for _, n := range batch.GetNodes() {
		nRegion := firstNonEmpty(n.GetRegion(), region)
		capType := firstNonEmpty(n.GetCapacityType(), "on-demand")
		isAP := capType == "autopilot" || capType == "autopilot-spot"
		isAPSpot := capType == "autopilot-spot"

		rate := e.catalog.LookupNode(
			provider,
			nRegion,
			n.GetInstanceType(),
			capType,
			n.GetCpuCapacityCores(),
			n.GetMemCapacityBytes(),
			n.GetGpuCount(),
		)
		var ready uint8
		if n.GetReady() {
			ready = 1
		}
		nr := store.NodeSnapshotRow{
			Timestamp:           ts,
			ClusterID:           clusterID,
			Provider:            clusterRow.Provider,
			Region:              nRegion,
			Zone:                n.GetZone(),
			NodeName:            n.GetNodeName(),
			InstanceType:        n.GetInstanceType(),
			CapacityType:        capType,
			Architecture:        firstNonEmpty(n.GetArchitecture(), "amd64"),
			OSImage:             n.GetOsImage(),
			KubeletVersion:      n.GetKubeletVersion(),
			CPUCapacityCores:    n.GetCpuCapacityCores(),
			CPUAllocatableCores: maxPos(n.GetCpuAllocatableCores(), n.GetCpuCapacityCores()),
			CPUUsageCores:       n.GetCpuUsageCores(),
			MemCapacityBytes:    n.GetMemCapacityBytes(),
			MemAllocatableBytes: maxPosU64(n.GetMemAllocatableBytes(), n.GetMemCapacityBytes()),
			MemUsageBytes:       n.GetMemUsageBytes(),
			GPUCount:            uint16(n.GetGpuCount()),
			GPUModel:            n.GetGpuModel(),
			GPUUtilizationPct:   n.GetGpuUtilizationPct(),
			GPUMemUsedBytes:     n.GetGpuMemUsedBytes(),
			GPUMemTotalBytes:    n.GetGpuMemTotalBytes(),
			GPUPowerWatts:       n.GetGpuPowerWatts(),
			HourlyCostUSD:       rate.TotalHourlyUSD,
			CPUHourlyCostUSD:    rate.CPUHourlyUSD,
			MemHourlyCostUSD:    rate.MemHourlyUSD,
			GPUHourlyCostUSD:    rate.GPUHourlyUSD,
			ConditionsReady:     ready,
			PodCount:            n.GetPodCount(),
			Labels:              nonNilMap(n.GetLabels()),
		}
		// On Autopilot, node hourly cost equals sum of its billed pods (recomputed below)
		if isAP {
			nr.HourlyCostUSD = 0
			nr.CPUHourlyCostUSD = 0
			nr.MemHourlyCostUSD = 0
			nr.GPUHourlyCostUSD = 0
		}

		idx := len(nodeRows)
		nodeRows = append(nodeRows, nr)
		nodeMap[n.GetNodeName()] = &nodeContext{
			idx:           idx,
			row:           nr,
			rate:          rate,
			autopilot:     isAP,
			autopilotSpot: isAPSpot,
		}
	}

	// Group containers by node to compute exact allocated vs idle capacity per node.
	nodeContainers := make(map[string][]*telemetryv1.ContainerMetric)
	for _, ct := range batch.GetContainers() {
		nodeContainers[ct.GetNodeName()] = append(nodeContainers[ct.GetNodeName()], ct)
		if nc, ok := nodeMap[ct.GetNodeName()]; ok {
			nc.allocCPU += math.Max(ct.GetCpuRequestCores(), ct.GetCpuUsageCores())
			nc.allocMemBytes += math.Max(float64(ct.GetMemRequestBytes()), float64(ct.GetMemUsageBytes()))
			nc.allocGPU += ct.GetGpuRequest()
		}
	}

	const gib = 1024.0 * 1024.0 * 1024.0
	containerRows := make([]store.ContainerAllocationRow, 0, len(batch.GetContainers()))

	for _, ct := range batch.GetContainers() {
		nc, hasNode := nodeMap[ct.GetNodeName()]

		var (
			nodeRegion    = clusterRow.Region
			nodeZone      = ""
			instanceType  = "unknown"
			capacityType  = "on-demand"
			cpuCost       float64
			memCost       float64
			gpuCost       float64
			idleCost      float64
			carbonGPerKWh = e.catalog.CarbonIntensity(clusterRow.Region)
			nodeGPUPowerW float64
			nodeGPUCount  float64
		)

		effCPU := math.Max(ct.GetCpuRequestCores(), ct.GetCpuUsageCores())
		effMem := math.Max(float64(ct.GetMemRequestBytes()), float64(ct.GetMemUsageBytes()))

		if hasNode {
			nodeRegion = nc.row.Region
			nodeZone = nc.row.Zone
			instanceType = nc.row.InstanceType
			capacityType = nc.row.CapacityType
			carbonGPerKWh = nc.rate.CarbonGPerKWh
			nodeGPUPowerW = nc.row.GPUPowerWatts
			nodeGPUCount = float64(nc.row.GPUCount)

			if nc.autopilot {
				// GKE Autopilot: billed strictly per-Pod resource request (zero unallocated node idle cost!)
				ap := e.catalog.AutopilotRates(nodeRegion, firstNonEmpty(ct.GetGpuModel(), nc.row.GPUModel), nc.autopilotSpot)
				cpuCost = effCPU * ap.CPUHourlyPerCore * hours
				memCost = (effMem / gib) * ap.MemHourlyPerGiB * hours
				if ct.GetGpuRequest() > 0 {
					gpuCost = ct.GetGpuRequest() * ap.GPUHourlyPerUnit * hours
				}
				idleCost = 0

				// Accumulate billed pod hourly rates onto the Autopilot node snapshot for consistent node totals
				if hours > 0 {
					nodeRows[nc.idx].CPUHourlyCostUSD += cpuCost / hours
					nodeRows[nc.idx].MemHourlyCostUSD += memCost / hours
					nodeRows[nc.idx].GPUHourlyCostUSD += gpuCost / hours
					nodeRows[nc.idx].HourlyCostUSD += (cpuCost + memCost + gpuCost) / hours
				}
			} else {
				// Standard node-based cluster (GKE Standard, EKS, AKS, On-Prem)
				cpuDenom := math.Max(nc.row.CPUAllocatableCores, nc.allocCPU)
				if cpuDenom > 0 {
					cpuCost = (effCPU / cpuDenom) * nc.rate.CPUHourlyUSD * hours
				}

				memDenom := math.Max(float64(nc.row.MemAllocatableBytes), nc.allocMemBytes)
				if memDenom > 0 {
					memCost = (effMem / memDenom) * nc.rate.MemHourlyUSD * hours
				}

				if nc.row.GPUCount > 0 && ct.GetGpuRequest() > 0 {
					gpuDenom := math.Max(float64(nc.row.GPUCount), nc.allocGPU)
					gpuCost = (ct.GetGpuRequest() / gpuDenom) * nc.rate.GPUHourlyUSD * hours
				}

				// Compute unallocated node slack (idle capacity) and attribute proportionally to containers on the node.
				nodeWindowCost := nc.rate.TotalHourlyUSD * hours
				nodeAllocatedCPU := 0.0
				if cpuDenom > 0 {
					nodeAllocatedCPU = (nc.allocCPU / cpuDenom) * nc.rate.CPUHourlyUSD * hours
				}
				nodeAllocatedMem := 0.0
				if memDenom > 0 {
					nodeAllocatedMem = (nc.allocMemBytes / memDenom) * nc.rate.MemHourlyUSD * hours
				}
				nodeAllocatedGPU := 0.0
				if nc.row.GPUCount > 0 {
					gpuDenom := math.Max(float64(nc.row.GPUCount), nc.allocGPU)
					nodeAllocatedGPU = (nc.allocGPU / gpuDenom) * nc.rate.GPUHourlyUSD * hours
				}

				nodeIdlePool := math.Max(0, nodeWindowCost-(nodeAllocatedCPU+nodeAllocatedMem+nodeAllocatedGPU))
				nodeAllocatedTotal := nodeAllocatedCPU + nodeAllocatedMem + nodeAllocatedGPU
				thisContainerAlloc := cpuCost + memCost + gpuCost
				if nodeAllocatedTotal > 0 {
					idleCost = nodeIdlePool * (thisContainerAlloc / nodeAllocatedTotal)
				} else if len(nodeContainers[ct.GetNodeName()]) > 0 {
					idleCost = nodeIdlePool / float64(len(nodeContainers[ct.GetNodeName()]))
				}
			}
		} else {
			cpuCost = effCPU * 0.031 * hours
			memCost = (effMem / gib) * 0.0042 * hours
			gpuCost = ct.GetGpuRequest() * 2.40 * hours
		}

		pvCost := e.catalog.StorageHourlyUSD(ct.GetPvStorageClass(), ct.GetPvBytes()) * hours
		netCost := e.catalog.NetworkCostUSD(clusterRow.Provider, ct.GetNetCrossAzBytes(), ct.GetNetInternetEgressBytes())

		cpuEff := 1.0
		if effCPU > 0 {
			cpuEff = clamp01(ct.GetCpuUsageCores() / effCPU)
		}
		memEff := 1.0
		if effMem > 0 {
			memEff = clamp01(float64(ct.GetMemUsageBytes()) / effMem)
		}

		weightedNum := cpuCost*cpuEff + memCost*memEff
		weightedDen := cpuCost + memCost
		if gpuCost > 0 {
			gpuEff := clamp01(ct.GetGpuUsagePct() / 100.0)
			weightedNum += gpuCost * gpuEff
			weightedDen += gpuCost
		}
		totalEff := 0.0
		if weightedDen > 0 {
			totalEff = clamp01(weightedNum / weightedDen)
		}

		// Carbon estimate: ~4.5W per active CPU core + 0.375W per GiB RAM + proportional GPU power
		memGiB := float64(ct.GetMemUsageBytes()) / gib
		cpuWatts := math.Max(0.4, ct.GetCpuUsageCores()*4.5)
		memWatts := memGiB * 0.375
		gpuWatts := 0.0
		if ct.GetGpuRequest() > 0 && nodeGPUCount > 0 {
			gpuWatts = (ct.GetGpuRequest() / nodeGPUCount) * nodeGPUPowerW
		}
		kWh := ((cpuWatts + memWatts + gpuWatts) / 1000.0) * hours
		carbonGrams := kWh * carbonGPerKWh

		totalCost := cpuCost + memCost + gpuCost + pvCost + netCost + idleCost

		labels := nonNilMap(ct.GetLabels())
		team := firstNonEmpty(labels["team"], labels["cost-center"], labels["owner"], inferTeam(ct.GetNamespace()))
		service := firstNonEmpty(labels["app.kubernetes.io/name"], labels["app"], ct.GetControllerName())
		env := firstNonEmpty(labels["env"], labels["environment"], inferEnv(clusterID))

		containerRows = append(containerRows, store.ContainerAllocationRow{
			Timestamp:              ts,
			WindowSeconds:          winSec,
			ClusterID:              clusterID,
			Provider:               clusterRow.Provider,
			Region:                 nodeRegion,
			Zone:                   nodeZone,
			NodeName:               ct.GetNodeName(),
			InstanceType:           instanceType,
			CapacityType:           capacityType,
			Namespace:              ct.GetNamespace(),
			ControllerKind:         firstNonEmpty(ct.GetControllerKind(), "Pod"),
			ControllerName:         firstNonEmpty(ct.GetControllerName(), ct.GetPodName()),
			PodName:                ct.GetPodName(),
			ContainerName:          ct.GetContainerName(),
			Team:                   team,
			Service:                service,
			Environment:            env,
			CPURequestCores:        ct.GetCpuRequestCores(),
			CPULimitCores:          ct.GetCpuLimitCores(),
			CPUUsageCores:          ct.GetCpuUsageCores(),
			MemRequestBytes:        ct.GetMemRequestBytes(),
			MemLimitBytes:          ct.GetMemLimitBytes(),
			MemUsageBytes:          ct.GetMemUsageBytes(),
			GPURequest:             ct.GetGpuRequest(),
			GPUUsagePct:            ct.GetGpuUsagePct(),
			GPUMemUsedBytes:        ct.GetGpuMemUsedBytes(),
			GPUModel:               ct.GetGpuModel(),
			PVBytes:                ct.GetPvBytes(),
			PVStorageClass:         ct.GetPvStorageClass(),
			NetRxBytes:             ct.GetNetRxBytes(),
			NetTxBytes:             ct.GetNetTxBytes(),
			NetCrossAZBytes:        ct.GetNetCrossAzBytes(),
			NetInternetEgressBytes: ct.GetNetInternetEgressBytes(),
			CPUCostUSD:             cpuCost,
			MemCostUSD:             memCost,
			GPUCostUSD:             gpuCost,
			PVCostUSD:              pvCost,
			NetworkCostUSD:         netCost,
			SharedCostUSD:          0,
			IdleCostUSD:            idleCost,
			TotalCostUSD:           totalCost,
			CPUEfficiency:          cpuEff,
			MemEfficiency:          memEff,
			TotalEfficiency:        totalEff,
			CarbonGrams:            carbonGrams,
			Labels:                 labels,
		})
	}

	return ProcessedBatch{
		Cluster:    clusterRow,
		Nodes:      nodeRows,
		Containers: containerRows,
	}
}

func inferTeam(ns string) string {
	switch strings.ToLower(ns) {
	case "payments", "checkout", "core-banking":
		return "fintech-core"
	case "ml-inference", "llm-serving", "training-jobs", "feature-store", "vector-db":
		return "ai-platform"
	case "search-engine", "api-gateway", "auth-service":
		return "platform-eng"
	case "data-pipeline", "analytics", "batch-etl":
		return "data-eng"
	case "hpc-sim":
		return "research-compute"
	case "kube-system", "observability", "monitoring", "internal-platform":
		return "sre-infra"
	default:
		return "unassigned"
	}
}

func inferEnv(clusterID string) string {
	lower := strings.ToLower(clusterID)
	switch {
	case strings.Contains(lower, "prod"):
		return "production"
	case strings.Contains(lower, "ai"):
		return "ai-prod"
	case strings.Contains(lower, "stag"):
		return "staging"
	case strings.Contains(lower, "dev"):
		return "development"
	default:
		return "production"
	}
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func nonNilMap(in map[string]string) map[string]string {
	if in == nil {
		return map[string]string{}
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func clamp01(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func maxPos(a, b float64) float64 {
	if a > 0 {
		return a
	}
	return b
}

func maxPosU64(a, b uint64) uint64 {
	if a > 0 {
		return a
	}
	return b
}

package store

import "time"

type ClusterRow struct {
	ClusterID    string            `json:"cluster_id"`
	DisplayName  string            `json:"display_name"`
	Provider     string            `json:"provider"`
	Region       string            `json:"region"`
	K8sVersion   string            `json:"k8s_version"`
	AgentVersion string            `json:"agent_version"`
	DCGMEnabled  bool              `json:"dcgm_enabled"`
	EBPFEnabled  bool              `json:"ebpf_enabled"`
	NodeCount    uint32            `json:"node_count"`
	PodCount     uint32            `json:"pod_count"`
	GPUCount     uint32            `json:"gpu_count"`
	Labels       map[string]string `json:"labels"`
	LastSeen     time.Time         `json:"last_seen"`
}

type NodeSnapshotRow struct {
	Timestamp           time.Time         `json:"timestamp"`
	ClusterID           string            `json:"cluster_id"`
	Provider            string            `json:"provider"`
	Region              string            `json:"region"`
	Zone                string            `json:"zone"`
	NodeName            string            `json:"node_name"`
	InstanceType        string            `json:"instance_type"`
	CapacityType        string            `json:"capacity_type"`
	Architecture        string            `json:"architecture"`
	OSImage             string            `json:"os_image"`
	KubeletVersion      string            `json:"kubelet_version"`
	CPUCapacityCores    float64           `json:"cpu_capacity_cores"`
	CPUAllocatableCores float64           `json:"cpu_allocatable_cores"`
	CPUUsageCores       float64           `json:"cpu_usage_cores"`
	MemCapacityBytes    uint64            `json:"mem_capacity_bytes"`
	MemAllocatableBytes uint64            `json:"mem_allocatable_bytes"`
	MemUsageBytes       uint64            `json:"mem_usage_bytes"`
	GPUCount            uint16            `json:"gpu_count"`
	GPUModel            string            `json:"gpu_model"`
	GPUUtilizationPct   float64           `json:"gpu_utilization_pct"`
	GPUMemUsedBytes     uint64            `json:"gpu_mem_used_bytes"`
	GPUMemTotalBytes    uint64            `json:"gpu_mem_total_bytes"`
	GPUPowerWatts       float64           `json:"gpu_power_watts"`
	HourlyCostUSD       float64           `json:"hourly_cost_usd"`
	CPUHourlyCostUSD    float64           `json:"cpu_hourly_cost_usd"`
	MemHourlyCostUSD    float64           `json:"mem_hourly_cost_usd"`
	GPUHourlyCostUSD    float64           `json:"gpu_hourly_cost_usd"`
	ConditionsReady     uint8             `json:"conditions_ready"`
	PodCount            uint32            `json:"pod_count"`
	Labels              map[string]string `json:"labels"`
}

type ContainerAllocationRow struct {
	Timestamp              time.Time         `json:"timestamp"`
	WindowSeconds          uint32            `json:"window_seconds"`
	ClusterID              string            `json:"cluster_id"`
	Provider               string            `json:"provider"`
	Region                 string            `json:"region"`
	Zone                   string            `json:"zone"`
	NodeName               string            `json:"node_name"`
	InstanceType           string            `json:"instance_type"`
	CapacityType           string            `json:"capacity_type"`
	Namespace              string            `json:"namespace"`
	ControllerKind         string            `json:"controller_kind"`
	ControllerName         string            `json:"controller_name"`
	PodName                string            `json:"pod_name"`
	ContainerName          string            `json:"container_name"`
	Team                   string            `json:"team"`
	Service                string            `json:"service"`
	Environment            string            `json:"environment"`
	CPURequestCores        float64           `json:"cpu_request_cores"`
	CPULimitCores          float64           `json:"cpu_limit_cores"`
	CPUUsageCores          float64           `json:"cpu_usage_cores"`
	MemRequestBytes        uint64            `json:"mem_request_bytes"`
	MemLimitBytes          uint64            `json:"mem_limit_bytes"`
	MemUsageBytes          uint64            `json:"mem_usage_bytes"`
	GPURequest             float64           `json:"gpu_request"`
	GPUUsagePct            float64           `json:"gpu_usage_pct"`
	GPUMemUsedBytes        uint64            `json:"gpu_mem_used_bytes"`
	GPUModel               string            `json:"gpu_model"`
	PVBytes                uint64            `json:"pv_bytes"`
	PVStorageClass         string            `json:"pv_storage_class"`
	NetRxBytes             uint64            `json:"net_rx_bytes"`
	NetTxBytes             uint64            `json:"net_tx_bytes"`
	NetCrossAZBytes        uint64            `json:"net_cross_az_bytes"`
	NetInternetEgressBytes uint64            `json:"net_internet_egress_bytes"`
	CPUCostUSD             float64           `json:"cpu_cost_usd"`
	MemCostUSD             float64           `json:"mem_cost_usd"`
	GPUCostUSD             float64           `json:"gpu_cost_usd"`
	PVCostUSD              float64           `json:"pv_cost_usd"`
	NetworkCostUSD         float64           `json:"network_cost_usd"`
	SharedCostUSD          float64           `json:"shared_cost_usd"`
	IdleCostUSD            float64           `json:"idle_cost_usd"`
	TotalCostUSD           float64           `json:"total_cost_usd"`
	CPUEfficiency          float64           `json:"cpu_efficiency"`
	MemEfficiency          float64           `json:"mem_efficiency"`
	TotalEfficiency        float64           `json:"total_efficiency"`
	CarbonGrams            float64           `json:"carbon_grams"`
	Labels                 map[string]string `json:"labels"`
}

// API Response DTOs

type TimeSeriesPoint struct {
	Timestamp   string  `json:"timestamp"`
	CPUCost     float64 `json:"cpu_cost"`
	MemCost     float64 `json:"mem_cost"`
	GPUCost     float64 `json:"gpu_cost"`
	PVCost      float64 `json:"pv_cost"`
	NetworkCost float64 `json:"network_cost"`
	IdleCost    float64 `json:"idle_cost"`
	TotalCost   float64 `json:"total_cost"`
	Efficiency  float64 `json:"efficiency"`
}

type NamedCost struct {
	Name       string  `json:"name"`
	Provider   string  `json:"provider,omitempty"`
	TotalCost  float64 `json:"total_cost"`
	IdleCost   float64 `json:"idle_cost"`
	GPUCost    float64 `json:"gpu_cost"`
	Efficiency float64 `json:"efficiency"`
	SharePct   float64 `json:"share_pct"`
}

type OverviewResponse struct {
	Window                 string            `json:"window"`
	ClusterFilter          string            `json:"cluster_filter"`
	TotalCostUSD           float64           `json:"total_cost_usd"`
	ProjectedMonthlyUSD    float64           `json:"projected_monthly_usd"`
	CPUCostUSD             float64           `json:"cpu_cost_usd"`
	MemCostUSD             float64           `json:"mem_cost_usd"`
	GPUCostUSD             float64           `json:"gpu_cost_usd"`
	PVCostUSD              float64           `json:"pv_cost_usd"`
	NetworkCostUSD         float64           `json:"network_cost_usd"`
	IdleCostUSD            float64           `json:"idle_cost_usd"`
	IdlePct                float64           `json:"idle_pct"`
	EfficiencyPct          float64           `json:"efficiency_pct"`
	PotentialMonthlySave   float64           `json:"potential_monthly_savings_usd"`
	CarbonKg               float64           `json:"carbon_kg"`
	ActiveClusters         int               `json:"active_clusters"`
	ActiveNodes            int               `json:"active_nodes"`
	ActivePods             int               `json:"active_pods"`
	ActiveGPUs             int               `json:"active_gpus"`
	AvgGPUUtilPct          float64           `json:"avg_gpu_util_pct"`
	SpotCoveragePct        float64           `json:"spot_coverage_pct"`
	OpenAnomalies          int               `json:"open_anomalies"`
	TimeSeries             []TimeSeriesPoint `json:"time_series"`
	CostByCluster          []NamedCost       `json:"cost_by_cluster"`
	CostByNamespace        []NamedCost       `json:"cost_by_namespace"`
	CostByProvider         []NamedCost       `json:"cost_by_provider"`
	CostByCapacityType     []NamedCost       `json:"cost_by_capacity_type"`
}

type ClusterSummary struct {
	ClusterID           string            `json:"cluster_id"`
	DisplayName         string            `json:"display_name"`
	Provider            string            `json:"provider"`
	Region              string            `json:"region"`
	K8sVersion          string            `json:"k8s_version"`
	AgentVersion        string            `json:"agent_version"`
	Status              string            `json:"status"`
	DCGMEnabled         bool              `json:"dcgm_enabled"`
	EBPFEnabled         bool              `json:"ebpf_enabled"`
	NodeCount           uint32            `json:"node_count"`
	PodCount            uint32            `json:"pod_count"`
	GPUCount            uint32            `json:"gpu_count"`
	LastSeen            time.Time         `json:"last_seen"`
	WindowCostUSD       float64           `json:"window_cost_usd"`
	HourlyBurnUSD       float64           `json:"hourly_burn_usd"`
	ProjectedMonthlyUSD float64           `json:"projected_monthly_usd"`
	IdleCostUSD         float64           `json:"idle_cost_usd"`
	IdlePct             float64           `json:"idle_pct"`
	EfficiencyPct       float64           `json:"efficiency_pct"`
	CPUUtilPct          float64           `json:"cpu_util_pct"`
	MemUtilPct          float64           `json:"mem_util_pct"`
	GPUUtilPct          float64           `json:"gpu_util_pct"`
	SpotNodePct         float64           `json:"spot_node_pct"`
	CarbonKg            float64           `json:"carbon_kg"`
	Labels              map[string]string `json:"labels"`
}

type NodeDetail struct {
	ClusterID         string            `json:"cluster_id"`
	Provider          string            `json:"provider"`
	Region            string            `json:"region"`
	Zone              string            `json:"zone"`
	NodeName          string            `json:"node_name"`
	InstanceType      string            `json:"instance_type"`
	CapacityType      string            `json:"capacity_type"`
	Architecture      string            `json:"architecture"`
	OSImage           string            `json:"os_image"`
	KubeletVersion    string            `json:"kubelet_version"`
	CPUCapacityCores  float64           `json:"cpu_capacity_cores"`
	CPUUsageCores     float64           `json:"cpu_usage_cores"`
	CPUUtilPct        float64           `json:"cpu_util_pct"`
	MemCapacityGiB    float64           `json:"mem_capacity_gib"`
	MemUsageGiB       float64           `json:"mem_usage_gib"`
	MemUtilPct        float64           `json:"mem_util_pct"`
	GPUCount          uint16            `json:"gpu_count"`
	GPUModel          string            `json:"gpu_model"`
	GPUUtilizationPct float64           `json:"gpu_utilization_pct"`
	GPUMemUsedGiB     float64           `json:"gpu_mem_used_gib"`
	GPUMemTotalGiB    float64           `json:"gpu_mem_total_gib"`
	GPUPowerWatts     float64           `json:"gpu_power_watts"`
	HourlyCostUSD     float64           `json:"hourly_cost_usd"`
	MonthlyCostUSD    float64           `json:"monthly_cost_usd"`
	PodCount          uint32            `json:"pod_count"`
	Ready             bool              `json:"ready"`
	Labels            map[string]string `json:"labels"`
}

type ClusterDetailResponse struct {
	Cluster    ClusterSummary    `json:"cluster"`
	Nodes      []NodeDetail      `json:"nodes"`
	Namespaces []AllocationItem  `json:"namespaces"`
	TimeSeries []TimeSeriesPoint `json:"time_series"`
}

type AllocationItem struct {
	Name              string  `json:"name"`
	ClusterID         string  `json:"cluster_id,omitempty"`
	Namespace         string  `json:"namespace,omitempty"`
	ControllerKind    string  `json:"controller_kind,omitempty"`
	InstanceType      string  `json:"instance_type,omitempty"`
	Zone              string  `json:"zone,omitempty"`
	CapacityType      string  `json:"capacity_type,omitempty"`
	PodCount          uint64  `json:"pod_count"`
	CPURequestCores   float64 `json:"cpu_request_cores"`
	CPUUsageCores     float64 `json:"cpu_usage_cores"`
	MemRequestGiB     float64 `json:"mem_request_gib"`
	MemUsageGiB       float64 `json:"mem_usage_gib"`
	GPURequest        float64 `json:"gpu_request"`
	GPUUtilPct        float64 `json:"gpu_util_pct"`
	PVGiB             float64 `json:"pv_gib"`
	NetCrossAZGiB     float64 `json:"net_cross_az_gib"`
	NetEgressGiB      float64 `json:"net_egress_gib"`
	CPUCostUSD        float64 `json:"cpu_cost_usd"`
	MemCostUSD        float64 `json:"mem_cost_usd"`
	GPUCostUSD        float64 `json:"gpu_cost_usd"`
	PVCostUSD         float64 `json:"pv_cost_usd"`
	NetworkCostUSD    float64 `json:"network_cost_usd"`
	IdleCostUSD       float64 `json:"idle_cost_usd"`
	TotalCostUSD      float64 `json:"total_cost_usd"`
	ProjectedMonthUSD float64 `json:"projected_month_usd"`
	CPUEfficiencyPct  float64 `json:"cpu_efficiency_pct"`
	MemEfficiencyPct  float64 `json:"mem_efficiency_pct"`
	TotalEfficiency   float64 `json:"total_efficiency_pct"`
	CarbonKg          float64 `json:"carbon_kg"`
}

type AllocationsResponse struct {
	Window       string            `json:"window"`
	AggregateBy  string            `json:"aggregate_by"`
	TotalCostUSD float64           `json:"total_cost_usd"`
	TotalIdleUSD float64           `json:"total_idle_usd"`
	AvgEffPct    float64           `json:"avg_efficiency_pct"`
	Items        []AllocationItem  `json:"items"`
	TimeSeries   []TimeSeriesPoint `json:"time_series"`
}

type GPUWorkload struct {
	ClusterID        string  `json:"cluster_id"`
	Namespace        string  `json:"namespace"`
	ControllerName   string  `json:"controller_name"`
	GPUModel         string  `json:"gpu_model"`
	GPURequested     float64 `json:"gpu_requested"`
	AvgGPUUtilPct    float64 `json:"avg_gpu_util_pct"`
	PeakGPUUtilPct   float64 `json:"peak_gpu_util_pct"`
	AvgVRAMUsedGiB   float64 `json:"avg_vram_used_gib"`
	GPUCostUSD       float64 `json:"gpu_cost_usd"`
	MonthlyCostUSD   float64 `json:"monthly_cost_usd"`
	IdleWasteUSD     float64 `json:"idle_waste_usd"`
	EfficiencyStatus string  `json:"efficiency_status"`
}

type GPUAnalyticsResponse struct {
	Window               string        `json:"window"`
	TotalGPUs            int           `json:"total_gpus"`
	TotalGPUCostUSD      float64       `json:"total_gpu_cost_usd"`
	ProjectedMonthlyUSD  float64       `json:"projected_monthly_usd"`
	EstimatedIdleSaveMo  float64       `json:"estimated_idle_savings_monthly_usd"`
	AvgUtilizationPct    float64       `json:"avg_utilization_pct"`
	AvgVRAMUtilPct       float64       `json:"avg_vram_util_pct"`
	TotalPowerKW         float64       `json:"total_power_kw"`
	Nodes                []NodeDetail  `json:"nodes"`
	Workloads            []GPUWorkload `json:"workloads"`
}

type RightsizingRecommendation struct {
	ID                     string  `json:"id"`
	ClusterID              string  `json:"cluster_id"`
	Namespace              string  `json:"namespace"`
	ControllerKind         string  `json:"controller_kind"`
	ControllerName         string  `json:"controller_name"`
	ContainerName          string  `json:"container_name"`
	PodCount               uint64  `json:"pod_count"`
	Category               string  `json:"category"` // over-provisioned, under-provisioned, idle-gpu
	Severity               string  `json:"severity"` // high, medium, low
	ConfidencePct          float64 `json:"confidence_pct"`
	CurrentCPUReqCores     float64 `json:"current_cpu_req_cores"`
	P50CPUUsageCores       float64 `json:"p50_cpu_usage_cores"`
	P95CPUUsageCores       float64 `json:"p95_cpu_usage_cores"`
	P99CPUUsageCores       float64 `json:"p99_cpu_usage_cores"`
	RecommendedCPUReqCores float64 `json:"recommended_cpu_req_cores"`
	CurrentMemReqGiB       float64 `json:"current_mem_req_gib"`
	P50MemUsageGiB         float64 `json:"p50_mem_usage_gib"`
	P95MemUsageGiB         float64 `json:"p95_mem_usage_gib"`
	P99MemUsageGiB         float64 `json:"p99_mem_usage_gib"`
	RecommendedMemReqGiB   float64 `json:"recommended_mem_req_gib"`
	CurrentMonthlyCostUSD  float64 `json:"current_monthly_cost_usd"`
	MonthlySavingsUSD      float64 `json:"monthly_savings_usd"`
	AnnualSavingsUSD       float64 `json:"annual_savings_usd"`
	KubectlPatch           string  `json:"kubectl_patch"`
	YAMLManifestDiff       string  `json:"yaml_manifest_diff"`
	Reason                 string  `json:"reason"`
}

type RightsizingResponse struct {
	Window                 string                      `json:"window"`
	Profile                string                      `json:"profile"`
	TotalMonthlySavingsUSD float64                     `json:"total_monthly_savings_usd"`
	TotalAnnualSavingsUSD  float64                     `json:"total_annual_savings_usd"`
	OverProvisionedCount   int                         `json:"over_provisioned_count"`
	UnderProvisionedCount  int                         `json:"under_provisioned_count"`
	IdleGPUCount           int                         `json:"idle_gpu_count"`
	Recommendations        []RightsizingRecommendation `json:"recommendations"`
}

type AnomalyRecord struct {
	ID                string    `json:"id"`
	DetectedAt        time.Time `json:"detected_at"`
	ClusterID         string    `json:"cluster_id"`
	Namespace         string    `json:"namespace"`
	Workload          string    `json:"workload"`
	Severity          string    `json:"severity"`
	Metric            string    `json:"metric"`
	BaselineHourlyUSD float64   `json:"baseline_hourly_usd"`
	CurrentHourlyUSD  float64   `json:"current_hourly_usd"`
	DeltaPct          float64   `json:"delta_pct"`
	Description       string    `json:"description"`
	Status            string    `json:"status"`
}

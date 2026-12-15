export interface TimeSeriesPoint {
  timestamp: string;
  cpu_cost: number;
  mem_cost: number;
  gpu_cost: number;
  pv_cost: number;
  network_cost: number;
  idle_cost: number;
  total_cost: number;
  efficiency: number;
}

export interface NamedCost {
  name: string;
  provider?: string;
  total_cost: number;
  idle_cost: number;
  gpu_cost: number;
  efficiency: number;
  share_pct: number;
}

export interface OverviewResponse {
  window: string;
  cluster_filter: string;
  total_cost_usd: number;
  projected_monthly_usd: number;
  cpu_cost_usd: number;
  mem_cost_usd: number;
  gpu_cost_usd: number;
  pv_cost_usd: number;
  network_cost_usd: number;
  idle_cost_usd: number;
  idle_pct: number;
  efficiency_pct: number;
  potential_monthly_savings_usd: number;
  carbon_kg: number;
  active_clusters: number;
  active_nodes: number;
  active_pods: number;
  active_gpus: number;
  avg_gpu_util_pct: number;
  spot_coverage_pct: number;
  open_anomalies: number;
  time_series: TimeSeriesPoint[];
  cost_by_cluster: NamedCost[];
  cost_by_namespace: NamedCost[];
  cost_by_provider: NamedCost[];
  cost_by_capacity_type: NamedCost[];
}

export interface ClusterSummary {
  cluster_id: string;
  display_name: string;
  provider: string;
  region: string;
  k8s_version: string;
  agent_version: string;
  status: string;
  dcgm_enabled: boolean;
  ebpf_enabled: boolean;
  node_count: number;
  pod_count: number;
  gpu_count: number;
  last_seen: string;
  window_cost_usd: number;
  hourly_burn_usd: number;
  projected_monthly_usd: number;
  idle_cost_usd: number;
  idle_pct: number;
  efficiency_pct: number;
  cpu_util_pct: number;
  mem_util_pct: number;
  gpu_util_pct: number;
  spot_node_pct: number;
  carbon_kg: number;
  labels: Record<string, string>;
}

export interface NodeDetail {
  cluster_id: string;
  provider: string;
  region: string;
  zone: string;
  node_name: string;
  instance_type: string;
  capacity_type: string;
  architecture: string;
  os_image: string;
  kubelet_version: string;
  cpu_capacity_cores: number;
  cpu_usage_cores: number;
  cpu_util_pct: number;
  mem_capacity_gib: number;
  mem_usage_gib: number;
  mem_util_pct: number;
  gpu_count: number;
  gpu_model: string;
  gpu_utilization_pct: number;
  gpu_mem_used_gib: number;
  gpu_mem_total_gib: number;
  gpu_power_watts: number;
  hourly_cost_usd: number;
  monthly_cost_usd: number;
  pod_count: number;
  ready: boolean;
  labels: Record<string, string>;
}

export interface AllocationItem {
  name: string;
  cluster_id?: string;
  namespace?: string;
  controller_kind?: string;
  instance_type?: string;
  zone?: string;
  capacity_type?: string;
  pod_count: number;
  cpu_request_cores: number;
  cpu_usage_cores: number;
  mem_request_gib: number;
  mem_usage_gib: number;
  gpu_request: number;
  gpu_util_pct: number;
  pv_gib: number;
  net_cross_az_gib: number;
  net_egress_gib: number;
  cpu_cost_usd: number;
  mem_cost_usd: number;
  gpu_cost_usd: number;
  pv_cost_usd: number;
  network_cost_usd: number;
  idle_cost_usd: number;
  total_cost_usd: number;
  projected_month_usd: number;
  cpu_efficiency_pct: number;
  mem_efficiency_pct: number;
  total_efficiency_pct: number;
  carbon_kg: number;
}

export interface AllocationsResponse {
  window: string;
  aggregate_by: string;
  total_cost_usd: number;
  total_idle_usd: number;
  avg_efficiency_pct: number;
  items: AllocationItem[];
  time_series: TimeSeriesPoint[];
}

export interface ClusterDetailResponse {
  cluster: ClusterSummary;
  nodes: NodeDetail[];
  namespaces: AllocationItem[];
  time_series: TimeSeriesPoint[];
}

export interface GPUWorkload {
  cluster_id: string;
  namespace: string;
  controller_name: string;
  gpu_model: string;
  gpu_requested: number;
  avg_gpu_util_pct: number;
  peak_gpu_util_pct: number;
  avg_vram_used_gib: number;
  gpu_cost_usd: number;
  monthly_cost_usd: number;
  idle_waste_usd: number;
  efficiency_status: string;
}

export interface GPUAnalyticsResponse {
  window: string;
  total_gpus: number;
  total_gpu_cost_usd: number;
  projected_monthly_usd: number;
  estimated_idle_savings_monthly_usd: number;
  avg_utilization_pct: number;
  avg_vram_util_pct: number;
  total_power_kw: number;
  nodes: NodeDetail[];
  workloads: GPUWorkload[];
}

export interface RightsizingRecommendation {
  id: string;
  cluster_id: string;
  namespace: string;
  controller_kind: string;
  controller_name: string;
  container_name: string;
  pod_count: number;
  category: 'over-provisioned' | 'under-provisioned' | 'idle-gpu';
  severity: 'high' | 'medium' | 'low';
  confidence_pct: number;
  current_cpu_req_cores: number;
  p50_cpu_usage_cores: number;
  p95_cpu_usage_cores: number;
  p99_cpu_usage_cores: number;
  recommended_cpu_req_cores: number;
  current_mem_req_gib: number;
  p50_mem_usage_gib: number;
  p95_mem_usage_gib: number;
  p99_mem_usage_gib: number;
  recommended_mem_req_gib: number;
  current_monthly_cost_usd: number;
  monthly_savings_usd: number;
  annual_savings_usd: number;
  kubectl_patch: string;
  yaml_manifest_diff: string;
  reason: string;
}

export interface RightsizingResponse {
  window: string;
  profile: string;
  total_monthly_savings_usd: number;
  total_annual_savings_usd: number;
  over_provisioned_count: number;
  under_provisioned_count: number;
  idle_gpu_count: number;
  recommendations: RightsizingRecommendation[];
}

export interface AnomalyRecord {
  id: string;
  detected_at: string;
  cluster_id: string;
  namespace: string;
  workload: string;
  severity: 'critical' | 'high' | 'medium';
  metric: string;
  baseline_hourly_usd: number;
  current_hourly_usd: number;
  delta_pct: number;
  description: string;
  status: 'open' | 'acknowledged' | 'resolved';
}

export interface InstanceRate {
  provider: string;
  region: string;
  instance_type: string;
  capacity_type: string;
  vcpu: number;
  memory_gib: number;
  gpu_count: number;
  gpu_model: string;
  hourly_price_usd: number;
  cpu_weight: number;
  mem_weight: number;
  gpu_weight: number;
  carbon_g_per_kwh: number;
  source?: string;
  updated_at?: string;
}

export interface ProviderSyncStatus {
  provider: string;
  status: string;
  rates_updated: number;
  regions: string[];
  message?: string;
}

export interface PricingSyncStatus {
  enabled: boolean;
  interval_hours: number;
  in_progress: boolean;
  last_sync_at?: string;
  next_sync_at?: string;
  total_synced: number;
  persisted_loaded: number;
  providers: ProviderSyncStatus[];
}

export interface PricingResponse {
  rates: InstanceRate[];
  spot_multiplier: number;
  reserved_multiplier: number;
  sync_status?: PricingSyncStatus;
}

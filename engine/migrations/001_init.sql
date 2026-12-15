CREATE DATABASE IF NOT EXISTS velocost;

CREATE TABLE IF NOT EXISTS velocost.cluster_registry (
    cluster_id LowCardinality(String),
    display_name String,
    provider LowCardinality(String),
    region LowCardinality(String),
    k8s_version LowCardinality(String),
    agent_version LowCardinality(String),
    dcgm_enabled UInt8,
    ebpf_enabled UInt8,
    node_count UInt32,
    pod_count UInt32,
    gpu_count UInt32,
    labels Map(String, String),
    last_seen DateTime64(3)
) ENGINE = ReplacingMergeTree(last_seen)
ORDER BY (cluster_id);

CREATE TABLE IF NOT EXISTS velocost.node_snapshots (
    timestamp DateTime64(3),
    cluster_id LowCardinality(String),
    provider LowCardinality(String),
    region LowCardinality(String),
    zone LowCardinality(String),
    node_name String,
    instance_type LowCardinality(String),
    capacity_type LowCardinality(String),
    architecture LowCardinality(String),
    os_image LowCardinality(String),
    kubelet_version LowCardinality(String),
    cpu_capacity_cores Float64,
    cpu_allocatable_cores Float64,
    cpu_usage_cores Float64,
    mem_capacity_bytes UInt64,
    mem_allocatable_bytes UInt64,
    mem_usage_bytes UInt64,
    gpu_count UInt16,
    gpu_model LowCardinality(String),
    gpu_utilization_pct Float64,
    gpu_mem_used_bytes UInt64,
    gpu_mem_total_bytes UInt64,
    gpu_power_watts Float64,
    hourly_cost_usd Float64,
    cpu_hourly_cost_usd Float64,
    mem_hourly_cost_usd Float64,
    gpu_hourly_cost_usd Float64,
    conditions_ready UInt8,
    pod_count UInt32,
    labels Map(String, String)
) ENGINE = MergeTree()
PARTITION BY toYYYYMM(timestamp)
ORDER BY (cluster_id, node_name, timestamp)
TTL toDateTime(timestamp) + INTERVAL 90 DAY;

CREATE TABLE IF NOT EXISTS velocost.container_allocations (
    timestamp DateTime64(3),
    window_seconds UInt32,
    cluster_id LowCardinality(String),
    provider LowCardinality(String),
    region LowCardinality(String),
    zone LowCardinality(String),
    node_name LowCardinality(String),
    instance_type LowCardinality(String),
    capacity_type LowCardinality(String),
    namespace LowCardinality(String),
    controller_kind LowCardinality(String),
    controller_name String,
    pod_name String,
    container_name LowCardinality(String),
    team LowCardinality(String),
    service LowCardinality(String),
    environment LowCardinality(String),
    cpu_request_cores Float64,
    cpu_limit_cores Float64,
    cpu_usage_cores Float64,
    mem_request_bytes UInt64,
    mem_limit_bytes UInt64,
    mem_usage_bytes UInt64,
    gpu_request Float64,
    gpu_usage_pct Float64,
    gpu_mem_used_bytes UInt64,
    gpu_model LowCardinality(String),
    pv_bytes UInt64,
    pv_storage_class LowCardinality(String),
    net_rx_bytes UInt64,
    net_tx_bytes UInt64,
    net_cross_az_bytes UInt64,
    net_internet_egress_bytes UInt64,
    cpu_cost_usd Float64,
    mem_cost_usd Float64,
    gpu_cost_usd Float64,
    pv_cost_usd Float64,
    network_cost_usd Float64,
    shared_cost_usd Float64,
    idle_cost_usd Float64,
    total_cost_usd Float64,
    cpu_efficiency Float64,
    mem_efficiency Float64,
    total_efficiency Float64,
    carbon_grams Float64,
    labels Map(String, String)
) ENGINE = MergeTree()
PARTITION BY toYYYYMM(timestamp)
ORDER BY (cluster_id, namespace, controller_name, pod_name, container_name, timestamp)
TTL toDateTime(timestamp) + INTERVAL 90 DAY;

CREATE TABLE IF NOT EXISTS velocost.cost_anomalies (
    id String,
    detected_at DateTime64(3),
    cluster_id LowCardinality(String),
    namespace LowCardinality(String),
    workload String,
    severity LowCardinality(String),
    metric LowCardinality(String),
    baseline_hourly_usd Float64,
    current_hourly_usd Float64,
    delta_pct Float64,
    description String,
    status LowCardinality(String)
) ENGINE = ReplacingMergeTree(detected_at)
ORDER BY (id);

CREATE TABLE IF NOT EXISTS velocost.cloud_pricing_rates (
    provider LowCardinality(String),
    region LowCardinality(String),
    instance_type LowCardinality(String),
    capacity_type LowCardinality(String),
    vcpu UInt16,
    memory_gib Float64,
    gpu_count UInt16,
    gpu_model LowCardinality(String),
    hourly_price_usd Float64,
    cpu_weight Float64,
    mem_weight Float64,
    gpu_weight Float64,
    carbon_g_per_kwh Float64,
    source LowCardinality(String) DEFAULT 'built-in',
    updated_at DateTime64(3)
) ENGINE = ReplacingMergeTree(updated_at)
ORDER BY (provider, region, instance_type, capacity_type);

ALTER TABLE velocost.cloud_pricing_rates ADD COLUMN IF NOT EXISTS source LowCardinality(String) DEFAULT 'built-in';

package allocation

import (
	"math"
	"testing"

	telemetryv1 "github.com/velocost/velocost/engine/gen/telemetry/v1"
	"github.com/velocost/velocost/engine/internal/pricing"
)

func TestGKEAutopilotHasZeroIdleAndExactPodPricing(t *testing.T) {
	eng := NewEngine(pricing.NewCatalog())
	const gib = 1024 * 1024 * 1024

	batch := &telemetryv1.TelemetryBatch{
		Cluster: &telemetryv1.ClusterInfo{
			ClusterId: "gke-autopilot-eu",
			Provider:  "gcp",
			Region:    "europe-west1",
		},
		WindowSeconds: 3600,
		Nodes: []*telemetryv1.NodeMetric{
			{
				NodeName:            "gk3-prod-pool-abc",
				Region:              "europe-west1",
				InstanceType:        "e2-standard-16",
				CapacityType:        "autopilot",
				CpuCapacityCores:    16,
				CpuAllocatableCores: 15,
				MemCapacityBytes:    64 * gib,
				MemAllocatableBytes: 60 * gib,
				Ready:               true,
			},
		},
		Containers: []*telemetryv1.ContainerMetric{
			{
				NodeName:        "gk3-prod-pool-abc",
				Namespace:       "web",
				ControllerKind:  "Deployment",
				ControllerName:  "frontend",
				PodName:         "frontend-1",
				ContainerName:   "web",
				CpuRequestCores: 1.0,
				CpuUsageCores:   0.4,
				MemRequestBytes: 2 * gib,
				MemUsageBytes:   1 * gib,
				PvBytes:         100 * gib,
				PvStorageClass:  "standard-rwo",
			},
		},
	}

	res := eng.Process(batch)
	if len(res.Containers) != 1 {
		t.Fatalf("expected 1 container, got %d", len(res.Containers))
	}
	c := res.Containers[0]
	if c.IdleCostUSD != 0 {
		t.Fatalf("expected Autopilot idle cost to be 0, got %v", c.IdleCostUSD)
	}
	// europe-west1 multiplier is 1.10 -> CPU = 0.0445 * 1.10 = 0.04895, Mem = 2 * 0.0049225 * 1.10 = 0.0108295
	expectedCPU := 0.0445 * 1.10
	if math.Abs(c.CPUCostUSD-expectedCPU) > 1e-5 {
		t.Fatalf("expected Autopilot EU CPU cost %.5f, got %.5f", expectedCPU, c.CPUCostUSD)
	}
	// standard-rwo = $0.10/GB-mo -> 100GB / 730 = $0.0136986/hr
	if c.PVCostUSD < 0.013 || c.PVCostUSD > 0.0145 {
		t.Fatalf("unexpected standard-rwo PV hourly cost: %v", c.PVCostUSD)
	}
	// Node snapshot hourly cost on Autopilot should equal billed pod compute cost (not 16-core VM price)
	if math.Abs(res.Nodes[0].HourlyCostUSD-(c.CPUCostUSD+c.MemCostUSD)) > 1e-5 {
		t.Fatalf("expected Autopilot node hourly cost %.5f, got %.5f", c.CPUCostUSD+c.MemCostUSD, res.Nodes[0].HourlyCostUSD)
	}
}

func TestGKEStandardAppliesRegionalMultiplierAndIdleSlack(t *testing.T) {
	eng := NewEngine(pricing.NewCatalog())
	const gib = 1024 * 1024 * 1024

	batch := &telemetryv1.TelemetryBatch{
		Cluster: &telemetryv1.ClusterInfo{
			ClusterId: "gke-std-eu",
			Provider:  "gcp",
			Region:    "europe-west3",
		},
		WindowSeconds: 3600,
		Nodes: []*telemetryv1.NodeMetric{
			{
				NodeName:            "gke-std-pool-1",
				Region:              "europe-west3",
				InstanceType:        "e2-standard-8",
				CapacityType:        "on-demand",
				CpuCapacityCores:    8,
				CpuAllocatableCores: 8,
				MemCapacityBytes:    32 * gib,
				MemAllocatableBytes: 32 * gib,
				Ready:               true,
			},
		},
		Containers: []*telemetryv1.ContainerMetric{
			{
				NodeName:        "gke-std-pool-1",
				Namespace:       "api",
				ControllerKind:  "Deployment",
				ControllerName:  "orders",
				PodName:         "orders-1",
				ContainerName:   "api",
				CpuRequestCores: 2.0,
				CpuUsageCores:   1.5,
				MemRequestBytes: 8 * gib,
				MemUsageBytes:   6 * gib,
			},
		},
	}

	res := eng.Process(batch)
	// e2-standard-8 base = 0.268, europe-west3 multiplier = 1.23 -> ~0.3296/hr
	if res.Nodes[0].HourlyCostUSD < 0.32 || res.Nodes[0].HourlyCostUSD > 0.34 {
		t.Fatalf("expected europe-west3 e2-standard-8 hourly ~0.3296, got %v", res.Nodes[0].HourlyCostUSD)
	}
	c := res.Containers[0]
	// Pod uses 25% of node, so 75% should be attributed as idle slack
	if c.IdleCostUSD <= 0.20 {
		t.Fatalf("expected significant idle slack on 25%% utilized GKE Standard node, got %v", c.IdleCostUSD)
	}
}

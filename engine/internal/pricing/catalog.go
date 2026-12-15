package pricing

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
)

// InstanceRate defines hourly compute pricing and cost-split weights for a cloud or on-prem machine type.
type InstanceRate struct {
	Provider       string  `json:"provider"`
	Region         string  `json:"region"`
	InstanceType   string  `json:"instance_type"`
	CapacityType   string  `json:"capacity_type"`
	VCPU           uint16  `json:"vcpu"`
	MemoryGiB      float64 `json:"memory_gib"`
	GPUCount       uint16  `json:"gpu_count"`
	GPUModel       string  `json:"gpu_model"`
	HourlyPriceUSD float64 `json:"hourly_price_usd"`
	CPUWeight      float64 `json:"cpu_weight"`
	MemWeight      float64 `json:"mem_weight"`
	GPUWeight      float64 `json:"gpu_weight"`
	CarbonGPerKWh  float64 `json:"carbon_g_per_kwh"`
	Source         string  `json:"source"` // built-in | live-api | custom
	UpdatedAt      string  `json:"updated_at,omitempty"`
}

// NodeRateBreakdown gives per-hour resource pool pricing for a node.
type NodeRateBreakdown struct {
	TotalHourlyUSD float64
	CPUHourlyUSD   float64
	MemHourlyUSD   float64
	GPUHourlyUSD   float64
	CarbonGPerKWh  float64
}

// AutopilotUnitRates defines per-Pod resource rates for GKE Autopilot (no node idle slack).
type AutopilotUnitRates struct {
	CPUHourlyPerCore  float64
	MemHourlyPerGiB   float64
	GPUHourlyPerUnit  float64
	CarbonGPerKWh     float64
}

// Catalog provides multi-cloud instance, regional, Autopilot, storage, network, and carbon pricing.
type Catalog struct {
	mu           sync.RWMutex
	rates        map[string]InstanceRate // key: provider|instance_type
	storageRates map[string]float64      // USD per GB-month
	regionCarbon map[string]float64      // gCO2e per kWh
	regionMult   map[string]float64      // key: provider|region -> multiplier vs baseline region
}

func NewCatalog() *Catalog {
	c := &Catalog{
		rates:        make(map[string]InstanceRate),
		storageRates: make(map[string]float64),
		regionCarbon: make(map[string]float64),
		regionMult:   make(map[string]float64),
	}
	c.seedDefaults()
	return c
}

// LoadCustomFile merges user-defined JSON pricing rate cards (e.g. mounted via Helm ConfigMap).
func (c *Catalog) LoadCustomFile(path string) (int, error) {
	if strings.TrimSpace(path) == "" {
		return 0, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, fmt.Errorf("read custom pricing file %s: %w", path, err)
	}
	var rates []InstanceRate
	if err := json.Unmarshal(data, &rates); err != nil {
		return 0, fmt.Errorf("parse custom pricing file %s: %w", path, err)
	}
	for _, r := range rates {
		if r.Provider == "" || r.InstanceType == "" || r.HourlyPriceUSD <= 0 {
			continue
		}
		if r.CPUWeight+r.MemWeight+r.GPUWeight == 0 {
			if r.GPUCount > 0 {
				r.CPUWeight, r.MemWeight, r.GPUWeight = 0.15, 0.10, 0.75
			} else {
				r.CPUWeight, r.MemWeight, r.GPUWeight = 0.65, 0.35, 0
			}
		}
		if r.Source == "" {
			r.Source = "custom"
		}
		c.UpsertRate(r)
	}
	return len(rates), nil
}

func (c *Catalog) seedDefaults() {
	baseRates := []InstanceRate{
		// AWS EKS (us-east-1 baseline)
		{Provider: "aws", Region: "us-east-1", InstanceType: "t3.medium", CapacityType: "on-demand", VCPU: 2, MemoryGiB: 4, HourlyPriceUSD: 0.0416, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "aws", Region: "us-east-1", InstanceType: "t3.large", CapacityType: "on-demand", VCPU: 2, MemoryGiB: 8, HourlyPriceUSD: 0.0832, CPUWeight: 0.55, MemWeight: 0.45},
		{Provider: "aws", Region: "us-east-1", InstanceType: "t3.xlarge", CapacityType: "on-demand", VCPU: 4, MemoryGiB: 16, HourlyPriceUSD: 0.1664, CPUWeight: 0.60, MemWeight: 0.40},
		{Provider: "aws", Region: "us-east-1", InstanceType: "m5.xlarge", CapacityType: "on-demand", VCPU: 4, MemoryGiB: 16, HourlyPriceUSD: 0.192, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "aws", Region: "us-east-1", InstanceType: "m5.2xlarge", CapacityType: "on-demand", VCPU: 8, MemoryGiB: 32, HourlyPriceUSD: 0.384, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "aws", Region: "us-east-1", InstanceType: "m6i.xlarge", CapacityType: "on-demand", VCPU: 4, MemoryGiB: 16, HourlyPriceUSD: 0.192, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "aws", Region: "us-east-1", InstanceType: "m6i.2xlarge", CapacityType: "on-demand", VCPU: 8, MemoryGiB: 32, HourlyPriceUSD: 0.384, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "aws", Region: "us-east-1", InstanceType: "m6i.4xlarge", CapacityType: "on-demand", VCPU: 16, MemoryGiB: 64, HourlyPriceUSD: 0.768, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "aws", Region: "us-east-1", InstanceType: "m7i.2xlarge", CapacityType: "on-demand", VCPU: 8, MemoryGiB: 32, HourlyPriceUSD: 0.4032, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "aws", Region: "us-east-1", InstanceType: "c6i.2xlarge", CapacityType: "on-demand", VCPU: 8, MemoryGiB: 16, HourlyPriceUSD: 0.340, CPUWeight: 0.76, MemWeight: 0.24},
		{Provider: "aws", Region: "us-east-1", InstanceType: "c7g.2xlarge", CapacityType: "on-demand", VCPU: 8, MemoryGiB: 16, HourlyPriceUSD: 0.290, CPUWeight: 0.76, MemWeight: 0.24},
		{Provider: "aws", Region: "us-east-1", InstanceType: "c7g.4xlarge", CapacityType: "on-demand", VCPU: 16, MemoryGiB: 32, HourlyPriceUSD: 0.580, CPUWeight: 0.76, MemWeight: 0.24},
		{Provider: "aws", Region: "us-east-1", InstanceType: "r6i.2xlarge", CapacityType: "on-demand", VCPU: 8, MemoryGiB: 64, HourlyPriceUSD: 0.504, CPUWeight: 0.45, MemWeight: 0.55},
		{Provider: "aws", Region: "us-east-1", InstanceType: "r6i.4xlarge", CapacityType: "on-demand", VCPU: 16, MemoryGiB: 128, HourlyPriceUSD: 1.008, CPUWeight: 0.45, MemWeight: 0.55},
		{Provider: "aws", Region: "us-east-1", InstanceType: "g5.xlarge", CapacityType: "on-demand", VCPU: 4, MemoryGiB: 16, GPUCount: 1, GPUModel: "NVIDIA A10G", HourlyPriceUSD: 1.006, CPUWeight: 0.18, MemWeight: 0.10, GPUWeight: 0.72},
		{Provider: "aws", Region: "us-east-1", InstanceType: "g5.4xlarge", CapacityType: "on-demand", VCPU: 16, MemoryGiB: 64, GPUCount: 1, GPUModel: "NVIDIA A10G", HourlyPriceUSD: 1.624, CPUWeight: 0.20, MemWeight: 0.12, GPUWeight: 0.68},
		{Provider: "aws", Region: "us-east-1", InstanceType: "p4d.24xlarge", CapacityType: "on-demand", VCPU: 96, MemoryGiB: 1152, GPUCount: 8, GPUModel: "NVIDIA A100-SXM4-40GB", HourlyPriceUSD: 32.772, CPUWeight: 0.08, MemWeight: 0.07, GPUWeight: 0.85},
		{Provider: "aws", Region: "us-east-1", InstanceType: "p5.48xlarge", CapacityType: "on-demand", VCPU: 192, MemoryGiB: 2048, GPUCount: 8, GPUModel: "NVIDIA H100-80GB", HourlyPriceUSD: 98.32, CPUWeight: 0.06, MemWeight: 0.06, GPUWeight: 0.88},

		// GCP GKE (us-central1 baseline — automatically scaled by RegionMultiplier for EU/Asia/other US regions)
		{Provider: "gcp", Region: "us-central1", InstanceType: "e2-micro", CapacityType: "on-demand", VCPU: 2, MemoryGiB: 1, HourlyPriceUSD: 0.0084, CPUWeight: 0.70, MemWeight: 0.30},
		{Provider: "gcp", Region: "us-central1", InstanceType: "e2-small", CapacityType: "on-demand", VCPU: 2, MemoryGiB: 2, HourlyPriceUSD: 0.0168, CPUWeight: 0.68, MemWeight: 0.32},
		{Provider: "gcp", Region: "us-central1", InstanceType: "e2-medium", CapacityType: "on-demand", VCPU: 2, MemoryGiB: 4, HourlyPriceUSD: 0.0335, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "e2-standard-2", CapacityType: "on-demand", VCPU: 2, MemoryGiB: 8, HourlyPriceUSD: 0.0670, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "e2-standard-4", CapacityType: "on-demand", VCPU: 4, MemoryGiB: 16, HourlyPriceUSD: 0.1340, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "e2-standard-8", CapacityType: "on-demand", VCPU: 8, MemoryGiB: 32, HourlyPriceUSD: 0.2680, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "e2-standard-16", CapacityType: "on-demand", VCPU: 16, MemoryGiB: 64, HourlyPriceUSD: 0.5360, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "e2-standard-32", CapacityType: "on-demand", VCPU: 32, MemoryGiB: 128, HourlyPriceUSD: 1.0720, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "n2-standard-2", CapacityType: "on-demand", VCPU: 2, MemoryGiB: 8, HourlyPriceUSD: 0.0971, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "n2-standard-4", CapacityType: "on-demand", VCPU: 4, MemoryGiB: 16, HourlyPriceUSD: 0.1942, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "n2-standard-8", CapacityType: "on-demand", VCPU: 8, MemoryGiB: 32, HourlyPriceUSD: 0.3885, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "n2-standard-16", CapacityType: "on-demand", VCPU: 16, MemoryGiB: 64, HourlyPriceUSD: 0.7770, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "n2-standard-32", CapacityType: "on-demand", VCPU: 32, MemoryGiB: 128, HourlyPriceUSD: 1.5540, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "n2d-standard-4", CapacityType: "on-demand", VCPU: 4, MemoryGiB: 16, HourlyPriceUSD: 0.1690, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "n2d-standard-8", CapacityType: "on-demand", VCPU: 8, MemoryGiB: 32, HourlyPriceUSD: 0.3380, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "n2d-standard-16", CapacityType: "on-demand", VCPU: 16, MemoryGiB: 64, HourlyPriceUSD: 0.6760, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "c2-standard-4", CapacityType: "on-demand", VCPU: 4, MemoryGiB: 16, HourlyPriceUSD: 0.2088, CPUWeight: 0.72, MemWeight: 0.28},
		{Provider: "gcp", Region: "us-central1", InstanceType: "c2-standard-8", CapacityType: "on-demand", VCPU: 8, MemoryGiB: 32, HourlyPriceUSD: 0.4176, CPUWeight: 0.72, MemWeight: 0.28},
		{Provider: "gcp", Region: "us-central1", InstanceType: "c3-standard-4", CapacityType: "on-demand", VCPU: 4, MemoryGiB: 16, HourlyPriceUSD: 0.2088, CPUWeight: 0.70, MemWeight: 0.30},
		{Provider: "gcp", Region: "us-central1", InstanceType: "c3-standard-8", CapacityType: "on-demand", VCPU: 8, MemoryGiB: 32, HourlyPriceUSD: 0.4176, CPUWeight: 0.70, MemWeight: 0.30},
		{Provider: "gcp", Region: "us-central1", InstanceType: "t2d-standard-4", CapacityType: "on-demand", VCPU: 4, MemoryGiB: 16, HourlyPriceUSD: 0.1690, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "t2d-standard-8", CapacityType: "on-demand", VCPU: 8, MemoryGiB: 32, HourlyPriceUSD: 0.3380, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "gcp", Region: "us-central1", InstanceType: "g2-standard-4", CapacityType: "on-demand", VCPU: 4, MemoryGiB: 16, GPUCount: 1, GPUModel: "NVIDIA L4", HourlyPriceUSD: 0.7070, CPUWeight: 0.18, MemWeight: 0.10, GPUWeight: 0.72},
		{Provider: "gcp", Region: "us-central1", InstanceType: "g2-standard-8", CapacityType: "on-demand", VCPU: 8, MemoryGiB: 32, GPUCount: 1, GPUModel: "NVIDIA L4", HourlyPriceUSD: 1.0400, CPUWeight: 0.20, MemWeight: 0.12, GPUWeight: 0.68},
		{Provider: "gcp", Region: "us-central1", InstanceType: "g2-standard-16", CapacityType: "on-demand", VCPU: 16, MemoryGiB: 64, GPUCount: 1, GPUModel: "NVIDIA L4", HourlyPriceUSD: 1.3720, CPUWeight: 0.22, MemWeight: 0.13, GPUWeight: 0.65},
		{Provider: "gcp", Region: "us-central1", InstanceType: "a2-highgpu-1g", CapacityType: "on-demand", VCPU: 12, MemoryGiB: 85, GPUCount: 1, GPUModel: "NVIDIA A100-40GB", HourlyPriceUSD: 3.6730, CPUWeight: 0.12, MemWeight: 0.08, GPUWeight: 0.80},
		{Provider: "gcp", Region: "us-central1", InstanceType: "a2-highgpu-2g", CapacityType: "on-demand", VCPU: 24, MemoryGiB: 170, GPUCount: 2, GPUModel: "NVIDIA A100-40GB", HourlyPriceUSD: 7.3460, CPUWeight: 0.12, MemWeight: 0.08, GPUWeight: 0.80},
		{Provider: "gcp", Region: "us-central1", InstanceType: "a3-highgpu-8g", CapacityType: "on-demand", VCPU: 208, MemoryGiB: 1872, GPUCount: 8, GPUModel: "NVIDIA H100-80GB", HourlyPriceUSD: 88.490, CPUWeight: 0.06, MemWeight: 0.06, GPUWeight: 0.88},

		// Azure AKS (westeurope baseline)
		{Provider: "azure", Region: "westeurope", InstanceType: "Standard_B4ms", CapacityType: "on-demand", VCPU: 4, MemoryGiB: 16, HourlyPriceUSD: 0.166, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "azure", Region: "westeurope", InstanceType: "Standard_D4s_v5", CapacityType: "on-demand", VCPU: 4, MemoryGiB: 16, HourlyPriceUSD: 0.192, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "azure", Region: "westeurope", InstanceType: "Standard_D8s_v5", CapacityType: "on-demand", VCPU: 8, MemoryGiB: 32, HourlyPriceUSD: 0.384, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "azure", Region: "westeurope", InstanceType: "Standard_D16s_v5", CapacityType: "on-demand", VCPU: 16, MemoryGiB: 64, HourlyPriceUSD: 0.768, CPUWeight: 0.65, MemWeight: 0.35},
		{Provider: "azure", Region: "westeurope", InstanceType: "Standard_E8s_v5", CapacityType: "on-demand", VCPU: 8, MemoryGiB: 64, HourlyPriceUSD: 0.504, CPUWeight: 0.45, MemWeight: 0.55},
		{Provider: "azure", Region: "westeurope", InstanceType: "Standard_E16s_v5", CapacityType: "on-demand", VCPU: 16, MemoryGiB: 128, HourlyPriceUSD: 1.008, CPUWeight: 0.45, MemWeight: 0.55},
		{Provider: "azure", Region: "westeurope", InstanceType: "Standard_NC24ads_A100_v4", CapacityType: "on-demand", VCPU: 24, MemoryGiB: 220, GPUCount: 1, GPUModel: "NVIDIA A100-80GB", HourlyPriceUSD: 3.673, CPUWeight: 0.12, MemWeight: 0.08, GPUWeight: 0.80},

		// On-Prem Bare Metal (amortized CapEx + power + rack OpEx)
		{Provider: "onprem", Region: "dc-frankfurt-1", InstanceType: "bm-epyc-64c-256g", CapacityType: "owned", VCPU: 64, MemoryGiB: 256, HourlyPriceUSD: 1.150, CPUWeight: 0.62, MemWeight: 0.38},
		{Provider: "onprem", Region: "dc-frankfurt-1", InstanceType: "bm-h100-4x", CapacityType: "owned", VCPU: 96, MemoryGiB: 512, GPUCount: 4, GPUModel: "NVIDIA H100-80GB", HourlyPriceUSD: 14.800, CPUWeight: 0.10, MemWeight: 0.08, GPUWeight: 0.82},
	}

	// Regional pricing multipliers relative to each cloud's baseline region
	c.regionMult = map[string]float64{
		// GCP (baseline: us-central1 = 1.00)
		"gcp|us-central1":          1.00,
		"gcp|us-east1":             1.00,
		"gcp|us-west1":             1.00,
		"gcp|us-east4":             1.11,
		"gcp|us-east5":             1.05,
		"gcp|us-south1":            1.08,
		"gcp|us-west2":             1.18,
		"gcp|us-west4":             1.08,
		"gcp|northamerica-northeast1": 1.10,
		"gcp|europe-west1":         1.10,
		"gcp|europe-west2":         1.21,
		"gcp|europe-west3":         1.23,
		"gcp|europe-west4":         1.10,
		"gcp|europe-west6":         1.30,
		"gcp|europe-west8":         1.15,
		"gcp|europe-west9":         1.15,
		"gcp|europe-central2":      1.15,
		"gcp|europe-north1":        1.10,
		"gcp|asia-east1":           1.12,
		"gcp|asia-east2":           1.24,
		"gcp|asia-southeast1":      1.14,
		"gcp|asia-northeast1":      1.27,
		"gcp|asia-south1":          1.12,
		"gcp|australia-southeast1": 1.27,
		"gcp|southamerica-east1":   1.36,

		// AWS (baseline: us-east-1 = 1.00)
		"aws|us-east-1":      1.00,
		"aws|us-east-2":      1.00,
		"aws|us-west-2":      1.00,
		"aws|us-west-1":      1.12,
		"aws|eu-west-1":      1.10,
		"aws|eu-west-2":      1.14,
		"aws|eu-central-1":   1.14,
		"aws|eu-north-1":     1.05,
		"aws|ap-southeast-1": 1.16,
		"aws|ap-northeast-1": 1.20,

		// Azure (baseline: westeurope = 1.00)
		"azure|westeurope":  1.00,
		"azure|northeurope": 0.98,
		"azure|eastus":      0.92,
		"azure|eastus2":     0.92,
		"azure|westus2":     0.94,
	}

	c.regionCarbon = map[string]float64{
		"us-east-1":          379.0,
		"us-east-2":          410.0,
		"us-west-2":          115.0,
		"eu-west-1":          278.0,
		"eu-central-1":       338.0,
		"us-central1":        410.0,
		"us-east1":           480.0,
		"us-east4":           340.0,
		"us-west1":           95.0,
		"europe-west1":       165.0,
		"europe-west2":       185.0,
		"europe-west3":       310.0,
		"europe-west4":       285.0,
		"europe-west6":       35.0,
		"europe-north1":      85.0,
		"asia-southeast1":    435.0,
		"asia-northeast1":    460.0,
		"westeurope":         268.0,
		"northeurope":        275.0,
		"eastus":             365.0,
		"dc-frankfurt-1":     295.0,
		"default":            320.0,
	}

	for _, r := range baseRates {
		r.CarbonGPerKWh = c.CarbonIntensity(r.Region)
		r.Source = "built-in"
		c.rates[rateKey(r.Provider, r.InstanceType)] = r
	}

	// Storage per GB-month in USD (AWS, GCP/GKE, Azure, On-Prem)
	c.storageRates = map[string]float64{
		// AWS EBS
		"gp3": 0.08,
		"gp2": 0.10,
		"io2": 0.125,
		// GCP / GKE Persistent Disk, Hyperdisk & Filestore
		"standard-rwo":       0.10, // GKE default balanced PD
		"balanced-rwo":       0.10,
		"pd-balanced":        0.10,
		"premium-rwo":        0.17, // GKE SSD PD
		"pd-ssd":             0.17,
		"standard":           0.04, // GKE standard HDD PD
		"pd-standard":        0.04,
		"hyperdisk-balanced": 0.08,
		"hyperdisk-extreme":  0.125,
		"standard-rwx":       0.20, // Filestore Basic HDD
		"enterprise-rwx":     0.30, // Filestore Enterprise
		// Azure Disk
		"managed-premium": 0.135,
		"managed-csi":     0.075,
		// On-Prem
		"local-nvme": 0.05,
		"local-path": 0.04,
		"longhorn":   0.05,
		"ceph-rbd":   0.045,
		"default":    0.09,
	}
}

func rateKey(provider, instanceType string) string {
	return strings.ToLower(provider) + "|" + strings.ToLower(instanceType)
}

func regionalRateKey(provider, region, instanceType string) string {
	return strings.ToLower(provider) + "|" + strings.ToLower(region) + "|" + strings.ToLower(instanceType)
}

// RegionMultiplier returns the regional price scaling factor for a provider and region.
func (c *Catalog) RegionMultiplier(provider, region string) float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if m, ok := c.regionMult[strings.ToLower(provider)+"|"+strings.ToLower(region)]; ok {
		return m
	}
	return 1.0
}

// CapacityMultiplier adjusts base on-demand rate for Spot, Preemptible, or Reserved commitments.
func CapacityMultiplier(capacityType string) float64 {
	switch strings.ToLower(capacityType) {
	case "spot", "preemptible":
		return 0.34
	case "autopilot-spot":
		return 0.40
	case "reserved", "savings-plan", "cud":
		return 0.62
	case "owned":
		return 1.0
	default:
		return 1.0
	}
}

// AutopilotRates returns official GKE Autopilot per-Pod unit rates scaled for region & Spot.
func (c *Catalog) AutopilotRates(region, gpuModel string, isSpot bool) AutopilotUnitRates {
	rm := c.RegionMultiplier("gcp", region)
	mult := rm
	if isSpot {
		mult *= CapacityMultiplier("autopilot-spot")
	}

	// GKE Autopilot general-purpose list rates (us-central1 baseline)
	cpuHr := 0.0445 * mult
	memHr := 0.0049225 * mult

	var gpuHr float64
	gm := strings.ToUpper(gpuModel)
	switch {
	case strings.Contains(gm, "H100"):
		gpuHr = 10.50 * mult
	case strings.Contains(gm, "A100-80"), strings.Contains(gm, "A100_80"):
		gpuHr = 3.93 * mult
	case strings.Contains(gm, "A100"):
		gpuHr = 2.93 * mult
	case strings.Contains(gm, "L4"):
		gpuHr = 0.70 * mult
	case strings.Contains(gm, "T4"):
		gpuHr = 0.35 * mult
	default:
		gpuHr = 0.70 * mult
	}

	return AutopilotUnitRates{
		CPUHourlyPerCore: cpuHr,
		MemHourlyPerGiB:  memHr,
		GPUHourlyPerUnit: gpuHr,
		CarbonGPerKWh:    c.CarbonIntensity(region),
	}
}

// LookupNode computes hourly pricing breakdown for a node, applying regional & capacity multipliers.
func (c *Catalog) LookupNode(provider, region, instanceType, capacityType string, cpuCores float64, memBytes uint64, gpuCount uint32) NodeRateBreakdown {
	c.mu.RLock()
	rate, ok := c.rates[regionalRateKey(provider, region, instanceType)]
	if !ok {
		rate, ok = c.rates[rateKey(provider, instanceType)]
	}
	c.mu.RUnlock()

	carbon := c.CarbonIntensity(region)
	capMult := CapacityMultiplier(capacityType)
	regMult := c.RegionMultiplier(provider, region)

	if ok {
		// Only apply regional multiplier if the stored rate is from a different region than the node
		effectiveRegMult := regMult
		if strings.EqualFold(rate.Region, region) {
			effectiveRegMult = 1.0
		}
		total := rate.HourlyPriceUSD * capMult * effectiveRegMult
		return NodeRateBreakdown{
			TotalHourlyUSD: round4(total),
			CPUHourlyUSD:   round4(total * rate.CPUWeight),
			MemHourlyUSD:   round4(total * rate.MemWeight),
			GPUHourlyUSD:   round4(total * rate.GPUWeight),
			CarbonGPerKWh:  carbon,
		}
	}

	// Family-aware estimator for custom GCP shapes (e2-custom-*, n2-custom-*, etc.) and unlisted instances
	memGiB := float64(memBytes) / (1024 * 1024 * 1024)
	cpuUnit, memUnit := 0.031, 0.0042
	itLower := strings.ToLower(instanceType)
	if strings.EqualFold(provider, "gcp") {
		switch {
		case strings.HasPrefix(itLower, "e2-"):
			cpuUnit, memUnit = 0.02181, 0.00292
		case strings.HasPrefix(itLower, "n2d-"), strings.HasPrefix(itLower, "t2d-"):
			cpuUnit, memUnit = 0.0275, 0.00368
		case strings.HasPrefix(itLower, "n2-"):
			cpuUnit, memUnit = 0.03161, 0.004237
		case strings.HasPrefix(itLower, "c2-"), strings.HasPrefix(itLower, "c3-"):
			cpuUnit, memUnit = 0.0355, 0.0045
		}
	}

	cpuCost := cpuCores * cpuUnit * capMult * regMult
	memCost := memGiB * memUnit * capMult * regMult
	gpuCost := float64(gpuCount) * 2.40 * capMult * regMult
	total := cpuCost + memCost + gpuCost
	if total <= 0 {
		total = 0.05
	}
	return NodeRateBreakdown{
		TotalHourlyUSD: round4(total),
		CPUHourlyUSD:   round4(cpuCost),
		MemHourlyUSD:   round4(memCost),
		GPUHourlyUSD:   round4(gpuCost),
		CarbonGPerKWh:  carbon,
	}
}

func (c *Catalog) StorageHourlyUSD(storageClass string, bytes uint64) float64 {
	if bytes == 0 {
		return 0
	}
	c.mu.RLock()
	ratePerGBMonth, ok := c.storageRates[strings.ToLower(storageClass)]
	if !ok {
		ratePerGBMonth = c.storageRates["default"]
	}
	c.mu.RUnlock()

	gb := float64(bytes) / (1024 * 1024 * 1024)
	return (gb * ratePerGBMonth) / 730.0
}

func (c *Catalog) NetworkCostUSD(provider string, crossAZBytes, internetEgressBytes uint64) float64 {
	crossAZRate := 0.01
	egressRate := 0.085
	switch strings.ToLower(provider) {
	case "aws":
		crossAZRate = 0.02
		egressRate = 0.09
	case "gcp":
		crossAZRate = 0.01
		egressRate = 0.085
	case "azure":
		crossAZRate = 0.01
		egressRate = 0.087
	case "onprem":
		crossAZRate = 0.001
		egressRate = 0.015
	}
	crossGB := float64(crossAZBytes) / (1024 * 1024 * 1024)
	egressGB := float64(internetEgressBytes) / (1024 * 1024 * 1024)
	return crossGB*crossAZRate + egressGB*egressRate
}

func (c *Catalog) CarbonIntensity(region string) float64 {
	c.mu.RLock()
	defer c.mu.RUnlock()
	if v, ok := c.regionCarbon[strings.ToLower(region)]; ok {
		return v
	}
	return c.regionCarbon["default"]
}

func (c *Catalog) ListRates() []InstanceRate {
	c.mu.RLock()
	defer c.mu.RUnlock()
	seen := make(map[string]InstanceRate)
	for _, r := range c.rates {
		k := strings.ToLower(r.Provider) + "|" + strings.ToLower(r.Region) + "|" + strings.ToLower(r.InstanceType)
		prev, exists := seen[k]
		if !exists || r.Source == "custom" || (r.Source == "live-api" && prev.Source == "built-in") {
			seen[k] = r
		}
	}
	out := make([]InstanceRate, 0, len(seen))
	for _, r := range seen {
		out = append(out, r)
	}
	return out
}

func (c *Catalog) UpsertRate(r InstanceRate) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r.CarbonGPerKWh == 0 {
		if v, ok := c.regionCarbon[strings.ToLower(r.Region)]; ok {
			r.CarbonGPerKWh = v
		} else {
			r.CarbonGPerKWh = c.regionCarbon["default"]
		}
	}
	if r.Source == "" {
		r.Source = "custom"
	}
	// Do not overwrite user custom overrides with live-api updates
	baseKey := rateKey(r.Provider, r.InstanceType)
	if existing, ok := c.rates[baseKey]; !ok || r.Source == "custom" || existing.Source != "custom" {
		c.rates[baseKey] = r
	}
	if r.Region != "" && !strings.EqualFold(r.Region, "default") {
		rk := regionalRateKey(r.Provider, r.Region, r.InstanceType)
		if existing, ok := c.rates[rk]; !ok || r.Source == "custom" || existing.Source != "custom" {
			c.rates[rk] = r
		}
	}
}

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}

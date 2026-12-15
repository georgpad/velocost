package collector

import (
	"encoding/json"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func TestApplyKubeletSummaryAndNetDeltas(t *testing.T) {
	payload := `{
		"node": {
			"nodeName": "ip-10-0-1-10",
			"cpu": {"usageNanoCores": 2500000000},
			"memory": {"workingSetBytes": 8589934592}
		},
		"pods": [{
			"podRef": {"name": "api-0", "namespace": "payments"},
			"containers": [{
				"name": "app",
				"cpu": {"usageNanoCores": 750000000},
				"memory": {"workingSetBytes": 1073741824}
			}],
			"network": {"rxBytes": 1000000, "txBytes": 500000}
		}]
	}`

	var sum kubeletSummary
	if err := json.Unmarshal([]byte(payload), &sum); err != nil {
		t.Fatalf("unmarshal summary: %v", err)
	}

	nodeStats := map[string]nodeUsage{}
	contStats := map[string]containerUsage{}
	rawNet := map[string]netCounters{}
	applyKubeletSummary("ip-10-0-1-10", &sum, nodeStats, contStats, rawNet)

	if got := nodeStats["ip-10-0-1-10"].CPUCores; got != 2.5 {
		t.Fatalf("expected node CPU 2.5, got %v", got)
	}
	if got := contStats["payments/api-0/app"].CPUCores; got != 0.75 {
		t.Fatalf("expected container CPU 0.75, got %v", got)
	}
	if got := rawNet["payments/api-0"].TxBytes; got != 500000 {
		t.Fatalf("expected raw tx 500000, got %v", got)
	}

	kc := &KubernetesCollector{prevNet: map[string]netCounters{}}
	first := kc.computeNetDeltas(rawNet)
	if len(first) != 0 {
		t.Fatalf("first tick should establish baseline without delta, got %v", first)
	}

	second := kc.computeNetDeltas(map[string]netCounters{
		"payments/api-0": {RxBytes: 1250000, TxBytes: 800000},
	})
	if second["payments/api-0"].RxBytes != 250000 || second["payments/api-0"].TxBytes != 300000 {
		t.Fatalf("unexpected deltas: %+v", second["payments/api-0"])
	}

	// Counter reset on pod restart
	third := kc.computeNetDeltas(map[string]netCounters{
		"payments/api-0": {RxBytes: 12000, TxBytes: 4000},
	})
	if third["payments/api-0"].RxBytes != 12000 || third["payments/api-0"].TxBytes != 4000 {
		t.Fatalf("unexpected counter-reset deltas: %+v", third["payments/api-0"])
	}
}

func TestParseDCGMMetrics(t *testing.T) {
	sample := `
# HELP DCGM_FI_DEV_GPU_UTIL GPU utilization (in %).
DCGM_FI_DEV_GPU_UTIL{gpu="0",Hostname="gpu-node-1",namespace="llm",pod="vllm-0",container="vllm"} 84.5
DCGM_FI_DEV_FB_USED{gpu="0",Hostname="gpu-node-1",namespace="llm",pod="vllm-0",container="vllm"} 49152
DCGM_FI_DEV_FB_FREE{gpu="0",Hostname="gpu-node-1",namespace="llm",pod="vllm-0",container="vllm"} 32768
DCGM_FI_DEV_POWER_USAGE{gpu="0",Hostname="gpu-node-1",namespace="llm",pod="vllm-0",container="vllm"} 412.3
`
	snap := parseDCGMMetrics(strings.NewReader(sample))
	ns := snap.ByNode["gpu-node-1"]
	if ns == nil || ns.UtilPct != 84.5 || ns.PowerWatts != 412.3 {
		t.Fatalf("unexpected node DCGM stats: %+v", ns)
	}
	ps := snap.ByContainer["llm/vllm-0/vllm"]
	if ps == nil || ps.UtilPct != 84.5 || ps.MemUsedMiB != 49152 {
		t.Fatalf("unexpected container DCGM stats: %+v", ps)
	}
}

func TestDetectClusterProviderAndRegion(t *testing.T) {
	nodes := []corev1.Node{
		{
			ObjectMeta: metav1.ObjectMeta{
				Name:   "node-1",
				Labels: map[string]string{"topology.kubernetes.io/region": "eu-central-1"},
			},
			Spec: corev1.NodeSpec{ProviderID: "aws:///eu-central-1a/i-0123456789"},
		},
	}
	p, r := detectClusterProviderAndRegion(nodes, "auto", "auto")
	if p != "aws" || r != "eu-central-1" {
		t.Fatalf("expected aws/eu-central-1, got %s/%s", p, r)
	}
}

func TestInferCapacityTypeAutopilot(t *testing.T) {
	if got := inferCapacityType(map[string]string{"cloud.google.com/gke-autopilot": "true"}, "gk3-prod-pool-1", "gcp"); got != "autopilot" {
		t.Fatalf("expected autopilot, got %s", got)
	}
	if got := inferCapacityType(map[string]string{"cloud.google.com/gke-spot": "true"}, "gk3-prod-pool-2", "gcp"); got != "autopilot-spot" {
		t.Fatalf("expected autopilot-spot, got %s", got)
	}
	if got := inferCapacityType(map[string]string{"cloud.google.com/gke-spot": "true"}, "gke-std-pool-1", "gcp"); got != "spot" {
		t.Fatalf("expected spot, got %s", got)
	}
	if got := inferCapacityType(map[string]string{}, "gke-std-pool-2", "gcp"); got != "on-demand" {
		t.Fatalf("expected on-demand, got %s", got)
	}
}

func TestDeriveHardwareInstanceType(t *testing.T) {
	const gib = 1024 * 1024 * 1024
	if got := deriveHardwareInstanceType("onprem", 16, 64*gib, 0); got != "onprem-16c-64g" {
		t.Fatalf("expected onprem-16c-64g, got %s", got)
	}
	if got := deriveHardwareInstanceType("onprem", 32, 256*gib, 2); got != "onprem-32c-256g-2gpu" {
		t.Fatalf("expected onprem-32c-256g-2gpu, got %s", got)
	}
}

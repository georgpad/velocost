package collector

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	"k8s.io/client-go/tools/clientcmd"

	telemetryv1 "github.com/velocost/velocost/agent/gen/telemetry/v1"
	"github.com/velocost/velocost/agent/internal/config"
)

const AgentVersion = "1.0.0"

// kubeletSummary mirrors the subset of kubelet /stats/summary JSON needed for FinOps telemetry.
type kubeletSummary struct {
	Node struct {
		NodeName string `json:"nodeName"`
		CPU      *struct {
			UsageNanoCores *uint64 `json:"usageNanoCores"`
		} `json:"cpu"`
		Memory *struct {
			WorkingSetBytes *uint64 `json:"workingSetBytes"`
			UsageBytes      *uint64 `json:"usageBytes"`
		} `json:"memory"`
	} `json:"node"`
	Pods []struct {
		PodRef struct {
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
		} `json:"podRef"`
		Containers []struct {
			Name string `json:"name"`
			CPU  *struct {
				UsageNanoCores *uint64 `json:"usageNanoCores"`
			} `json:"cpu"`
			Memory *struct {
				WorkingSetBytes *uint64 `json:"workingSetBytes"`
				UsageBytes      *uint64 `json:"usageBytes"`
			} `json:"memory"`
		} `json:"containers"`
		Network *struct {
			RxBytes    *uint64 `json:"rxBytes"`
			TxBytes    *uint64 `json:"txBytes"`
			Interfaces []struct {
				Name    string  `json:"name"`
				RxBytes *uint64 `json:"rxBytes"`
				TxBytes *uint64 `json:"txBytes"`
			} `json:"interfaces"`
		} `json:"network"`
	} `json:"pods"`
}

// metricsServerNodeList & metricsServerPodList decode metrics.k8s.io/v1beta1 responses as fallback.
type metricsServerNodeList struct {
	Items []struct {
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Usage map[string]string `json:"usage"`
	} `json:"items"`
}

type metricsServerPodList struct {
	Items []struct {
		Metadata struct {
			Name      string `json:"name"`
			Namespace string `json:"namespace"`
		} `json:"metadata"`
		Containers []struct {
			Name  string            `json:"name"`
			Usage map[string]string `json:"usage"`
		} `json:"containers"`
	} `json:"items"`
}

type containerUsage struct {
	CPUCores float64
	MemBytes uint64
	HasData  bool
}

type nodeUsage struct {
	CPUCores float64
	MemBytes uint64
	HasData  bool
}

type netCounters struct {
	RxBytes uint64
	TxBytes uint64
}

type dcgmNodeStats struct {
	UtilPct    float64
	MemUsedMiB float64
	MemFreeMiB float64
	PowerWatts float64
	Count      int
}

type dcgmPodStats struct {
	UtilPct    float64
	MemUsedMiB float64
	Count      int
}

type dcgmSnapshot struct {
	ByNode      map[string]*dcgmNodeStats
	ByContainer map[string]*dcgmPodStats // key: ns/pod/container or ns/pod
}

// KubernetesCollector scrapes real cluster data from:
// 1. Kubernetes API (Nodes, Pods, PVCs, StorageClasses)
// 2. Kubelet /stats/summary via API node proxy (real CPU, WorkingSet Memory, Network RX/TX deltas)
// 3. metrics.k8s.io/v1beta1 fallback (when nodes/proxy is restricted)
// 4. NVIDIA DCGM Exporter Prometheus metrics (per-node and per-container GPU SM util, VRAM, Watts)
type KubernetesCollector struct {
	cfg       *config.Config
	clientset *kubernetes.Clientset
	httpCli   *http.Client

	netMu   sync.Mutex
	prevNet map[string]netCounters // key: ns/pod
}

func NewKubernetesCollector(cfg *config.Config) (*KubernetesCollector, error) {
	restCfg, err := rest.InClusterConfig()
	if err != nil {
		loadingRules := clientcmd.NewDefaultClientConfigLoadingRules()
		restCfg, err = clientcmd.NewNonInteractiveDeferredLoadingClientConfig(loadingRules, &clientcmd.ConfigOverrides{}).ClientConfig()
		if err != nil {
			return nil, fmt.Errorf("init kubernetes config: %w", err)
		}
	}
	restCfg.QPS = 50
	restCfg.Burst = 100

	cs, err := kubernetes.NewForConfig(restCfg)
	if err != nil {
		return nil, fmt.Errorf("create kubernetes client: %w", err)
	}
	return &KubernetesCollector{
		cfg:       cfg,
		clientset: cs,
		httpCli:   &http.Client{Timeout: 5 * time.Second},
		prevNet:   make(map[string]netCounters),
	}, nil
}

func (k *KubernetesCollector) Collect(ctx context.Context, windowSec uint32) (*telemetryv1.TelemetryBatch, error) {
	nodesList, err := k.clientset.CoreV1().Nodes().List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, fmt.Errorf("list nodes: %w", err)
	}
	podsList, err := k.clientset.CoreV1().Pods(corev1.NamespaceAll).List(ctx, metav1.ListOptions{
		FieldSelector: "status.phase=Running",
	})
	if err != nil {
		return nil, fmt.Errorf("list pods: %w", err)
	}
	pvcList, _ := k.clientset.CoreV1().PersistentVolumeClaims(corev1.NamespaceAll).List(ctx, metav1.ListOptions{})
	pvcMap := make(map[string]corev1.PersistentVolumeClaim)
	if pvcList != nil {
		for _, pvc := range pvcList.Items {
			pvcMap[pvc.Namespace+"/"+pvc.Name] = pvc
		}
	}

	// Scrape real Kubelet /stats/summary concurrently across all nodes
	nodeStats, containerStats, podNetDeltas, kubeletOK := k.scrapeAllKubeletSummaries(ctx, nodesList.Items)

	// If any nodes couldn't be scraped via Kubelet proxy, fill gaps from metrics-server (metrics.k8s.io/v1beta1)
	if kubeletOK < len(nodesList.Items) {
		k.fillFromMetricsServer(ctx, nodeStats, containerStats)
	}

	// Scrape NVIDIA DCGM Exporter metrics if configured
	dcgm := dcgmSnapshot{
		ByNode:      map[string]*dcgmNodeStats{},
		ByContainer: map[string]*dcgmPodStats{},
	}
	if k.cfg.DCGMURL != "" {
		dcgm = k.scrapeDCGM(ctx)
	}

	k8sVer := "unknown"
	if sv, err := k.clientset.Discovery().ServerVersion(); err == nil {
		k8sVer = sv.GitVersion
	}

	// Auto-detect provider and region from cluster nodes when configured as "auto"
	detectedProvider, detectedRegion := detectClusterProviderAndRegion(nodesList.Items, k.cfg.Provider, k.cfg.Region)

	podCountByNode := make(map[string]uint32)
	for _, p := range podsList.Items {
		if p.Spec.NodeName != "" {
			podCountByNode[p.Spec.NodeName]++
		}
	}

	var totalGPUs uint32
	nodeMetrics := make([]*telemetryv1.NodeMetric, 0, len(nodesList.Items))
	nodeGPUModel := make(map[string]string)

	for _, n := range nodesList.Items {
		labels := n.Labels
		if labels == nil {
			labels = map[string]string{}
		}
		cpuCap := float64(n.Status.Capacity.Cpu().MilliValue()) / 1000.0
		cpuAlloc := float64(n.Status.Allocatable.Cpu().MilliValue()) / 1000.0
		memCap := safeInt64ToUint64(n.Status.Capacity.Memory().Value())
		memAlloc := safeInt64ToUint64(n.Status.Allocatable.Memory().Value())

		var gpuCount uint32
		if q, ok := n.Status.Capacity["nvidia.com/gpu"]; ok && q.Value() > 0 {
			gpuCount = uint32(q.Value())
		}

		instanceType := firstNonEmpty(
			labels["node.kubernetes.io/instance-type"],
			labels["beta.kubernetes.io/instance-type"],
			deriveHardwareInstanceType(detectedProvider, cpuCap, memCap, gpuCount),
		)
		zone := firstNonEmpty(
			labels["topology.kubernetes.io/zone"],
			labels["failure-domain.beta.kubernetes.io/zone"],
			detectedRegion+"a",
		)
		region := firstNonEmpty(
			labels["topology.kubernetes.io/region"],
			labels["failure-domain.beta.kubernetes.io/region"],
			detectedRegion,
		)
		arch := firstNonEmpty(labels["kubernetes.io/arch"], n.Status.NodeInfo.Architecture, "amd64")
		capType := inferCapacityType(labels, n.Name, detectedProvider)

		totalGPUs += gpuCount
		gpuModel := firstNonEmpty(
			labels["nvidia.com/gpu.product"],
			labels["cloud.google.com/gke-accelerator"],
			labels["accelerator"],
			"",
		)
		if gpuCount > 0 && gpuModel == "" {
			gpuModel = "NVIDIA GPU"
		}
		nodeGPUModel[n.Name] = gpuModel

		ready := false
		for _, cond := range n.Status.Conditions {
			if cond.Type == corev1.NodeReady && cond.Status == corev1.ConditionTrue {
				ready = true
			}
		}

		// Real CPU & Memory usage from Kubelet /stats/summary or metrics-server
		var cpuUse float64
		var memUse uint64
		if nu, ok := nodeStats[n.Name]; ok && nu.HasData {
			cpuUse = nu.CPUCores
			memUse = nu.MemBytes
		}

		// Real GPU stats from DCGM Exporter
		var gpuUtil, gpuPower float64
		var gpuMemUsed, gpuMemTotal uint64
		if ds, ok := dcgm.ByNode[n.Name]; ok && ds.Count > 0 {
			gpuUtil = ds.UtilPct / float64(ds.Count)
			gpuMemUsed = uint64(ds.MemUsedMiB * 1024 * 1024)
			if ds.MemUsedMiB+ds.MemFreeMiB > 0 {
				gpuMemTotal = uint64((ds.MemUsedMiB + ds.MemFreeMiB) * 1024 * 1024)
			}
			gpuPower = ds.PowerWatts
		}
		if gpuCount > 0 && gpuMemTotal == 0 {
			gpuMemTotal = uint64(gpuCount) * inferGPUMemoryBytes(gpuModel)
		}

		nodeMetrics = append(nodeMetrics, &telemetryv1.NodeMetric{
			NodeName:            n.Name,
			ProviderId:          n.Spec.ProviderID,
			Region:              region,
			Zone:                zone,
			InstanceType:        instanceType,
			CapacityType:        capType,
			Architecture:        arch,
			OsImage:             n.Status.NodeInfo.OSImage,
			KubeletVersion:      n.Status.NodeInfo.KubeletVersion,
			CpuCapacityCores:    cpuCap,
			CpuAllocatableCores: cpuAlloc,
			CpuUsageCores:       cpuUse,
			MemCapacityBytes:    memCap,
			MemAllocatableBytes: memAlloc,
			MemUsageBytes:       memUse,
			GpuCount:            gpuCount,
			GpuModel:            gpuModel,
			GpuUtilizationPct:   gpuUtil,
			GpuMemUsedBytes:     gpuMemUsed,
			GpuMemTotalBytes:    gpuMemTotal,
			GpuPowerWatts:       gpuPower,
			Ready:               ready,
			PodCount:            podCountByNode[n.Name],
			Labels:              labels,
		})
	}

	containerMetrics := make([]*telemetryv1.ContainerMetric, 0, len(podsList.Items)*2)
	for _, p := range podsList.Items {
		if p.Spec.NodeName == "" {
			continue
		}
		ctrlKind, ctrlName := resolveController(p)

		// Compute PVC bytes attached to this pod
		var pvBytes uint64
		pvClass := ""
		for _, vol := range p.Spec.Volumes {
			if vol.PersistentVolumeClaim != nil {
				if pvc, ok := pvcMap[p.Namespace+"/"+vol.PersistentVolumeClaim.ClaimName]; ok {
					if storage, ok := pvc.Spec.Resources.Requests[corev1.ResourceStorage]; ok {
						pvBytes += safeInt64ToUint64(storage.Value())
					}
					if pvc.Spec.StorageClassName != nil && pvClass == "" {
						pvClass = *pvc.Spec.StorageClassName
					}
				}
			}
		}

		podNet := podNetDeltas[p.Namespace+"/"+p.Name]
		numContainers := len(p.Spec.Containers)
		if numContainers == 0 {
			continue
		}

		for idx, c := range p.Spec.Containers {
			cpuReq := float64(c.Resources.Requests.Cpu().MilliValue()) / 1000.0
			cpuLim := float64(c.Resources.Limits.Cpu().MilliValue()) / 1000.0
			memReq := safeInt64ToUint64(c.Resources.Requests.Memory().Value())
			memLim := safeInt64ToUint64(c.Resources.Limits.Memory().Value())

			var gpuReq float64
			if q, ok := c.Resources.Requests["nvidia.com/gpu"]; ok && q.Value() > 0 {
				gpuReq = float64(q.Value())
			} else if q, ok := c.Resources.Limits["nvidia.com/gpu"]; ok && q.Value() > 0 {
				gpuReq = float64(q.Value())
			}

			// Real container CPU & Memory usage from Kubelet /stats/summary or metrics-server
			cKey := p.Namespace + "/" + p.Name + "/" + c.Name
			var cpuUse float64
			var memUse uint64
			if cu, ok := containerStats[cKey]; ok && cu.HasData {
				cpuUse = cu.CPUCores
				memUse = cu.MemBytes
			}

			// Real per-container GPU stats from DCGM (falling back to node GPU util if pod label absent)
			var gpuUtil float64
			var gpuMemUsed uint64
			if gpuReq > 0 {
				if ps, ok := dcgm.ByContainer[cKey]; ok && ps.Count > 0 {
					gpuUtil = ps.UtilPct / float64(ps.Count)
					gpuMemUsed = uint64(ps.MemUsedMiB * 1024 * 1024)
				} else if ps, ok := dcgm.ByContainer[p.Namespace+"/"+p.Name]; ok && ps.Count > 0 {
					gpuUtil = ps.UtilPct / float64(ps.Count)
					gpuMemUsed = uint64(ps.MemUsedMiB * 1024 * 1024)
				} else if ds, ok := dcgm.ByNode[p.Spec.NodeName]; ok && ds.Count > 0 {
					gpuUtil = ds.UtilPct / float64(ds.Count)
					gpuMemUsed = uint64((ds.MemUsedMiB / float64(ds.Count)) * gpuReq * 1024 * 1024)
				}
			}

			// Attribute PVC and pod network bytes to the primary container (avoiding double counting)
			var cPV, cRx, cTx uint64
			if idx == 0 {
				cPV = pvBytes
				cRx = podNet.RxBytes
				cTx = podNet.TxBytes
			}

			containerMetrics = append(containerMetrics, &telemetryv1.ContainerMetric{
				NodeName:        p.Spec.NodeName,
				Namespace:       p.Namespace,
				ControllerKind:  ctrlKind,
				ControllerName:  ctrlName,
				PodName:         p.Name,
				ContainerName:   c.Name,
				CpuRequestCores: cpuReq,
				CpuLimitCores:   cpuLim,
				CpuUsageCores:   cpuUse,
				MemRequestBytes: memReq,
				MemLimitBytes:   memLim,
				MemUsageBytes:   memUse,
				GpuRequest:      gpuReq,
				GpuUsagePct:     gpuUtil,
				GpuMemUsedBytes: gpuMemUsed,
				GpuModel:        nodeGPUModel[p.Spec.NodeName],
				PvBytes:         cPV,
				PvStorageClass:  pvClass,
				NetRxBytes:      cRx,
				NetTxBytes:      cTx,
				Labels:          p.Labels,
			})
		}
	}

	displayName := firstNonEmpty(k.cfg.DisplayName, k.cfg.ClusterID)
	slog.Info("collected real kubernetes telemetry",
		"cluster", k.cfg.ClusterID,
		"provider", detectedProvider,
		"region", detectedRegion,
		"nodes", len(nodeMetrics),
		"kubelet_summaries_ok", kubeletOK,
		"pods", len(podsList.Items),
		"containers", len(containerMetrics),
		"gpus", totalGPUs,
	)

	clusterLabels := map[string]string{}
	if detectedProvider == "gcp" {
		clusterLabels["gke_mode"] = "standard"
		for _, nm := range nodeMetrics {
			if nm.CapacityType == "autopilot" || nm.CapacityType == "autopilot-spot" {
				clusterLabels["gke_mode"] = "autopilot"
				break
			}
		}
	}

	return &telemetryv1.TelemetryBatch{
		Cluster: &telemetryv1.ClusterInfo{
			ClusterId:    k.cfg.ClusterID,
			DisplayName:  displayName,
			Provider:     detectedProvider,
			Region:       detectedRegion,
			K8SVersion:   k8sVer,
			AgentVersion: AgentVersion,
			DcgmEnabled:  k.cfg.DCGMURL != "",
			EbpfEnabled:  k.cfg.EBPFEnabled,
			NodeCount:    uint32(len(nodeMetrics)),
			PodCount:     uint32(len(podsList.Items)),
			GpuCount:     totalGPUs,
			Labels:       clusterLabels,
		},
		TimestampUnixMs: time.Now().UTC().UnixMilli(),
		WindowSeconds:   windowSec,
		Nodes:           nodeMetrics,
		Containers:      containerMetrics,
	}, nil
}

// scrapeAllKubeletSummaries queries /api/v1/nodes/{name}/proxy/stats/summary concurrently.
func (k *KubernetesCollector) scrapeAllKubeletSummaries(
	ctx context.Context,
	nodes []corev1.Node,
) (map[string]nodeUsage, map[string]containerUsage, map[string]netCounters, int) {
	nodeStats := make(map[string]nodeUsage, len(nodes))
	containerStats := make(map[string]containerUsage)
	rawPodNet := make(map[string]netCounters)
	var mu sync.Mutex
	okCount := 0

	sem := make(chan struct{}, 12)
	var wg sync.WaitGroup

	for _, n := range nodes {
		nodeName := n.Name
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			reqCtx, cancel := context.WithTimeout(ctx, 4*time.Second)
			defer cancel()

			raw, err := k.clientset.CoreV1().RESTClient().Get().
				Resource("nodes").
				Name(nodeName).
				SubResource("proxy").
				Suffix("stats/summary").
				DoRaw(reqCtx)
			if err != nil {
				slog.Debug("kubelet stats/summary unavailable for node, will try metrics-server fallback",
					"node", nodeName, "err", err)
				return
			}

			var summary kubeletSummary
			if err := json.Unmarshal(raw, &summary); err != nil {
				slog.Warn("failed parsing kubelet stats/summary", "node", nodeName, "err", err)
				return
			}

			mu.Lock()
			defer mu.Unlock()
			okCount++
			applyKubeletSummary(nodeName, &summary, nodeStats, containerStats, rawPodNet)
		}()
	}
	wg.Wait()

	// Convert cumulative Kubelet network counters into per-window byte deltas
	podNetDeltas := k.computeNetDeltas(rawPodNet)
	return nodeStats, containerStats, podNetDeltas, okCount
}

func applyKubeletSummary(
	nodeName string,
	summary *kubeletSummary,
	nodeStats map[string]nodeUsage,
	containerStats map[string]containerUsage,
	rawPodNet map[string]netCounters,
) {
	nu := nodeUsage{}
	if summary.Node.CPU != nil && summary.Node.CPU.UsageNanoCores != nil {
		nu.CPUCores = float64(*summary.Node.CPU.UsageNanoCores) / 1e9
		nu.HasData = true
	}
	if summary.Node.Memory != nil {
		if summary.Node.Memory.WorkingSetBytes != nil {
			nu.MemBytes = *summary.Node.Memory.WorkingSetBytes
			nu.HasData = true
		} else if summary.Node.Memory.UsageBytes != nil {
			nu.MemBytes = *summary.Node.Memory.UsageBytes
			nu.HasData = true
		}
	}
	if nu.HasData {
		nodeStats[nodeName] = nu
	}

	for _, pod := range summary.Pods {
		podKey := pod.PodRef.Namespace + "/" + pod.PodRef.Name
		for _, c := range pod.Containers {
			cu := containerUsage{}
			if c.CPU != nil && c.CPU.UsageNanoCores != nil {
				cu.CPUCores = float64(*c.CPU.UsageNanoCores) / 1e9
				cu.HasData = true
			}
			if c.Memory != nil {
				if c.Memory.WorkingSetBytes != nil {
					cu.MemBytes = *c.Memory.WorkingSetBytes
					cu.HasData = true
				} else if c.Memory.UsageBytes != nil {
					cu.MemBytes = *c.Memory.UsageBytes
					cu.HasData = true
				}
			}
			if cu.HasData {
				containerStats[podKey+"/"+c.Name] = cu
			}
		}

		if pod.Network != nil {
			var rx, tx uint64
			if pod.Network.RxBytes != nil {
				rx = *pod.Network.RxBytes
			}
			if pod.Network.TxBytes != nil {
				tx = *pod.Network.TxBytes
			}
			if rx == 0 && tx == 0 {
				for _, iface := range pod.Network.Interfaces {
					if iface.RxBytes != nil {
						rx += *iface.RxBytes
					}
					if iface.TxBytes != nil {
						tx += *iface.TxBytes
					}
				}
			}
			if rx > 0 || tx > 0 {
				rawPodNet[podKey] = netCounters{RxBytes: rx, TxBytes: tx}
			}
		}
	}
}

func (k *KubernetesCollector) computeNetDeltas(current map[string]netCounters) map[string]netCounters {
	k.netMu.Lock()
	defer k.netMu.Unlock()

	deltas := make(map[string]netCounters, len(current))
	for podKey, cur := range current {
		if prev, ok := k.prevNet[podKey]; ok {
			var dRx, dTx uint64
			if cur.RxBytes >= prev.RxBytes {
				dRx = cur.RxBytes - prev.RxBytes
			} else {
				dRx = cur.RxBytes // pod restarted / counter reset
			}
			if cur.TxBytes >= prev.TxBytes {
				dTx = cur.TxBytes - prev.TxBytes
			} else {
				dTx = cur.TxBytes
			}
			deltas[podKey] = netCounters{RxBytes: dRx, TxBytes: dTx}
		}
	}
	// Replace snapshot so deleted pods don't leak memory
	k.prevNet = current
	return deltas
}

// fillFromMetricsServer queries /apis/metrics.k8s.io/v1beta1/{nodes,pods} for any missing nodes/containers.
func (k *KubernetesCollector) fillFromMetricsServer(
	ctx context.Context,
	nodeStats map[string]nodeUsage,
	containerStats map[string]containerUsage,
) {
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()

	if raw, err := k.clientset.Discovery().RESTClient().Get().AbsPath("/apis/metrics.k8s.io/v1beta1/nodes").DoRaw(reqCtx); err == nil {
		var list metricsServerNodeList
		if json.Unmarshal(raw, &list) == nil {
			for _, it := range list.Items {
				if existing, ok := nodeStats[it.Metadata.Name]; ok && existing.HasData {
					continue
				}
				nu := nodeUsage{}
				if q, err := resource.ParseQuantity(it.Usage["cpu"]); err == nil {
					nu.CPUCores = float64(q.MilliValue()) / 1000.0
					nu.HasData = true
				}
				if q, err := resource.ParseQuantity(it.Usage["memory"]); err == nil {
					nu.MemBytes = safeInt64ToUint64(q.Value())
					nu.HasData = true
				}
				if nu.HasData {
					nodeStats[it.Metadata.Name] = nu
				}
			}
		}
	}

	if raw, err := k.clientset.Discovery().RESTClient().Get().AbsPath("/apis/metrics.k8s.io/v1beta1/pods").DoRaw(reqCtx); err == nil {
		var list metricsServerPodList
		if json.Unmarshal(raw, &list) == nil {
			for _, pod := range list.Items {
				for _, c := range pod.Containers {
					key := pod.Metadata.Namespace + "/" + pod.Metadata.Name + "/" + c.Name
					if existing, ok := containerStats[key]; ok && existing.HasData {
						continue
					}
					cu := containerUsage{}
					if q, err := resource.ParseQuantity(c.Usage["cpu"]); err == nil {
						cu.CPUCores = float64(q.MilliValue()) / 1000.0
						cu.HasData = true
					}
					if q, err := resource.ParseQuantity(c.Usage["memory"]); err == nil {
						cu.MemBytes = safeInt64ToUint64(q.Value())
						cu.HasData = true
					}
					if cu.HasData {
						containerStats[key] = cu
					}
				}
			}
		}
	}
}

func (k *KubernetesCollector) scrapeDCGM(ctx context.Context) dcgmSnapshot {
	snap := dcgmSnapshot{
		ByNode:      map[string]*dcgmNodeStats{},
		ByContainer: map[string]*dcgmPodStats{},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, k.cfg.DCGMURL, nil)
	if err != nil {
		return snap
	}
	resp, err := k.httpCli.Do(req)
	if err != nil {
		slog.Warn("dcgm scrape failed", "url", k.cfg.DCGMURL, "err", err)
		return snap
	}
	defer resp.Body.Close()

	return parseDCGMMetrics(resp.Body)
}

func parseDCGMMetrics(r io.Reader) dcgmSnapshot {
	snap := dcgmSnapshot{
		ByNode:      map[string]*dcgmNodeStats{},
		ByContainer: map[string]*dcgmPodStats{},
	}
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || !strings.HasPrefix(line, "DCGM_FI_DEV_") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		val, err := strconv.ParseFloat(fields[len(fields)-1], 64)
		if err != nil {
			continue
		}

		node := firstNonEmpty(extractPromLabel(line, "Hostname"), extractPromLabel(line, "node"))
		ns := firstNonEmpty(extractPromLabel(line, "exported_namespace"), extractPromLabel(line, "namespace"))
		pod := firstNonEmpty(extractPromLabel(line, "exported_pod"), extractPromLabel(line, "pod"))
		cont := firstNonEmpty(extractPromLabel(line, "exported_container"), extractPromLabel(line, "container"))

		if node != "" {
			st, ok := snap.ByNode[node]
			if !ok {
				st = &dcgmNodeStats{}
				snap.ByNode[node] = st
			}
			switch {
			case strings.HasPrefix(line, "DCGM_FI_DEV_GPU_UTIL"):
				st.UtilPct += val
				st.Count++
			case strings.HasPrefix(line, "DCGM_FI_DEV_FB_USED"):
				st.MemUsedMiB += val
			case strings.HasPrefix(line, "DCGM_FI_DEV_FB_FREE"):
				st.MemFreeMiB += val
			case strings.HasPrefix(line, "DCGM_FI_DEV_POWER_USAGE"):
				st.PowerWatts += val
			}
		}

		if ns != "" && pod != "" {
			keys := []string{ns + "/" + pod}
			if cont != "" {
				keys = append(keys, ns+"/"+pod+"/"+cont)
			}
			for _, pk := range keys {
				ps, ok := snap.ByContainer[pk]
				if !ok {
					ps = &dcgmPodStats{}
					snap.ByContainer[pk] = ps
				}
				switch {
				case strings.HasPrefix(line, "DCGM_FI_DEV_GPU_UTIL"):
					ps.UtilPct += val
					ps.Count++
				case strings.HasPrefix(line, "DCGM_FI_DEV_FB_USED"):
					ps.MemUsedMiB += val
				}
			}
		}
	}
	return snap
}

func detectClusterProviderAndRegion(nodes []corev1.Node, cfgProvider, cfgRegion string) (string, string) {
	prov := strings.ToLower(strings.TrimSpace(cfgProvider))
	reg := strings.TrimSpace(cfgRegion)

	if prov == "" || prov == "auto" {
		prov = "onprem"
		for _, n := range nodes {
			pid := strings.ToLower(n.Spec.ProviderID)
			switch {
			case strings.HasPrefix(pid, "aws://"):
				prov = "aws"
			case strings.HasPrefix(pid, "gce://"):
				prov = "gcp"
			case strings.HasPrefix(pid, "azure://"):
				prov = "azure"
			}
			if prov != "onprem" {
				break
			}
			if _, ok := n.Labels["eks.amazonaws.com/nodegroup"]; ok {
				prov = "aws"
				break
			}
			if _, ok := n.Labels["cloud.google.com/gke-nodepool"]; ok {
				prov = "gcp"
				break
			}
			if _, ok := n.Labels["kubernetes.azure.com/agentpool"]; ok {
				prov = "azure"
				break
			}
		}
	}

	if reg == "" || strings.EqualFold(reg, "auto") {
		reg = "default"
		for _, n := range nodes {
			if r := firstNonEmpty(n.Labels["topology.kubernetes.io/region"], n.Labels["failure-domain.beta.kubernetes.io/region"]); r != "" {
				reg = r
				break
			}
		}
	}
	return prov, reg
}

func inferGPUMemoryBytes(model string) uint64 {
	m := strings.ToUpper(model)
	switch {
	case strings.Contains(m, "H100"), strings.Contains(m, "A100-80"), strings.Contains(m, "A100-SXM4-80"):
		return 80 * 1024 * 1024 * 1024
	case strings.Contains(m, "A100"):
		return 40 * 1024 * 1024 * 1024
	case strings.Contains(m, "L4"), strings.Contains(m, "A10"):
		return 24 * 1024 * 1024 * 1024
	case strings.Contains(m, "T4"):
		return 16 * 1024 * 1024 * 1024
	default:
		return 24 * 1024 * 1024 * 1024
	}
}

func extractPromLabel(line, key string) string {
	needle := key + `="`
	idx := strings.Index(line, needle)
	if idx == -1 {
		return ""
	}
	rest := line[idx+len(needle):]
	end := strings.Index(rest, `"`)
	if end == -1 {
		return ""
	}
	return rest[:end]
}

func resolveController(p corev1.Pod) (string, string) {
	for _, ref := range p.OwnerReferences {
		if ref.Controller != nil && *ref.Controller {
			if ref.Kind == "ReplicaSet" {
				parts := strings.Split(ref.Name, "-")
				if len(parts) > 1 {
					return "Deployment", strings.Join(parts[:len(parts)-1], "-")
				}
			}
			return ref.Kind, ref.Name
		}
	}
	return "Pod", p.Name
}

func inferCapacityType(labels map[string]string, nodeName, provider string) string {
	// GKE Autopilot detection (Google labels Autopilot nodes and prefixes them with gk3-)
	isAutopilot := strings.EqualFold(labels["cloud.google.com/gke-autopilot"], "true") ||
		strings.EqualFold(labels["cloud.google.com/gke-provisioning"], "autopilot") ||
		(provider == "gcp" && strings.HasPrefix(nodeName, "gk3-"))
	isGKESpot := labels["cloud.google.com/gke-spot"] == "true" || labels["cloud.google.com/gke-preemptible"] == "true"

	if isAutopilot {
		if isGKESpot {
			return "autopilot-spot"
		}
		return "autopilot"
	}

	if v := strings.ToLower(labels["eks.amazonaws.com/capacityType"]); v != "" {
		if v == "on_demand" {
			return "on-demand"
		}
		return v
	}
	if v := strings.ToLower(labels["karpenter.sh/capacity-type"]); v != "" {
		return v
	}
	if isGKESpot {
		return "spot"
	}
	if strings.EqualFold(labels["kubernetes.azure.com/scalesetpriority"], "spot") {
		return "spot"
	}
	if provider == "onprem" {
		return "owned"
	}
	return "on-demand"
}

func deriveHardwareInstanceType(provider string, cpuCores float64, memBytes uint64, gpuCount uint32) string {
	prefix := strings.ToLower(strings.TrimSpace(provider))
	if prefix == "" {
		prefix = "onprem"
	}
	cores := int(cpuCores + 0.5)
	if cores < 1 {
		cores = 1
	}
	memGiB := int((float64(memBytes)/(1024*1024*1024)) + 0.5)
	if memGiB < 1 {
		memGiB = 1
	}
	if gpuCount > 0 {
		return fmt.Sprintf("%s-%dc-%dg-%dgpu", prefix, cores, memGiB, gpuCount)
	}
	return fmt.Sprintf("%s-%dc-%dg", prefix, cores, memGiB)
}

func safeInt64ToUint64(v int64) uint64 {
	if v <= 0 {
		return 0
	}
	return uint64(v)
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

type ClickHouseStore struct {
	conn driver.Conn
	db   string
}

func NewClickHouseStore(ctx context.Context, addr, db, user, pass, migrationSQL string) (*ClickHouseStore, error) {
	var conn driver.Conn
	var err error

	// Wait for ClickHouse to become ready on startup
	for attempt := 1; attempt <= 30; attempt++ {
		conn, err = clickhouse.Open(&clickhouse.Options{
			Addr: []string{addr},
			Auth: clickhouse.Auth{
				Database: "default",
				Username: user,
				Password: pass,
			},
			DialTimeout:     5 * time.Second,
			MaxOpenConns:    16,
			MaxIdleConns:    8,
			ConnMaxLifetime: 15 * time.Minute,
			Compression: &clickhouse.Compression{
				Method: clickhouse.CompressionLZ4,
			},
		})
		if err == nil {
			if pingErr := conn.Ping(ctx); pingErr == nil {
				break
			} else {
				err = pingErr
			}
		}
		slog.Warn("waiting for clickhouse", "attempt", attempt, "addr", addr, "err", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	if err != nil {
		return nil, fmt.Errorf("connect clickhouse: %w", err)
	}

	s := &ClickHouseStore{conn: conn, db: db}
	if err := s.runMigrations(ctx, migrationSQL); err != nil {
		return nil, fmt.Errorf("run migrations: %w", err)
	}
	return s, nil
}

func (s *ClickHouseStore) Close() error {
	return s.conn.Close()
}

func (s *ClickHouseStore) Ping(ctx context.Context) error {
	return s.conn.Ping(ctx)
}

func (s *ClickHouseStore) runMigrations(ctx context.Context, sqlText string) error {
	stmts := strings.Split(sqlText, ";")
	for _, raw := range stmts {
		stmt := strings.TrimSpace(raw)
		if stmt == "" {
			continue
		}
		if err := s.conn.Exec(ctx, stmt); err != nil {
			return fmt.Errorf("exec migration statement %q: %w", stmt[:minInt(80, len(stmt))], err)
		}
	}
	return nil
}

func (s *ClickHouseStore) UpsertCluster(ctx context.Context, c ClusterRow) error {
	var dcgm, ebpf uint8
	if c.DCGMEnabled {
		dcgm = 1
	}
	if c.EBPFEnabled {
		ebpf = 1
	}
	return s.conn.Exec(ctx, `
		INSERT INTO velocost.cluster_registry (
			cluster_id, display_name, provider, region, k8s_version, agent_version,
			dcgm_enabled, ebpf_enabled, node_count, pod_count, gpu_count, labels, last_seen
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ClusterID, c.DisplayName, c.Provider, c.Region, c.K8sVersion, c.AgentVersion,
		dcgm, ebpf, c.NodeCount, c.PodCount, c.GPUCount, c.Labels, c.LastSeen,
	)
}

func (s *ClickHouseStore) InsertBatch(ctx context.Context, cluster ClusterRow, nodes []NodeSnapshotRow, containers []ContainerAllocationRow) error {
	if err := s.UpsertCluster(ctx, cluster); err != nil {
		return fmt.Errorf("upsert cluster: %w", err)
	}

	if len(nodes) > 0 {
		batch, err := s.conn.PrepareBatch(ctx, `INSERT INTO velocost.node_snapshots`)
		if err != nil {
			return fmt.Errorf("prepare node batch: %w", err)
		}
		for _, n := range nodes {
			if err := batch.Append(
				n.Timestamp, n.ClusterID, n.Provider, n.Region, n.Zone, n.NodeName,
				n.InstanceType, n.CapacityType, n.Architecture, n.OSImage, n.KubeletVersion,
				n.CPUCapacityCores, n.CPUAllocatableCores, n.CPUUsageCores,
				n.MemCapacityBytes, n.MemAllocatableBytes, n.MemUsageBytes,
				n.GPUCount, n.GPUModel, n.GPUUtilizationPct, n.GPUMemUsedBytes, n.GPUMemTotalBytes, n.GPUPowerWatts,
				n.HourlyCostUSD, n.CPUHourlyCostUSD, n.MemHourlyCostUSD, n.GPUHourlyCostUSD,
				n.ConditionsReady, n.PodCount, n.Labels,
			); err != nil {
				return fmt.Errorf("append node: %w", err)
			}
		}
		if err := batch.Send(); err != nil {
			return fmt.Errorf("send node batch: %w", err)
		}
	}

	if len(containers) > 0 {
		batch, err := s.conn.PrepareBatch(ctx, `INSERT INTO velocost.container_allocations`)
		if err != nil {
			return fmt.Errorf("prepare container batch: %w", err)
		}
		for _, ct := range containers {
			if err := batch.Append(
				ct.Timestamp, ct.WindowSeconds, ct.ClusterID, ct.Provider, ct.Region, ct.Zone,
				ct.NodeName, ct.InstanceType, ct.CapacityType, ct.Namespace, ct.ControllerKind,
				ct.ControllerName, ct.PodName, ct.ContainerName, ct.Team, ct.Service, ct.Environment,
				ct.CPURequestCores, ct.CPULimitCores, ct.CPUUsageCores,
				ct.MemRequestBytes, ct.MemLimitBytes, ct.MemUsageBytes,
				ct.GPURequest, ct.GPUUsagePct, ct.GPUMemUsedBytes, ct.GPUModel,
				ct.PVBytes, ct.PVStorageClass,
				ct.NetRxBytes, ct.NetTxBytes, ct.NetCrossAZBytes, ct.NetInternetEgressBytes,
				ct.CPUCostUSD, ct.MemCostUSD, ct.GPUCostUSD, ct.PVCostUSD, ct.NetworkCostUSD,
				ct.SharedCostUSD, ct.IdleCostUSD, ct.TotalCostUSD,
				ct.CPUEfficiency, ct.MemEfficiency, ct.TotalEfficiency, ct.CarbonGrams, ct.Labels,
			); err != nil {
				return fmt.Errorf("append container: %w", err)
			}
		}
		if err := batch.Send(); err != nil {
			return fmt.Errorf("send container batch: %w", err)
		}
	}

	return nil
}

// windowConfig converts user window param (preset, relative duration like 14d/48h/30m,
// or exact custom range "custom:<RFC3339_start>,<RFC3339_end>") to Start/End bounds and bucket function.
type windowConfig struct {
	Label      string
	Start      time.Time
	End        time.Time
	Duration   time.Duration
	BucketExpr string
}

func bucketForSpan(d time.Duration) string {
	switch {
	case d <= 2*time.Hour:
		return "toStartOfFiveMinutes(timestamp)"
	case d <= 12*time.Hour:
		return "toStartOfFifteenMinutes(timestamp)"
	case d <= 72*time.Hour:
		return "toStartOfHour(timestamp)"
	case d <= 14*24*time.Hour:
		return "toStartOfSixHours(timestamp)"
	default:
		return "toStartOfDay(timestamp)"
	}
}

func parseWindow(w string) windowConfig {
	now := time.Now().UTC()
	raw := strings.TrimSpace(w)

	// Custom exact ISO range: custom:<start>,<end>
	if strings.HasPrefix(strings.ToLower(raw), "custom:") {
		parts := strings.SplitN(raw[7:], ",", 2)
		if len(parts) == 2 {
			start, err1 := time.Parse(time.RFC3339, strings.TrimSpace(parts[0]))
			end, err2 := time.Parse(time.RFC3339, strings.TrimSpace(parts[1]))
			if err1 == nil && err2 == nil && end.After(start) {
				dur := end.Sub(start)
				return windowConfig{
					Label:      start.UTC().Format("Jan 02 15:04") + " – " + end.UTC().Format("Jan 02 15:04"),
					Start:      start.UTC(),
					End:        end.UTC(),
					Duration:   dur,
					BucketExpr: bucketForSpan(dur),
				}
			}
		}
	}

	lower := strings.ToLower(raw)
	if len(lower) >= 2 {
		unit := lower[len(lower)-1]
		numStr := lower[:len(lower)-1]
		if n, err := strconv.Atoi(numStr); err == nil && n > 0 {
			var dur time.Duration
			switch unit {
			case 'm':
				dur = time.Duration(n) * time.Minute
			case 'h':
				dur = time.Duration(n) * time.Hour
			case 'd':
				dur = time.Duration(n) * 24 * time.Hour
			}
			if dur > 0 {
				if dur > 365*24*time.Hour {
					dur = 365 * 24 * time.Hour
				}
				return windowConfig{
					Label:      lower,
					Start:      now.Add(-dur),
					End:        now,
					Duration:   dur,
					BucketExpr: bucketForSpan(dur),
				}
			}
		}
	}

	return windowConfig{
		Label:      "24h",
		Start:      now.Add(-24 * time.Hour),
		End:        now,
		Duration:   24 * time.Hour,
		BucketExpr: "toStartOfHour(timestamp)",
	}
}

func clusterWhere(cluster string) (string, []any) {
	if cluster == "" || strings.EqualFold(cluster, "all") {
		return "", nil
	}
	return " AND cluster_id = ? ", []any{cluster}
}

func (s *ClickHouseStore) GetOverview(ctx context.Context, window, cluster string) (*OverviewResponse, error) {
	wc := parseWindow(window)
	cClause, cArgs := clusterWhere(cluster)

	resp := &OverviewResponse{
		Window:             wc.Label,
		ClusterFilter:      firstNonEmptyStr(cluster, "all"),
		TimeSeries:         []TimeSeriesPoint{},
		CostByCluster:      []NamedCost{},
		CostByNamespace:    []NamedCost{},
		CostByProvider:     []NamedCost{},
		CostByCapacityType: []NamedCost{},
	}

	// 1. Aggregate totals
	args := append([]any{wc.Start, wc.End}, cArgs...)
	var spanHours float64
	row := s.conn.QueryRow(ctx, `
		SELECT
			toFloat64(coalesce(sum(total_cost_usd), 0)),
			toFloat64(coalesce(sum(cpu_cost_usd), 0)),
			toFloat64(coalesce(sum(mem_cost_usd), 0)),
			toFloat64(coalesce(sum(gpu_cost_usd), 0)),
			toFloat64(coalesce(sum(pv_cost_usd), 0)),
			toFloat64(coalesce(sum(network_cost_usd), 0)),
			toFloat64(coalesce(sum(idle_cost_usd), 0)),
			toFloat64(coalesce(sum(total_efficiency * total_cost_usd) / nullIf(sum(total_cost_usd), 0), 0)),
			toFloat64(coalesce(sum(carbon_grams) / 1000.0, 0)),
			toFloat64(greatest(dateDiff('second', min(timestamp), max(timestamp)) / 3600.0 + coalesce(avg(window_seconds), 60) / 3600.0, 0.0167))
		FROM velocost.container_allocations
		WHERE timestamp >= ? AND timestamp <= ? `+cClause, args...)

	var effRatio float64
	if err := row.Scan(
		&resp.TotalCostUSD, &resp.CPUCostUSD, &resp.MemCostUSD, &resp.GPUCostUSD,
		&resp.PVCostUSD, &resp.NetworkCostUSD, &resp.IdleCostUSD, &effRatio,
		&resp.CarbonKg, &spanHours,
	); err != nil {
		return nil, fmt.Errorf("overview totals: %w", err)
	}

	resp.TotalCostUSD = safeFloat(resp.TotalCostUSD)
	resp.CPUCostUSD = safeFloat(resp.CPUCostUSD)
	resp.MemCostUSD = safeFloat(resp.MemCostUSD)
	resp.GPUCostUSD = safeFloat(resp.GPUCostUSD)
	resp.PVCostUSD = safeFloat(resp.PVCostUSD)
	resp.NetworkCostUSD = safeFloat(resp.NetworkCostUSD)
	resp.IdleCostUSD = safeFloat(resp.IdleCostUSD)
	resp.CarbonKg = safeFloat(resp.CarbonKg)
	resp.EfficiencyPct = round2(safeFloat(effRatio) * 100.0)
	if resp.TotalCostUSD > 0 {
		resp.IdlePct = round2((resp.IdleCostUSD / resp.TotalCostUSD) * 100.0)
		resp.ProjectedMonthlyUSD = round2((resp.TotalCostUSD / safePos(spanHours, 1.0)) * 730.0)
	}

	// 2. Fleet counts from latest node snapshots
	nodeArgs := append([]any{time.Now().UTC().Add(-20 * time.Minute)}, cArgs...)
	var activeClusters, activeNodes, activePods, activeGPUs uint64
	var avgGPUUtil, spotRatio float64
	nodeRow := s.conn.QueryRow(ctx, `
		SELECT
			toUInt64(uniqExact(cluster_id)),
			toUInt64(count()),
			toUInt64(coalesce(sum(pod_count), 0)),
			toUInt64(coalesce(sum(gpu_count), 0)),
			toFloat64(coalesce(avgIf(gpu_utilization_pct, gpu_count > 0), 0)),
			toFloat64(coalesce(countIf(capacity_type IN ('spot', 'preemptible')) / nullIf(count(), 0), 0))
		FROM (
			SELECT
				cluster_id,
				node_name,
				argMax(pod_count, timestamp) AS pod_count,
				argMax(gpu_count, timestamp) AS gpu_count,
				argMax(gpu_utilization_pct, timestamp) AS gpu_utilization_pct,
				argMax(capacity_type, timestamp) AS capacity_type
			FROM velocost.node_snapshots
			WHERE timestamp >= ? `+cClause+`
			GROUP BY cluster_id, node_name
		)`, nodeArgs...)
	if err := nodeRow.Scan(&activeClusters, &activeNodes, &activePods, &activeGPUs, &avgGPUUtil, &spotRatio); err == nil {
		resp.ActiveClusters = int(activeClusters)
		resp.ActiveNodes = int(activeNodes)
		resp.ActivePods = int(activePods)
		resp.ActiveGPUs = int(activeGPUs)
		resp.AvgGPUUtilPct = round2(safeFloat(avgGPUUtil))
		resp.SpotCoveragePct = round2(safeFloat(spotRatio) * 100.0)
	}

	// 3. Time series
	ts, err := s.queryTimeSeries(ctx, wc, cClause, cArgs)
	if err == nil {
		resp.TimeSeries = ts
	}

	// 4. Breakdowns
	resp.CostByCluster = s.queryNamedBreakdown(ctx, "cluster_id", "any(provider)", wc, cClause, cArgs, resp.TotalCostUSD, 10)
	resp.CostByNamespace = s.queryNamedBreakdown(ctx, "namespace", "''", wc, cClause, cArgs, resp.TotalCostUSD, 12)
	resp.CostByProvider = s.queryNamedBreakdown(ctx, "provider", "provider", wc, cClause, cArgs, resp.TotalCostUSD, 8)
	resp.CostByCapacityType = s.queryNamedBreakdown(ctx, "capacity_type", "''", wc, cClause, cArgs, resp.TotalCostUSD, 8)

	// 5. Open anomalies count
	var openAnom uint64
	anomRow := s.conn.QueryRow(ctx, `
		SELECT toUInt64(count())
		FROM (SELECT id, argMax(status, detected_at) AS st FROM velocost.cost_anomalies GROUP BY id)
		WHERE st = 'open'`)
	if err := anomRow.Scan(&openAnom); err == nil {
		resp.OpenAnomalies = int(openAnom)
	}

	// 6. Potential monthly savings from rightsizing
	if rs, err := s.GetRightsizing(ctx, window, cluster, "balanced"); err == nil {
		resp.PotentialMonthlySave = rs.TotalMonthlySavingsUSD
	}

	return resp, nil
}

func (s *ClickHouseStore) queryTimeSeries(ctx context.Context, wc windowConfig, cClause string, cArgs []any) ([]TimeSeriesPoint, error) {
	args := append([]any{wc.Start, wc.End}, cArgs...)
	rows, err := s.conn.Query(ctx, `
		SELECT
			`+wc.BucketExpr+` AS bucket,
			toFloat64(sum(cpu_cost_usd)),
			toFloat64(sum(mem_cost_usd)),
			toFloat64(sum(gpu_cost_usd)),
			toFloat64(sum(pv_cost_usd)),
			toFloat64(sum(network_cost_usd)),
			toFloat64(sum(idle_cost_usd)),
			toFloat64(sum(total_cost_usd)),
			toFloat64(coalesce(sum(total_efficiency * total_cost_usd) / nullIf(sum(total_cost_usd), 0), 0))
		FROM velocost.container_allocations
		WHERE timestamp >= ? AND timestamp <= ? `+cClause+`
		GROUP BY bucket
		ORDER BY bucket ASC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []TimeSeriesPoint
	for rows.Next() {
		var ts time.Time
		var p TimeSeriesPoint
		var eff float64
		if err := rows.Scan(&ts, &p.CPUCost, &p.MemCost, &p.GPUCost, &p.PVCost, &p.NetworkCost, &p.IdleCost, &p.TotalCost, &eff); err != nil {
			continue
		}
		p.Timestamp = ts.UTC().Format(time.RFC3339)
		p.CPUCost = round4(safeFloat(p.CPUCost))
		p.MemCost = round4(safeFloat(p.MemCost))
		p.GPUCost = round4(safeFloat(p.GPUCost))
		p.PVCost = round4(safeFloat(p.PVCost))
		p.NetworkCost = round4(safeFloat(p.NetworkCost))
		p.IdleCost = round4(safeFloat(p.IdleCost))
		p.TotalCost = round4(safeFloat(p.TotalCost))
		p.Efficiency = round2(safeFloat(eff) * 100.0)
		out = append(out, p)
	}
	return out, nil
}

func (s *ClickHouseStore) queryNamedBreakdown(ctx context.Context, groupCol, providerExpr string, wc windowConfig, cClause string, cArgs []any, grandTotal float64, limit int) []NamedCost {
	args := append([]any{wc.Start, wc.End}, cArgs...)
	rows, err := s.conn.Query(ctx, fmt.Sprintf(`
		SELECT
			toString(%s) AS grp,
			toString(%s) AS prov,
			toFloat64(sum(total_cost_usd)) AS tot,
			toFloat64(sum(idle_cost_usd)) AS idl,
			toFloat64(sum(gpu_cost_usd)) AS gpu,
			toFloat64(coalesce(sum(total_efficiency * total_cost_usd) / nullIf(sum(total_cost_usd), 0), 0)) AS eff
		FROM velocost.container_allocations
		WHERE timestamp >= ? AND timestamp <= ? %s
		GROUP BY grp
		ORDER BY tot DESC
		LIMIT %d`, groupCol, providerExpr, cClause, limit), args...)
	if err != nil {
		return []NamedCost{}
	}
	defer rows.Close()

	out := []NamedCost{}
	for rows.Next() {
		var item NamedCost
		var eff float64
		if err := rows.Scan(&item.Name, &item.Provider, &item.TotalCost, &item.IdleCost, &item.GPUCost, &eff); err != nil {
			continue
		}
		item.TotalCost = round2(safeFloat(item.TotalCost))
		item.IdleCost = round2(safeFloat(item.IdleCost))
		item.GPUCost = round2(safeFloat(item.GPUCost))
		item.Efficiency = round2(safeFloat(eff) * 100.0)
		if grandTotal > 0 {
			item.SharePct = round2((item.TotalCost / grandTotal) * 100.0)
		}
		out = append(out, item)
	}
	return out
}

func (s *ClickHouseStore) GetClusters(ctx context.Context, window string) ([]ClusterSummary, error) {
	wc := parseWindow(window)

	rows, err := s.conn.Query(ctx, `
		SELECT
			cluster_id,
			argMax(display_name, last_seen),
			argMax(provider, last_seen),
			argMax(region, last_seen),
			argMax(k8s_version, last_seen),
			argMax(agent_version, last_seen),
			argMax(dcgm_enabled, last_seen),
			argMax(ebpf_enabled, last_seen),
			argMax(node_count, last_seen),
			argMax(pod_count, last_seen),
			argMax(gpu_count, last_seen),
			argMax(labels, last_seen),
			max(last_seen)
		FROM velocost.cluster_registry
		GROUP BY cluster_id
		ORDER BY cluster_id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	clusterMap := make(map[string]*ClusterSummary)
	order := []string{}
	now := time.Now().UTC()

	for rows.Next() {
		var cs ClusterSummary
		var dcgm, ebpf uint8
		if err := rows.Scan(
			&cs.ClusterID, &cs.DisplayName, &cs.Provider, &cs.Region, &cs.K8sVersion, &cs.AgentVersion,
			&dcgm, &ebpf, &cs.NodeCount, &cs.PodCount, &cs.GPUCount, &cs.Labels, &cs.LastSeen,
		); err != nil {
			continue
		}
		cs.DCGMEnabled = dcgm == 1
		cs.EBPFEnabled = ebpf == 1
		if now.Sub(cs.LastSeen) < 3*time.Minute {
			cs.Status = "healthy"
		} else if now.Sub(cs.LastSeen) < 15*time.Minute {
			cs.Status = "degraded"
		} else {
			cs.Status = "offline"
		}
		clusterMap[cs.ClusterID] = &cs
		order = append(order, cs.ClusterID)
	}

	// Enrich with cost & efficiency metrics
	costRows, err := s.conn.Query(ctx, `
		SELECT
			cluster_id,
			toFloat64(sum(total_cost_usd)),
			toFloat64(sum(idle_cost_usd)),
			toFloat64(coalesce(sum(total_efficiency * total_cost_usd) / nullIf(sum(total_cost_usd), 0), 0)),
			toFloat64(sum(carbon_grams) / 1000.0),
			toFloat64(greatest(dateDiff('second', min(timestamp), max(timestamp)) / 3600.0 + coalesce(avg(window_seconds), 60) / 3600.0, 0.0167))
		FROM velocost.container_allocations
		WHERE timestamp >= ? AND timestamp <= ?
		GROUP BY cluster_id`, wc.Start, wc.End)
	if err == nil {
		defer costRows.Close()
		for costRows.Next() {
			var cid string
			var tot, idl, eff, carb, spanH float64
			if err := costRows.Scan(&cid, &tot, &idl, &eff, &carb, &spanH); err != nil {
				continue
			}
			if cs, ok := clusterMap[cid]; ok {
				cs.WindowCostUSD = round2(safeFloat(tot))
				cs.IdleCostUSD = round2(safeFloat(idl))
				cs.HourlyBurnUSD = round2(safeFloat(tot) / safePos(spanH, 1.0))
				cs.ProjectedMonthlyUSD = round2(cs.HourlyBurnUSD * 730.0)
				if tot > 0 {
					cs.IdlePct = round2((idl / tot) * 100.0)
				}
				cs.EfficiencyPct = round2(safeFloat(eff) * 100.0)
				cs.CarbonKg = round2(safeFloat(carb))
			}
		}
	}

	// Enrich with latest node utilization & spot ratio
	nodeRows, err := s.conn.Query(ctx, `
		SELECT
			cluster_id,
			toFloat64(coalesce(sum(cpu_usage_cores) / nullIf(sum(cpu_capacity_cores), 0), 0)),
			toFloat64(coalesce(sum(mem_usage_bytes) / nullIf(sum(mem_capacity_bytes), 0), 0)),
			toFloat64(coalesce(avgIf(gpu_utilization_pct, gpu_count > 0), 0)),
			toFloat64(coalesce(countIf(capacity_type IN ('spot', 'preemptible')) / nullIf(count(), 0), 0))
		FROM (
			SELECT
				cluster_id,
				node_name,
				argMax(cpu_usage_cores, timestamp) AS cpu_usage_cores,
				argMax(cpu_capacity_cores, timestamp) AS cpu_capacity_cores,
				argMax(mem_usage_bytes, timestamp) AS mem_usage_bytes,
				argMax(mem_capacity_bytes, timestamp) AS mem_capacity_bytes,
				argMax(gpu_count, timestamp) AS gpu_count,
				argMax(gpu_utilization_pct, timestamp) AS gpu_utilization_pct,
				argMax(capacity_type, timestamp) AS capacity_type
			FROM velocost.node_snapshots
			WHERE timestamp >= ?
			GROUP BY cluster_id, node_name
		)
		GROUP BY cluster_id`, time.Now().UTC().Add(-20*time.Minute))
	if err == nil {
		defer nodeRows.Close()
		for nodeRows.Next() {
			var cid string
			var cpuR, memR, gpuPct, spotR float64
			if err := nodeRows.Scan(&cid, &cpuR, &memR, &gpuPct, &spotR); err != nil {
				continue
			}
			if cs, ok := clusterMap[cid]; ok {
				cs.CPUUtilPct = round2(safeFloat(cpuR) * 100.0)
				cs.MemUtilPct = round2(safeFloat(memR) * 100.0)
				cs.GPUUtilPct = round2(safeFloat(gpuPct))
				cs.SpotNodePct = round2(safeFloat(spotR) * 100.0)
			}
		}
	}

	result := make([]ClusterSummary, 0, len(order))
	for _, cid := range order {
		result = append(result, *clusterMap[cid])
	}
	return result, nil
}

func (s *ClickHouseStore) GetNodes(ctx context.Context, window, cluster string) ([]NodeDetail, error) {
	cClause, cArgs := clusterWhere(cluster)
	args := append([]any{time.Now().UTC().Add(-30 * time.Minute)}, cArgs...)

	rows, err := s.conn.Query(ctx, `
		SELECT
			cluster_id,
			argMax(provider, timestamp),
			argMax(region, timestamp),
			argMax(zone, timestamp),
			node_name,
			argMax(instance_type, timestamp),
			argMax(capacity_type, timestamp),
			argMax(architecture, timestamp),
			argMax(os_image, timestamp),
			argMax(kubelet_version, timestamp),
			toFloat64(argMax(cpu_capacity_cores, timestamp)),
			toFloat64(argMax(cpu_usage_cores, timestamp)),
			toUInt64(argMax(mem_capacity_bytes, timestamp)),
			toUInt64(argMax(mem_usage_bytes, timestamp)),
			toUInt16(argMax(gpu_count, timestamp)),
			argMax(gpu_model, timestamp),
			toFloat64(argMax(gpu_utilization_pct, timestamp)),
			toUInt64(argMax(gpu_mem_used_bytes, timestamp)),
			toUInt64(argMax(gpu_mem_total_bytes, timestamp)),
			toFloat64(argMax(gpu_power_watts, timestamp)),
			toFloat64(argMax(hourly_cost_usd, timestamp)),
			toUInt32(argMax(pod_count, timestamp)),
			toUInt8(argMax(conditions_ready, timestamp)),
			argMax(labels, timestamp)
		FROM velocost.node_snapshots
		WHERE timestamp >= ? `+cClause+`
		GROUP BY cluster_id, node_name
		ORDER BY argMax(hourly_cost_usd, timestamp) DESC`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	const gib = 1024.0 * 1024.0 * 1024.0
	out := []NodeDetail{}
	for rows.Next() {
		var nd NodeDetail
		var memCap, memUse, gpuMemUsed, gpuMemTot uint64
		var ready uint8
		if err := rows.Scan(
			&nd.ClusterID, &nd.Provider, &nd.Region, &nd.Zone, &nd.NodeName,
			&nd.InstanceType, &nd.CapacityType, &nd.Architecture, &nd.OSImage, &nd.KubeletVersion,
			&nd.CPUCapacityCores, &nd.CPUUsageCores, &memCap, &memUse,
			&nd.GPUCount, &nd.GPUModel, &nd.GPUUtilizationPct, &gpuMemUsed, &gpuMemTot, &nd.GPUPowerWatts,
			&nd.HourlyCostUSD, &nd.PodCount, &ready, &nd.Labels,
		); err != nil {
			continue
		}
		nd.Ready = ready == 1
		nd.MemCapacityGiB = round2(float64(memCap) / gib)
		nd.MemUsageGiB = round2(float64(memUse) / gib)
		nd.GPUMemUsedGiB = round2(float64(gpuMemUsed) / gib)
		nd.GPUMemTotalGiB = round2(float64(gpuMemTot) / gib)
		if nd.CPUCapacityCores > 0 {
			nd.CPUUtilPct = round2((nd.CPUUsageCores / nd.CPUCapacityCores) * 100.0)
		}
		if memCap > 0 {
			nd.MemUtilPct = round2((float64(memUse) / float64(memCap)) * 100.0)
		}
		nd.CPUUsageCores = round2(nd.CPUUsageCores)
		nd.GPUUtilizationPct = round2(nd.GPUUtilizationPct)
		nd.GPUPowerWatts = round1(nd.GPUPowerWatts)
		nd.HourlyCostUSD = round4(nd.HourlyCostUSD)
		nd.MonthlyCostUSD = round2(nd.HourlyCostUSD * 730.0)
		out = append(out, nd)
	}
	return out, nil
}

func (s *ClickHouseStore) GetClusterDetails(ctx context.Context, clusterID, window string) (*ClusterDetailResponse, error) {
	clusters, err := s.GetClusters(ctx, window)
	if err != nil {
		return nil, err
	}
	var target *ClusterSummary
	for i := range clusters {
		if clusters[i].ClusterID == clusterID {
			target = &clusters[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("cluster %q not found", clusterID)
	}

	nodes, err := s.GetNodes(ctx, window, clusterID)
	if err != nil {
		return nil, err
	}

	allocs, err := s.GetAllocations(ctx, window, "namespace", clusterID, "", "")
	if err != nil {
		return nil, err
	}

	return &ClusterDetailResponse{
		Cluster:    *target,
		Nodes:      nodes,
		Namespaces: allocs.Items,
		TimeSeries: allocs.TimeSeries,
	}, nil
}

func (s *ClickHouseStore) GetAllocations(ctx context.Context, window, aggregate, cluster, namespace, search string) (*AllocationsResponse, error) {
	wc := parseWindow(window)

	aggExpr := "toString(namespace)"
	switch strings.ToLower(aggregate) {
	case "namespace":
		aggExpr = "toString(namespace)"
		aggregate = "namespace"
	case "controller", "workload":
		aggExpr = "toString(controller_name)"
		aggregate = "controller"
	case "controller_kind", "kind":
		aggExpr = "toString(controller_kind)"
		aggregate = "controller_kind"
	case "service":
		aggExpr = "toString(service)"
		aggregate = "service"
	case "pod":
		aggExpr = "toString(pod_name)"
		aggregate = "pod"
	case "container":
		aggExpr = "toString(container_name)"
		aggregate = "container"
	case "node":
		aggExpr = "toString(node_name)"
		aggregate = "node"
	case "instance_type":
		aggExpr = "toString(instance_type)"
		aggregate = "instance_type"
	case "zone":
		aggExpr = "if(zone = '', 'default', toString(zone))"
		aggregate = "zone"
	case "storage_class":
		aggExpr = "if(pv_storage_class = '', 'ephemeral / none', toString(pv_storage_class))"
		aggregate = "storage_class"
	case "capacity_type":
		aggExpr = "toString(capacity_type)"
		aggregate = "capacity_type"
	case "cluster":
		aggExpr = "toString(cluster_id)"
		aggregate = "cluster"
	default:
		aggregate = "namespace"
	}

	where := "WHERE timestamp >= ? AND timestamp <= ?"
	args := []any{wc.Start, wc.End}
	if cluster != "" && !strings.EqualFold(cluster, "all") {
		where += " AND cluster_id = ?"
		args = append(args, cluster)
	}
	if namespace != "" && !strings.EqualFold(namespace, "all") {
		where += " AND namespace = ?"
		args = append(args, namespace)
	}
	if search != "" {
		where += " AND (positionCaseInsensitive(namespace, ?) > 0 OR positionCaseInsensitive(controller_name, ?) > 0 OR positionCaseInsensitive(controller_kind, ?) > 0 OR positionCaseInsensitive(service, ?) > 0 OR positionCaseInsensitive(pod_name, ?) > 0 OR positionCaseInsensitive(container_name, ?) > 0 OR positionCaseInsensitive(node_name, ?) > 0 OR positionCaseInsensitive(instance_type, ?) > 0 OR positionCaseInsensitive(pv_storage_class, ?) > 0 OR positionCaseInsensitive(zone, ?) > 0 OR positionCaseInsensitive(cluster_id, ?) > 0)"
		args = append(args, search, search, search, search, search, search, search, search, search, search, search)
	}

	const gib = 1024.0 * 1024.0 * 1024.0
	query := fmt.Sprintf(`
		SELECT
			%s AS grp,
			any(cluster_id),
			any(namespace),
			any(controller_kind),
			any(instance_type),
			any(zone),
			any(capacity_type),
			toUInt64(uniqExact(pod_name)),
			toFloat64(avg(cpu_request_cores) * uniqExact(pod_name)),
			toFloat64(avg(cpu_usage_cores) * uniqExact(pod_name)),
			toFloat64((avg(mem_request_bytes) * uniqExact(pod_name)) / %.1f),
			toFloat64((avg(mem_usage_bytes) * uniqExact(pod_name)) / %.1f),
			toFloat64(avg(gpu_request) * uniqExact(pod_name)),
			toFloat64(coalesce(avgIf(gpu_usage_pct, gpu_request > 0), 0)),
			toFloat64(max(pv_bytes) / %.1f),
			toFloat64(sum(net_cross_az_bytes) / %.1f),
			toFloat64(sum(net_internet_egress_bytes) / %.1f),
			toFloat64(sum(cpu_cost_usd)),
			toFloat64(sum(mem_cost_usd)),
			toFloat64(sum(gpu_cost_usd)),
			toFloat64(sum(pv_cost_usd)),
			toFloat64(sum(network_cost_usd)),
			toFloat64(sum(idle_cost_usd)),
			toFloat64(sum(total_cost_usd)),
			toFloat64(coalesce(avg(cpu_efficiency), 0)),
			toFloat64(coalesce(avg(mem_efficiency), 0)),
			toFloat64(coalesce(sum(total_efficiency * total_cost_usd) / nullIf(sum(total_cost_usd), 0), 0)),
			toFloat64(sum(carbon_grams) / 1000.0),
			toFloat64(greatest(dateDiff('second', min(timestamp), max(timestamp)) / 3600.0 + coalesce(avg(window_seconds), 60) / 3600.0, 0.0167))
		FROM velocost.container_allocations
		%s
		GROUP BY grp
		ORDER BY sum(total_cost_usd) DESC
		LIMIT 100`, aggExpr, gib, gib, gib, gib, gib, where)

	rows, err := s.conn.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("allocations query: %w", err)
	}
	defer rows.Close()

	resp := &AllocationsResponse{
		Window:      wc.Label,
		AggregateBy: aggregate,
		Items:       []AllocationItem{},
		TimeSeries:  []TimeSeriesPoint{},
	}

	var effWeightSum float64
	for rows.Next() {
		var it AllocationItem
		var cpuEff, memEff, totEff, spanH float64
		if err := rows.Scan(
			&it.Name, &it.ClusterID, &it.Namespace, &it.ControllerKind, &it.InstanceType, &it.Zone, &it.CapacityType,
			&it.PodCount, &it.CPURequestCores, &it.CPUUsageCores, &it.MemRequestGiB, &it.MemUsageGiB,
			&it.GPURequest, &it.GPUUtilPct, &it.PVGiB, &it.NetCrossAZGiB, &it.NetEgressGiB,
			&it.CPUCostUSD, &it.MemCostUSD, &it.GPUCostUSD, &it.PVCostUSD, &it.NetworkCostUSD,
			&it.IdleCostUSD, &it.TotalCostUSD, &cpuEff, &memEff, &totEff, &it.CarbonKg, &spanH,
		); err != nil {
			continue
		}
		it.CPURequestCores = round2(safeFloat(it.CPURequestCores))
		it.CPUUsageCores = round2(safeFloat(it.CPUUsageCores))
		it.MemRequestGiB = round2(safeFloat(it.MemRequestGiB))
		it.MemUsageGiB = round2(safeFloat(it.MemUsageGiB))
		it.GPURequest = round2(safeFloat(it.GPURequest))
		it.GPUUtilPct = round1(safeFloat(it.GPUUtilPct))
		it.PVGiB = round1(safeFloat(it.PVGiB))
		it.NetCrossAZGiB = round2(safeFloat(it.NetCrossAZGiB))
		it.NetEgressGiB = round2(safeFloat(it.NetEgressGiB))
		it.CPUCostUSD = round2(safeFloat(it.CPUCostUSD))
		it.MemCostUSD = round2(safeFloat(it.MemCostUSD))
		it.GPUCostUSD = round2(safeFloat(it.GPUCostUSD))
		it.PVCostUSD = round2(safeFloat(it.PVCostUSD))
		it.NetworkCostUSD = round2(safeFloat(it.NetworkCostUSD))
		it.IdleCostUSD = round2(safeFloat(it.IdleCostUSD))
		it.TotalCostUSD = round2(safeFloat(it.TotalCostUSD))
		it.ProjectedMonthUSD = round2((it.TotalCostUSD / safePos(spanH, 1.0)) * 730.0)
		it.CPUEfficiencyPct = round1(safeFloat(cpuEff) * 100.0)
		it.MemEfficiencyPct = round1(safeFloat(memEff) * 100.0)
		it.TotalEfficiency = round1(safeFloat(totEff) * 100.0)
		it.CarbonKg = round2(safeFloat(it.CarbonKg))

		resp.TotalCostUSD += it.TotalCostUSD
		resp.TotalIdleUSD += it.IdleCostUSD
		effWeightSum += it.TotalCostUSD * it.TotalEfficiency
		resp.Items = append(resp.Items, it)
	}

	resp.TotalCostUSD = round2(resp.TotalCostUSD)
	resp.TotalIdleUSD = round2(resp.TotalIdleUSD)
	if resp.TotalCostUSD > 0 {
		resp.AvgEffPct = round1(effWeightSum / resp.TotalCostUSD)
	}

	cClause, cArgs := clusterWhere(cluster)
	if ts, err := s.queryTimeSeries(ctx, wc, cClause, cArgs); err == nil {
		resp.TimeSeries = ts
	}

	return resp, nil
}

func (s *ClickHouseStore) GetGPUAnalytics(ctx context.Context, window, cluster string) (*GPUAnalyticsResponse, error) {
	wc := parseWindow(window)

	nodes, err := s.GetNodes(ctx, window, cluster)
	if err != nil {
		return nil, err
	}

	resp := &GPUAnalyticsResponse{
		Window:    wc.Label,
		Nodes:     []NodeDetail{},
		Workloads: []GPUWorkload{},
	}

	var utilSum, vramUsedSum, vramTotSum, powerSum float64
	for _, n := range nodes {
		if n.GPUCount > 0 {
			resp.Nodes = append(resp.Nodes, n)
			resp.TotalGPUs += int(n.GPUCount)
			utilSum += n.GPUUtilizationPct * float64(n.GPUCount)
			vramUsedSum += n.GPUMemUsedGiB
			vramTotSum += n.GPUMemTotalGiB
			powerSum += n.GPUPowerWatts
		}
	}
	if resp.TotalGPUs > 0 {
		resp.AvgUtilizationPct = round1(utilSum / float64(resp.TotalGPUs))
	}
	if vramTotSum > 0 {
		resp.AvgVRAMUtilPct = round1((vramUsedSum / vramTotSum) * 100.0)
	}
	resp.TotalPowerKW = round2(powerSum / 1000.0)

	cClause, cArgs := clusterWhere(cluster)
	args := append([]any{wc.Start, wc.End}, cArgs...)
	const gib = 1024.0 * 1024.0 * 1024.0

	rows, err := s.conn.Query(ctx, fmt.Sprintf(`
		SELECT
			cluster_id,
			namespace,
			controller_name,
			any(gpu_model),
			toFloat64(max(gpu_request) * uniqExact(pod_name)),
			toFloat64(avg(gpu_usage_pct)),
			toFloat64(quantileExact(0.95)(gpu_usage_pct)),
			toFloat64(avg(gpu_mem_used_bytes) / %.1f),
			toFloat64(sum(gpu_cost_usd)),
			toFloat64(greatest(dateDiff('second', min(timestamp), max(timestamp)) / 3600.0 + coalesce(avg(window_seconds), 60) / 3600.0, 0.0167))
		FROM velocost.container_allocations
		WHERE timestamp >= ? AND timestamp <= ? AND gpu_request > 0 %s
		GROUP BY cluster_id, namespace, controller_name
		ORDER BY sum(gpu_cost_usd) DESC`, gib, cClause), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var w GPUWorkload
		var spanH float64
		if err := rows.Scan(
			&w.ClusterID, &w.Namespace, &w.ControllerName, &w.GPUModel,
			&w.GPURequested, &w.AvgGPUUtilPct, &w.PeakGPUUtilPct, &w.AvgVRAMUsedGiB,
			&w.GPUCostUSD, &spanH,
		); err != nil {
			continue
		}
		w.AvgGPUUtilPct = round1(safeFloat(w.AvgGPUUtilPct))
		w.PeakGPUUtilPct = round1(safeFloat(w.PeakGPUUtilPct))
		w.AvgVRAMUsedGiB = round1(safeFloat(w.AvgVRAMUsedGiB))
		w.GPUCostUSD = round2(safeFloat(w.GPUCostUSD))
		w.MonthlyCostUSD = round2((w.GPUCostUSD / safePos(spanH, 1.0)) * 730.0)
		idleFrac := math.Max(0, 1.0-w.AvgGPUUtilPct/100.0)
		w.IdleWasteUSD = round2(w.MonthlyCostUSD * idleFrac)

		switch {
		case w.AvgGPUUtilPct < 25:
			w.EfficiencyStatus = "critical-idle"
		case w.AvgGPUUtilPct < 55:
			w.EfficiencyStatus = "underutilized"
		default:
			w.EfficiencyStatus = "optimal"
		}

		resp.TotalGPUCostUSD += w.GPUCostUSD
		resp.ProjectedMonthlyUSD += w.MonthlyCostUSD
		if w.AvgGPUUtilPct < 45 {
			resp.EstimatedIdleSaveMo += w.IdleWasteUSD * 0.65
		}
		resp.Workloads = append(resp.Workloads, w)
	}

	resp.TotalGPUCostUSD = round2(resp.TotalGPUCostUSD)
	resp.ProjectedMonthlyUSD = round2(resp.ProjectedMonthlyUSD)
	resp.EstimatedIdleSaveMo = round2(resp.EstimatedIdleSaveMo)
	return resp, nil
}

func (s *ClickHouseStore) GetRightsizing(ctx context.Context, window, cluster, profile string) (*RightsizingResponse, error) {
	wc := parseWindow(window)
	cClause, cArgs := clusterWhere(cluster)
	args := append([]any{wc.Start, wc.End}, cArgs...)

	// Headroom multipliers by risk profile
	cpuHeadroom := 1.25
	memHeadroom := 1.25
	switch strings.ToLower(profile) {
	case "aggressive":
		cpuHeadroom = 1.12
		memHeadroom = 1.15
		profile = "aggressive"
	case "conservative":
		cpuHeadroom = 1.45
		memHeadroom = 1.40
		profile = "conservative"
	default:
		profile = "balanced"
	}

	const gib = 1024.0 * 1024.0 * 1024.0
	rows, err := s.conn.Query(ctx, fmt.Sprintf(`
		SELECT
			cluster_id,
			namespace,
			any(controller_kind),
			controller_name,
			container_name,
			toUInt64(uniqExact(pod_name)),
			toUInt64(count()),
			toFloat64(avg(cpu_request_cores)),
			toFloat64(quantileExact(0.50)(cpu_usage_cores)),
			toFloat64(quantileExact(0.95)(cpu_usage_cores)),
			toFloat64(quantileExact(0.99)(cpu_usage_cores)),
			toFloat64(avg(mem_request_bytes) / %.1f),
			toFloat64(quantileExact(0.50)(mem_usage_bytes) / %.1f),
			toFloat64(quantileExact(0.95)(mem_usage_bytes) / %.1f),
			toFloat64(quantileExact(0.99)(mem_usage_bytes) / %.1f),
			toFloat64(avg(gpu_request)),
			toFloat64(avg(gpu_usage_pct)),
			toFloat64(sum(cpu_cost_usd + mem_cost_usd + gpu_cost_usd)),
			toFloat64(sum(cpu_cost_usd)),
			toFloat64(sum(mem_cost_usd)),
			toFloat64(sum(gpu_cost_usd)),
			toFloat64(greatest(dateDiff('second', min(timestamp), max(timestamp)) / 3600.0 + coalesce(avg(window_seconds), 60) / 3600.0, 0.0167))
		FROM velocost.container_allocations
		WHERE timestamp >= ? AND timestamp <= ? %s
		GROUP BY cluster_id, namespace, controller_name, container_name
		ORDER BY sum(total_cost_usd) DESC
		LIMIT 60`, gib, gib, gib, gib, cClause), args...)
	if err != nil {
		return nil, fmt.Errorf("rightsizing query: %w", err)
	}
	defer rows.Close()

	resp := &RightsizingResponse{
		Window:          wc.Label,
		Profile:         profile,
		Recommendations: []RightsizingRecommendation{},
	}

	for rows.Next() {
		var (
			cid, ns, kind, ctrl, cont                                            string
			podCount, samples                                                    uint64
			reqCPU, p50CPU, p95CPU, p99CPU                                       float64
			reqMem, p50Mem, p95Mem, p99Mem                                       float64
			gpuReq, gpuUtil, computeCost, cpuCost, memCost, gpuCost, spanH       float64
		)
		if err := rows.Scan(
			&cid, &ns, &kind, &ctrl, &cont, &podCount, &samples,
			&reqCPU, &p50CPU, &p95CPU, &p99CPU,
			&reqMem, &p50Mem, &p95Mem, &p99Mem,
			&gpuReq, &gpuUtil, &computeCost, &cpuCost, &memCost, &gpuCost, &spanH,
		); err != nil {
			continue
		}

		recCPU := math.Max(0.05, math.Ceil(p95CPU*cpuHeadroom*20)/20) // round to 50m
		recMem := math.Max(0.125, math.Ceil(p95Mem*memHeadroom*8)/8)  // round to 128Mi

		monthlyTotal := (computeCost / safePos(spanH, 1.0)) * 730.0
		monthlyCPU := (cpuCost / safePos(spanH, 1.0)) * 730.0
		monthlyMem := (memCost / safePos(spanH, 1.0)) * 730.0
		monthlyGPU := (gpuCost / safePos(spanH, 1.0)) * 730.0

		var category, severity, reason string
		var savings float64

		if gpuReq > 0 && gpuUtil < 22.0 {
			category = "idle-gpu"
			severity = "high"
			savings = monthlyGPU * 0.60
			reason = fmt.Sprintf("Holding %.0f GPU(s) at %.1f%% average utilization — migrate to time-sliced MIG or scale to zero between jobs.", gpuReq*float64(podCount), gpuUtil)
			resp.IdleGPUCount++
		} else if (reqCPU > 0 && p99CPU > reqCPU*0.92) || (reqMem > 0 && p99Mem > reqMem*0.90) {
			category = "under-provisioned"
			severity = "high"
			recCPU = math.Max(reqCPU, math.Ceil(p99CPU*1.20*20)/20)
			recMem = math.Max(reqMem, math.Ceil(p99Mem*1.25*8)/8)
			savings = 0
			reason = fmt.Sprintf("P99 usage (%.2f cores / %.2f GiB) approaches or exceeds requests (%.2f cores / %.2f GiB) — OOMKill or CPU throttling risk.", p99CPU, p99Mem, reqCPU, reqMem)
			resp.UnderProvisionedCount++
		} else {
			cpuDeltaFrac := 0.0
			if reqCPU > 0 && recCPU < reqCPU*0.82 {
				cpuDeltaFrac = (reqCPU - recCPU) / reqCPU
			}
			memDeltaFrac := 0.0
			if reqMem > 0 && recMem < reqMem*0.82 {
				memDeltaFrac = (reqMem - recMem) / reqMem
			}
			savings = monthlyCPU*cpuDeltaFrac + monthlyMem*memDeltaFrac
			if savings < 12.0 {
				continue
			}
			category = "over-provisioned"
			if savings >= 250 {
				severity = "high"
			} else if savings >= 75 {
				severity = "medium"
			} else {
				severity = "low"
			}
			reason = fmt.Sprintf("P95 utilization is %.0f%% of requested CPU and %.0f%% of requested Memory across %d pod(s).",
				safePct(p95CPU, reqCPU), safePct(p95Mem, reqMem), podCount)
			resp.OverProvisionedCount++
		}

		conf := math.Min(98.5, 72.0+math.Log10(float64(samples+1))*12.0)
		recCPUm := int(math.Round(recCPU * 1000))
		recMemMi := int(math.Round(recMem * 1024))
		curCPUm := int(math.Round(reqCPU * 1000))
		curMemMi := int(math.Round(reqMem * 1024))

		kindLower := strings.ToLower(firstNonEmptyStr(kind, "deployment"))
		patch := fmt.Sprintf(
			`kubectl -n %s patch %s %s --type='strategic' -p '{"spec":{"template":{"spec":{"containers":[{"name":"%s","resources":{"requests":{"cpu":"%dm","memory":"%dMi"}}}]}}}}'`,
			ns, kindLower, ctrl, cont, recCPUm, recMemMi,
		)
		yamlDiff := fmt.Sprintf(`# %s/%s (%s) — container: %s
resources:
  requests:
-   cpu: "%dm"
-   memory: "%dMi"
+   cpu: "%dm"
+   memory: "%dMi"`, ns, ctrl, kind, cont, curCPUm, curMemMi, recCPUm, recMemMi)

		idHash := sha256.Sum256([]byte(cid + "|" + ns + "|" + ctrl + "|" + cont))
		rec := RightsizingRecommendation{
			ID:                     hex.EncodeToString(idHash[:6]),
			ClusterID:              cid,
			Namespace:              ns,
			ControllerKind:         kind,
			ControllerName:         ctrl,
			ContainerName:          cont,
			PodCount:               podCount,
			Category:               category,
			Severity:               severity,
			ConfidencePct:          round1(conf),
			CurrentCPUReqCores:     round2(reqCPU),
			P50CPUUsageCores:       round2(p50CPU),
			P95CPUUsageCores:       round2(p95CPU),
			P99CPUUsageCores:       round2(p99CPU),
			RecommendedCPUReqCores: round2(recCPU),
			CurrentMemReqGiB:       round2(reqMem),
			P50MemUsageGiB:         round2(p50Mem),
			P95MemUsageGiB:         round2(p95Mem),
			P99MemUsageGiB:         round2(p99Mem),
			RecommendedMemReqGiB:   round2(recMem),
			CurrentMonthlyCostUSD:  round2(monthlyTotal),
			MonthlySavingsUSD:      round2(savings),
			AnnualSavingsUSD:       round2(savings * 12.0),
			KubectlPatch:           patch,
			YAMLManifestDiff:       yamlDiff,
			Reason:                 reason,
		}
		resp.TotalMonthlySavingsUSD += rec.MonthlySavingsUSD
		resp.Recommendations = append(resp.Recommendations, rec)
	}

	resp.TotalMonthlySavingsUSD = round2(resp.TotalMonthlySavingsUSD)
	resp.TotalAnnualSavingsUSD = round2(resp.TotalMonthlySavingsUSD * 12.0)
	return resp, nil
}

// DetectAnomalies compares the recent 1h burn rate against the preceding 24h baseline per workload.
func (s *ClickHouseStore) DetectAnomalies(ctx context.Context) error {
	now := time.Now().UTC()
	recentStart := now.Add(-2 * time.Hour)
	baselineStart := now.Add(-26 * time.Hour)

	rows, err := s.conn.Query(ctx, `
		WITH recent AS (
			SELECT
				cluster_id,
				namespace,
				controller_name,
				toFloat64(sum(total_cost_usd) / greatest(dateDiff('second', min(timestamp), max(timestamp))/3600.0 + avg(window_seconds)/3600.0, 0.05)) AS cur_hr,
				toFloat64(sum(network_cost_usd) / greatest(dateDiff('second', min(timestamp), max(timestamp))/3600.0 + avg(window_seconds)/3600.0, 0.05)) AS cur_net_hr
			FROM velocost.container_allocations
			WHERE timestamp >= ?
			GROUP BY cluster_id, namespace, controller_name
		),
		base AS (
			SELECT
				cluster_id,
				namespace,
				controller_name,
				toFloat64(sum(total_cost_usd) / greatest(dateDiff('second', min(timestamp), max(timestamp))/3600.0 + avg(window_seconds)/3600.0, 0.25)) AS base_hr,
				toFloat64(sum(network_cost_usd) / greatest(dateDiff('second', min(timestamp), max(timestamp))/3600.0 + avg(window_seconds)/3600.0, 0.25)) AS base_net_hr
			FROM velocost.container_allocations
			WHERE timestamp >= ? AND timestamp < ?
			GROUP BY cluster_id, namespace, controller_name
		)
		SELECT
			r.cluster_id,
			r.namespace,
			r.controller_name,
			b.base_hr,
			r.cur_hr,
			b.base_net_hr,
			r.cur_net_hr
		FROM recent r
		INNER JOIN base b ON r.cluster_id = b.cluster_id AND r.namespace = b.namespace AND r.controller_name = b.controller_name
		WHERE b.base_hr > 0.05 AND (r.cur_hr > b.base_hr * 1.32 OR r.cur_net_hr > greatest(b.base_net_hr * 1.8, 0.08))
		ORDER BY (r.cur_hr - b.base_hr) DESC
		LIMIT 20`, recentStart, baselineStart, recentStart)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var cid, ns, wl string
		var baseHr, curHr, baseNet, curNet float64
		if err := rows.Scan(&cid, &ns, &wl, &baseHr, &curHr, &baseNet, &curNet); err != nil {
			continue
		}
		metric := "total_cost"
		baseVal, curVal := baseHr, curHr
		desc := fmt.Sprintf("Workload %s/%s hourly spend jumped from $%.2f/hr to $%.2f/hr", ns, wl, baseHr, curHr)
		if curNet > baseNet*1.8 && curNet > 0.08 && (curNet-baseNet) > (curHr-baseHr)*0.35 {
			metric = "network_egress"
			baseVal, curVal = baseNet, curNet
			desc = fmt.Sprintf("Cross-AZ / Internet egress surge on %s/%s ($%.2f/hr vs $%.2f/hr baseline)", ns, wl, curNet, baseNet)
		}
		deltaPct := ((curVal - baseVal) / safePos(baseVal, 0.01)) * 100.0
		sev := "medium"
		if deltaPct >= 75 || (curVal-baseVal) >= 2.0 {
			sev = "critical"
		} else if deltaPct >= 45 {
			sev = "high"
		}

		h := sha256.Sum256([]byte(cid + "|" + ns + "|" + wl + "|" + metric + "|" + now.Format("2006-01-02")))
		id := hex.EncodeToString(h[:8])

		// Preserve acknowledged status if already acknowledged today
		var existingStatus string
		_ = s.conn.QueryRow(ctx, `SELECT argMax(status, detected_at) FROM velocost.cost_anomalies WHERE id = ?`, id).Scan(&existingStatus)
		status := "open"
		if existingStatus == "acknowledged" || existingStatus == "resolved" {
			status = existingStatus
		}

		_ = s.conn.Exec(ctx, `
			INSERT INTO velocost.cost_anomalies (
				id, detected_at, cluster_id, namespace, workload, severity, metric,
				baseline_hourly_usd, current_hourly_usd, delta_pct, description, status
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, now, cid, ns, wl, sev, metric, round4(baseVal), round4(curVal), round1(deltaPct), desc, status,
		)
	}
	return nil
}

func (s *ClickHouseStore) GetAnomalies(ctx context.Context, window string) ([]AnomalyRecord, error) {
	wc := parseWindow(window)

	rows, err := s.conn.Query(ctx, `
		SELECT
			id,
			max(detected_at) AS det,
			argMax(cluster_id, detected_at),
			argMax(namespace, detected_at),
			argMax(workload, detected_at),
			argMax(severity, detected_at),
			argMax(metric, detected_at),
			toFloat64(argMax(baseline_hourly_usd, detected_at)),
			toFloat64(argMax(current_hourly_usd, detected_at)),
			toFloat64(argMax(delta_pct, detected_at)),
			argMax(description, detected_at),
			argMax(status, detected_at)
		FROM velocost.cost_anomalies
		WHERE detected_at >= ? AND detected_at <= ?
		GROUP BY id
		ORDER BY det DESC
		LIMIT 100`, wc.Start, wc.End)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []AnomalyRecord{}
	for rows.Next() {
		var a AnomalyRecord
		if err := rows.Scan(
			&a.ID, &a.DetectedAt, &a.ClusterID, &a.Namespace, &a.Workload,
			&a.Severity, &a.Metric, &a.BaselineHourlyUSD, &a.CurrentHourlyUSD,
			&a.DeltaPct, &a.Description, &a.Status,
		); err != nil {
			continue
		}
		out = append(out, a)
	}
	return out, nil
}

func (s *ClickHouseStore) AckAnomaly(ctx context.Context, id string) error {
	var a AnomalyRecord
	row := s.conn.QueryRow(ctx, `
		SELECT
			id,
			max(detected_at),
			argMax(cluster_id, detected_at),
			argMax(namespace, detected_at),
			argMax(workload, detected_at),
			argMax(severity, detected_at),
			argMax(metric, detected_at),
			toFloat64(argMax(baseline_hourly_usd, detected_at)),
			toFloat64(argMax(current_hourly_usd, detected_at)),
			toFloat64(argMax(delta_pct, detected_at)),
			argMax(description, detected_at)
		FROM velocost.cost_anomalies
		WHERE id = ?
		GROUP BY id`, id)
	if err := row.Scan(
		&a.ID, &a.DetectedAt, &a.ClusterID, &a.Namespace, &a.Workload,
		&a.Severity, &a.Metric, &a.BaselineHourlyUSD, &a.CurrentHourlyUSD,
		&a.DeltaPct, &a.Description,
	); err != nil {
		return fmt.Errorf("anomaly %q not found: %w", id, err)
	}
	return s.conn.Exec(ctx, `
		INSERT INTO velocost.cost_anomalies (
			id, detected_at, cluster_id, namespace, workload, severity, metric,
			baseline_hourly_usd, current_hourly_usd, delta_pct, description, status
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.ID, time.Now().UTC(), a.ClusterID, a.Namespace, a.Workload,
		a.Severity, a.Metric, a.BaselineHourlyUSD, a.CurrentHourlyUSD,
		a.DeltaPct, a.Description, "acknowledged",
	)
}

// FOCUSRow represents a FinOps Open Cost & Usage Specification (FOCUS 1.0) billing row.
type FOCUSRow struct {
	ChargePeriodStart string
	ChargePeriodEnd   string
	ProviderName      string
	RegionId          string
	ServiceCategory   string
	ServiceName       string
	ResourceId        string
	ResourceName      string
	SubAccountName    string
	EffectiveCost     float64
	ListCost          float64
	PricingCategory   string
	ConsumedUnit      string
	ConsumedQuantity  float64
	TagsJSON          string
}

func (s *ClickHouseStore) ExportFOCUS(ctx context.Context, window string) ([]FOCUSRow, error) {
	wc := parseWindow(window)

	rows, err := s.conn.Query(ctx, `
		SELECT
			provider,
			region,
			cluster_id,
			namespace,
			controller_name,
			any(capacity_type),
			any(team),
			toFloat64(sum(total_cost_usd)),
			toFloat64(sum(cpu_usage_cores * window_seconds / 3600.0))
		FROM velocost.container_allocations
		WHERE timestamp >= ? AND timestamp <= ?
		GROUP BY provider, region, cluster_id, namespace, controller_name
		ORDER BY sum(total_cost_usd) DESC
		LIMIT 500`, wc.Start, wc.End)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := []FOCUSRow{}
	for rows.Next() {
		var prov, reg, cid, ns, ctrl, capType, team string
		var cost, coreHours float64
		if err := rows.Scan(&prov, &reg, &cid, &ns, &ctrl, &capType, &team, &cost, &coreHours); err != nil {
			continue
		}
		listCost := cost
		if capType == "spot" || capType == "preemptible" {
			listCost = cost / 0.34
		} else if capType == "reserved" {
			listCost = cost / 0.62
		}
		out = append(out, FOCUSRow{
			ChargePeriodStart: wc.Start.Format(time.RFC3339),
			ChargePeriodEnd:   wc.End.Format(time.RFC3339),
			ProviderName:      strings.ToUpper(prov),
			RegionId:          reg,
			ServiceCategory:   "Compute",
			ServiceName:       "Kubernetes Workload",
			ResourceId:        fmt.Sprintf("%s/%s/%s", cid, ns, ctrl),
			ResourceName:      ctrl,
			SubAccountName:    cid,
			EffectiveCost:     round4(cost),
			ListCost:          round4(listCost),
			PricingCategory:   capType,
			ConsumedUnit:      "vCPU-Hours",
			ConsumedQuantity:  round4(coreHours),
			TagsJSON:          fmt.Sprintf(`{"namespace":"%s","team":"%s","cluster":"%s"}`, ns, team, cid),
		})
	}
	return out, nil
}

func safeFloat(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func safePos(v, fallback float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v <= 0 {
		return fallback
	}
	return v
}

func safePct(num, den float64) float64 {
	if den <= 0 {
		return 0
	}
	return math.Min(999, (num/den)*100.0)
}

func round1(v float64) float64 { return math.Round(v*10) / 10 }
func round2(v float64) float64 { return math.Round(v*100) / 100 }
func round4(v float64) float64 { return math.Round(v*10000) / 10000 }

func firstNonEmptyStr(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// PersistedPricingRate mirrors velocost.cloud_pricing_rates for durable storage across pod restarts.
type PersistedPricingRate struct {
	Provider       string
	Region         string
	InstanceType   string
	CapacityType   string
	VCPU           uint16
	MemoryGiB      float64
	GPUCount       uint16
	GPUModel       string
	HourlyPriceUSD float64
	CPUWeight      float64
	MemWeight      float64
	GPUWeight      float64
	CarbonGPerKWh  float64
	Source         string
	UpdatedAt      time.Time
}

type ProviderRegion struct {
	Provider string
	Region   string
}

func (s *ClickHouseStore) SavePricingRates(ctx context.Context, rates []PersistedPricingRate) error {
	if len(rates) == 0 {
		return nil
	}
	batch, err := s.conn.PrepareBatch(ctx, `
		INSERT INTO velocost.cloud_pricing_rates (
			provider, region, instance_type, capacity_type, vcpu, memory_gib,
			gpu_count, gpu_model, hourly_price_usd, cpu_weight, mem_weight, gpu_weight,
			carbon_g_per_kwh, source, updated_at
		)`)
	if err != nil {
		return fmt.Errorf("prepare pricing batch: %w", err)
	}
	now := time.Now().UTC()
	for _, r := range rates {
		ts := r.UpdatedAt
		if ts.IsZero() {
			ts = now
		}
		if r.Source == "" {
			r.Source = "live-api"
		}
		if r.CapacityType == "" {
			r.CapacityType = "on-demand"
		}
		if err := batch.Append(
			r.Provider, r.Region, r.InstanceType, r.CapacityType, r.VCPU, r.MemoryGiB,
			r.GPUCount, r.GPUModel, r.HourlyPriceUSD, r.CPUWeight, r.MemWeight, r.GPUWeight,
			r.CarbonGPerKWh, r.Source, ts,
		); err != nil {
			return fmt.Errorf("append pricing rate: %w", err)
		}
	}
	return batch.Send()
}

func (s *ClickHouseStore) LoadPricingRates(ctx context.Context) ([]PersistedPricingRate, error) {
	rows, err := s.conn.Query(ctx, `
		SELECT
			provider,
			region,
			instance_type,
			capacity_type,
			toUInt16(argMax(vcpu, updated_at)),
			toFloat64(argMax(memory_gib, updated_at)),
			toUInt16(argMax(gpu_count, updated_at)),
			argMax(gpu_model, updated_at),
			toFloat64(argMax(hourly_price_usd, updated_at)),
			toFloat64(argMax(cpu_weight, updated_at)),
			toFloat64(argMax(mem_weight, updated_at)),
			toFloat64(argMax(gpu_weight, updated_at)),
			toFloat64(argMax(carbon_g_per_kwh, updated_at)),
			argMax(source, updated_at),
			max(updated_at)
		FROM velocost.cloud_pricing_rates
		GROUP BY provider, region, instance_type, capacity_type`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []PersistedPricingRate
	for rows.Next() {
		var r PersistedPricingRate
		if err := rows.Scan(
			&r.Provider, &r.Region, &r.InstanceType, &r.CapacityType,
			&r.VCPU, &r.MemoryGiB, &r.GPUCount, &r.GPUModel,
			&r.HourlyPriceUSD, &r.CPUWeight, &r.MemWeight, &r.GPUWeight,
			&r.CarbonGPerKWh, &r.Source, &r.UpdatedAt,
		); err != nil {
			continue
		}
		out = append(out, r)
	}
	return out, nil
}

func (s *ClickHouseStore) ListClusterRegions(ctx context.Context) ([]ProviderRegion, error) {
	rows, err := s.conn.Query(ctx, `
		SELECT DISTINCT provider, region
		FROM velocost.cluster_registry
		WHERE provider IN ('aws', 'gcp', 'azure') AND region != '' AND region != 'default'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var out []ProviderRegion
	for rows.Next() {
		var pr ProviderRegion
		if err := rows.Scan(&pr.Provider, &pr.Region); err != nil {
			continue
		}
		out = append(out, pr)
	}
	return out, nil
}

'use client';

import React, { useEffect, useMemo, useState } from 'react';
import Link from 'next/link';
import type { EChartsOption } from 'echarts';
import {
  AlertTriangle,
  ArrowRight,
  Cpu,
  DollarSign,
  Flame,
  Gauge,
  Leaf,
  Server,
  Sparkles,
  TrendingDown,
} from 'lucide-react';
import { api } from '@/lib/api';
import type { OverviewResponse } from '@/lib/types';
import { useFilters } from '@/components/FilterContext';
import { EChart } from '@/components/EChart';
import { efficiencyColor, fmtPct, fmtTimeLabel, fmtUSD, fmtWindowBadge, providerBadgeStyle } from '@/lib/format';

type BreakdownTab = 'resource' | 'cluster' | 'provider' | 'capacity';

export default function OverviewPage() {
  const { window: win, cluster, refreshTick } = useFilters();
  const [data, setData] = useState<OverviewResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [breakdownTab, setBreakdownTab] = useState<BreakdownTab>('resource');

  useEffect(() => {
    let active = true;
    setError(null);
    api
      .overview(win, cluster)
      .then((res) => {
        if (active) {
          setData(res);
          setLoading(false);
        }
      })
      .catch((err) => {
        if (active) {
          setError(err instanceof Error ? err.message : 'Failed to load overview');
          setLoading(false);
        }
      });
    return () => {
      active = false;
    };
  }, [win, cluster, refreshTick]);

  const timeSeriesOption = useMemo<EChartsOption>(() => {
    const pts = data?.time_series || [];
    const labels = pts.map((p) => fmtTimeLabel(p.timestamp, win));
    return {
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        backgroundColor: '#0b111e',
        borderColor: '#1e293b',
        textStyle: { color: '#e2e8f0', fontSize: 12 },
        axisPointer: { type: 'cross', label: { backgroundColor: '#1e293b' } },
      },
      legend: {
        top: 0,
        textStyle: { color: '#94a3b8', fontSize: 11 },
        itemWidth: 10,
        itemHeight: 10,
      },
      grid: { left: 54, right: 54, top: 38, bottom: 28 },
      xAxis: {
        type: 'category',
        data: labels,
        boundaryGap: false,
        axisLine: { lineStyle: { color: '#1e293b' } },
        axisLabel: { color: '#64748b', fontSize: 11 },
      },
      yAxis: [
        {
          type: 'value',
          name: 'USD ($)',
          nameTextStyle: { color: '#64748b', fontSize: 11 },
          splitLine: { lineStyle: { color: 'rgba(30,41,59,0.55)', type: 'dashed' } },
          axisLabel: { color: '#64748b', fontSize: 11, formatter: (v: number) => `$${v}` },
        },
        {
          type: 'value',
          name: 'Eff %',
          min: 0,
          max: 100,
          nameTextStyle: { color: '#10b981', fontSize: 11 },
          splitLine: { show: false },
          axisLabel: { color: '#10b981', fontSize: 11, formatter: '{value}%' },
        },
      ],
      series: [
        {
          name: 'GPU',
          type: 'line',
          stack: 'cost',
          smooth: true,
          showSymbol: false,
          areaStyle: { opacity: 0.45 },
          itemStyle: { color: '#a78bfa' },
          data: pts.map((p) => Number(p.gpu_cost.toFixed(2))),
        },
        {
          name: 'CPU',
          type: 'line',
          stack: 'cost',
          smooth: true,
          showSymbol: false,
          areaStyle: { opacity: 0.42 },
          itemStyle: { color: '#22d3ee' },
          data: pts.map((p) => Number(p.cpu_cost.toFixed(2))),
        },
        {
          name: 'Memory',
          type: 'line',
          stack: 'cost',
          smooth: true,
          showSymbol: false,
          areaStyle: { opacity: 0.4 },
          itemStyle: { color: '#38bdf8' },
          data: pts.map((p) => Number(p.mem_cost.toFixed(2))),
        },
        {
          name: 'Storage',
          type: 'line',
          stack: 'cost',
          smooth: true,
          showSymbol: false,
          areaStyle: { opacity: 0.35 },
          itemStyle: { color: '#f59e0b' },
          data: pts.map((p) => Number(p.pv_cost.toFixed(2))),
        },
        {
          name: 'Network',
          type: 'line',
          stack: 'cost',
          smooth: true,
          showSymbol: false,
          areaStyle: { opacity: 0.35 },
          itemStyle: { color: '#fb7185' },
          data: pts.map((p) => Number(p.network_cost.toFixed(2))),
        },
        {
          name: 'Idle Slack',
          type: 'line',
          stack: 'cost',
          smooth: true,
          showSymbol: false,
          areaStyle: { opacity: 0.25 },
          itemStyle: { color: '#475569' },
          data: pts.map((p) => Number(p.idle_cost.toFixed(2))),
        },
        {
          name: 'Efficiency %',
          type: 'line',
          yAxisIndex: 1,
          smooth: true,
          showSymbol: false,
          lineStyle: { width: 2, type: 'dashed', color: '#10b981' },
          itemStyle: { color: '#10b981' },
          data: pts.map((p) => Number(p.efficiency.toFixed(1))),
        },
      ],
    };
  }, [data, win]);

  const donutOption = useMemo<EChartsOption>(() => {
    if (!data) return {};
    let seriesData: Array<{ name: string; value: number }> = [];
    if (breakdownTab === 'resource') {
      seriesData = [
        { name: 'GPU', value: Number(data.gpu_cost_usd.toFixed(2)) },
        { name: 'CPU', value: Number(data.cpu_cost_usd.toFixed(2)) },
        { name: 'Memory', value: Number(data.mem_cost_usd.toFixed(2)) },
        { name: 'Idle Slack', value: Number(data.idle_cost_usd.toFixed(2)) },
        { name: 'Storage (PV)', value: Number(data.pv_cost_usd.toFixed(2)) },
        { name: 'Network', value: Number(data.network_cost_usd.toFixed(2)) },
      ].filter((x) => x.value > 0);
    } else if (breakdownTab === 'cluster') {
      seriesData = data.cost_by_cluster.map((c) => ({ name: c.name, value: c.total_cost }));
    } else if (breakdownTab === 'provider') {
      seriesData = data.cost_by_provider.map((c) => ({ name: c.name.toUpperCase(), value: c.total_cost }));
    } else {
      seriesData = data.cost_by_capacity_type.map((c) => ({ name: c.name, value: c.total_cost }));
    }

    return {
      backgroundColor: 'transparent',
      color: ['#a78bfa', '#22d3ee', '#38bdf8', '#475569', '#f59e0b', '#fb7185', '#10b981'],
      tooltip: {
        trigger: 'item',
        backgroundColor: '#0b111e',
        borderColor: '#1e293b',
        textStyle: { color: '#e2e8f0', fontSize: 12 },
        formatter: '{b}: <b>${c}</b> ({d}%)',
      },
      legend: {
        bottom: 0,
        textStyle: { color: '#94a3b8', fontSize: 11 },
        itemWidth: 10,
        itemHeight: 10,
      },
      series: [
        {
          type: 'pie',
          radius: ['52%', '75%'],
          center: ['50%', '43%'],
          itemStyle: { borderRadius: 6, borderColor: '#0b111e', borderWidth: 2 },
          label: { show: false },
          data: seriesData,
        },
      ],
    };
  }, [data, breakdownTab]);

  const topNsOption = useMemo<EChartsOption>(() => {
    const rows = [...(data?.cost_by_namespace || [])].slice(0, 8).reverse();
    return {
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
        backgroundColor: '#0b111e',
        borderColor: '#1e293b',
        textStyle: { color: '#e2e8f0', fontSize: 12 },
      },
      grid: { left: 112, right: 24, top: 10, bottom: 26 },
      xAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: 'rgba(30,41,59,0.5)', type: 'dashed' } },
        axisLabel: { color: '#64748b', fontSize: 11, formatter: (v: number) => `$${v}` },
      },
      yAxis: {
        type: 'category',
        data: rows.map((r) => r.name),
        axisLine: { lineStyle: { color: '#1e293b' } },
        axisLabel: { color: '#cbd5e1', fontSize: 11 },
      },
      series: [
        {
          name: 'Active Spend',
          type: 'bar',
          stack: 'ns',
          barWidth: 14,
          itemStyle: { color: '#22d3ee', borderRadius: [0, 0, 0, 0] },
          data: rows.map((r) => Number(Math.max(0, r.total_cost - r.idle_cost).toFixed(2))),
        },
        {
          name: 'Idle Slack',
          type: 'bar',
          stack: 'ns',
          barWidth: 14,
          itemStyle: { color: '#475569', borderRadius: [0, 4, 4, 0] },
          data: rows.map((r) => Number(r.idle_cost.toFixed(2))),
        },
      ],
    };
  }, [data]);

  if (loading && !data) {
    return (
      <div className="space-y-6 animate-pulse">
        <div className="grid grid-cols-1 md:grid-cols-3 xl:grid-cols-6 gap-4">
          {Array.from({ length: 6 }).map((_, i) => (
            <div key={i} className="vc-card h-28" />
          ))}
        </div>
        <div className="vc-card h-96" />
      </div>
    );
  }

  return (
    <div className="space-y-6">
      {/* Page Title */}
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-white">FinOps Command Center</h1>
          <p className="text-sm text-slate-400 mt-0.5">
            Real-time multi-cloud Kubernetes cost allocation, GPU telemetry, and efficiency intelligence
          </p>
        </div>
        {data && data.open_anomalies > 0 && (
          <Link
            href="/anomalies"
            className="inline-flex items-center gap-2 px-3.5 py-2 rounded-lg bg-rose-500/15 border border-rose-500/35 text-rose-300 text-xs font-medium hover:bg-rose-500/20 transition-colors"
          >
            <AlertTriangle className="h-4 w-4 text-rose-400" />
            <span>{data.open_anomalies} active cost anomalies detected</span>
            <ArrowRight className="h-3.5 w-3.5" />
          </Link>
        )}
      </div>

      {error && (
        <div className="rounded-xl border border-rose-500/40 bg-rose-950/30 p-4 text-sm text-rose-200">{error}</div>
      )}

      {/* KPI Strip */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6 gap-4">
        <KpiCard
          title={`Window Spend (${fmtWindowBadge(win)})`}
          value={fmtUSD(data?.total_cost_usd)}
          sub={`Projected ${fmtUSD(data?.projected_monthly_usd, 0)}/mo`}
          icon={DollarSign}
          accent="cyan"
        />
        <KpiCard
          title="Cluster Efficiency"
          value={fmtPct(data?.efficiency_pct)}
          sub="Weighted CPU, RAM & GPU"
          icon={Gauge}
          accent={data && data.efficiency_pct >= 65 ? 'emerald' : 'amber'}
        />
        <KpiCard
          title="Idle Slack Waste"
          value={fmtUSD(data?.idle_cost_usd)}
          sub={`${fmtPct(data?.idle_pct)} unallocated node pool`}
          icon={Flame}
          accent="rose"
        />
        <KpiCard
          title="Reclaimable Savings"
          value={`${fmtUSD(data?.potential_monthly_savings_usd, 0)}/mo`}
          sub="P95 rightsizing & idle GPUs"
          icon={TrendingDown}
          accent="emerald"
          href="/rightsizing"
        />
        <KpiCard
          title="GPU Fleet Util"
          value={fmtPct(data?.avg_gpu_util_pct)}
          sub={`${data?.active_gpus ?? 0} GPUs · ${fmtUSD(data?.gpu_cost_usd)} spend`}
          icon={Cpu}
          accent="violet"
          href="/gpu"
        />
        <KpiCard
          title="Carbon Footprint"
          value={`${(data?.carbon_kg ?? 0).toFixed(1)} kg`}
          sub={`${data?.active_nodes ?? 0} nodes · ${fmtPct(data?.spot_coverage_pct, 0)} Spot`}
          icon={Leaf}
          accent="sky"
        />
      </div>

      {/* Primary Time-Series Chart */}
      <div className="vc-card p-5">
        <div className="flex flex-wrap items-center justify-between gap-3 mb-4">
          <div>
            <h2 className="text-sm font-semibold text-white">Cost Burn Rate & Resource Composition</h2>
            <p className="text-xs text-slate-400">
              Stacked allocation across GPU, CPU, Memory, Storage, Network, Idle Slack + Efficiency % overlay
            </p>
          </div>
          <div className="flex items-center gap-4 text-xs text-slate-400 vc-mono">
            <span>
              Clusters: <strong className="text-slate-100">{data?.active_clusters ?? 0}</strong>
            </span>
            <span>
              Nodes: <strong className="text-slate-100">{data?.active_nodes ?? 0}</strong>
            </span>
            <span>
              Pods: <strong className="text-slate-100">{data?.active_pods ?? 0}</strong>
            </span>
          </div>
        </div>
        <EChart option={timeSeriesOption} height={330} />
      </div>

      {/* Secondary Analytics Grid */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
        {/* Breakdown Donut */}
        <div className="vc-card p-5 lg:col-span-4 flex flex-col">
          <div className="flex items-center justify-between mb-3 gap-2">
            <h2 className="text-sm font-semibold text-white">Spend Distribution</h2>
            <div className="flex bg-slate-900 rounded-lg p-0.5 border border-slate-800 text-[11px]">
              {(['resource', 'cluster', 'provider', 'capacity'] as BreakdownTab[]).map((tab) => (
                <button
                  key={tab}
                  onClick={() => setBreakdownTab(tab)}
                  className={`px-2 py-1 rounded capitalize transition-colors ${
                    breakdownTab === tab ? 'bg-cyan-500/20 text-cyan-300 font-medium' : 'text-slate-400 hover:text-slate-200'
                  }`}
                >
                  {tab}
                </button>
              ))}
            </div>
          </div>
          <div className="flex-1 min-h-[260px]">
            <EChart option={donutOption} height={270} />
          </div>
        </div>

        {/* Top Namespaces */}
        <div className="vc-card p-5 lg:col-span-5 flex flex-col">
          <div className="flex items-center justify-between mb-3">
            <div>
              <h2 className="text-sm font-semibold text-white">Top Namespaces by Spend</h2>
              <p className="text-xs text-slate-400">Active workload allocation vs attributed idle slack</p>
            </div>
            <Link href="/allocations" className="text-xs text-cyan-400 hover:text-cyan-300 inline-flex items-center gap-1">
              Explore all <ArrowRight className="h-3 w-3" />
            </Link>
          </div>
          <div className="flex-1 min-h-[260px]">
            <EChart option={topNsOption} height={270} />
          </div>
        </div>

        {/* Cluster Quick Summary */}
        <div className="vc-card p-5 lg:col-span-3 flex flex-col">
          <div className="flex items-center justify-between mb-3">
            <h2 className="text-sm font-semibold text-white flex items-center gap-1.5">
              <Server className="h-4 w-4 text-cyan-400" />
              Cluster Spend
            </h2>
            <Link href="/clusters" className="text-xs text-cyan-400 hover:text-cyan-300">
              Topology →
            </Link>
          </div>
          <div className="space-y-3 flex-1">
            {(data?.cost_by_cluster || []).map((c) => (
              <Link
                key={c.name}
                href={`/clusters?selected=${encodeURIComponent(c.name)}`}
                className="block rounded-lg border border-slate-800/80 bg-slate-900/60 p-3 hover:border-cyan-500/40 transition-colors"
              >
                <div className="flex items-center justify-between gap-2 mb-1.5">
                  <span className="text-xs font-medium text-slate-100 truncate">{c.name}</span>
                  {c.provider && (
                    <span className={`text-[10px] uppercase font-mono px-1.5 py-0.5 rounded border ${providerBadgeStyle(c.provider)}`}>
                      {c.provider}
                    </span>
                  )}
                </div>
                <div className="flex items-baseline justify-between vc-mono">
                  <span className="text-sm font-semibold text-white">{fmtUSD(c.total_cost)}</span>
                  <span className={`text-xs ${efficiencyColor(c.efficiency)}`}>{fmtPct(c.efficiency, 0)} eff</span>
                </div>
                <div className="mt-2 h-1.5 rounded-full bg-slate-800 overflow-hidden">
                  <div
                    className="h-full rounded-full bg-gradient-to-r from-cyan-400 to-violet-500"
                    style={{ width: `${Math.min(100, c.share_pct)}%` }}
                  />
                </div>
              </Link>
            ))}
          </div>

          <Link
            href="/rightsizing"
            className="mt-4 rounded-lg bg-gradient-to-r from-emerald-500/15 to-cyan-500/15 border border-emerald-500/30 p-3 flex items-center justify-between hover:border-emerald-400/50 transition-colors"
          >
            <div className="flex items-center gap-2">
              <Sparkles className="h-4 w-4 text-emerald-400" />
              <div className="text-xs">
                <div className="font-semibold text-emerald-300">Auto-Rightsizing Ready</div>
                <div className="text-slate-400">Save {fmtUSD(data?.potential_monthly_savings_usd, 0)}/mo</div>
              </div>
            </div>
            <ArrowRight className="h-4 w-4 text-emerald-400" />
          </Link>
        </div>
      </div>
    </div>
  );
}

function KpiCard({
  title,
  value,
  sub,
  icon: Icon,
  accent,
  href,
}: {
  title: string;
  value: string;
  sub: string;
  icon: React.ComponentType<{ className?: string }>;
  accent: 'cyan' | 'emerald' | 'rose' | 'amber' | 'violet' | 'sky';
  href?: string;
}) {
  const accentMap = {
    cyan: 'text-cyan-400 bg-cyan-500/10 border-cyan-500/20',
    emerald: 'text-emerald-400 bg-emerald-500/10 border-emerald-500/20',
    rose: 'text-rose-400 bg-rose-500/10 border-rose-500/20',
    amber: 'text-amber-400 bg-amber-500/10 border-amber-500/20',
    violet: 'text-violet-400 bg-violet-500/10 border-violet-500/20',
    sky: 'text-sky-400 bg-sky-500/10 border-sky-500/20',
  };

  const inner = (
    <div className={`vc-card p-4 h-full flex flex-col justify-between ${href ? 'vc-card-hover cursor-pointer' : ''}`}>
      <div className="flex items-center justify-between gap-2">
        <span className="text-[11px] uppercase tracking-wider text-slate-400 font-medium">{title}</span>
        <span className={`p-1.5 rounded-lg border ${accentMap[accent]}`}>
          <Icon className="h-3.5 w-3.5" />
        </span>
      </div>
      <div className="mt-3">
        <div className="text-2xl font-bold tracking-tight text-white vc-mono">{value}</div>
        <div className="text-[11px] text-slate-400 mt-1 truncate">{sub}</div>
      </div>
    </div>
  );

  return href ? <Link href={href}>{inner}</Link> : inner;
}

'use client';

import React, { useEffect, useMemo, useState } from 'react';
import type { EChartsOption } from 'echarts';
import { ArrowUpDown, Search, X } from 'lucide-react';
import { api } from '@/lib/api';
import type { AllocationItem, AllocationsResponse } from '@/lib/types';
import { useFilters } from '@/components/FilterContext';
import { EChart } from '@/components/EChart';
import { efficiencyBarColor, efficiencyColor, fmtCores, fmtGiB, fmtPct, fmtUSD } from '@/lib/format';

const AGGREGATES = [
  { key: 'namespace', label: 'Namespace' },
  { key: 'controller', label: 'Workload' },
  { key: 'controller_kind', label: 'Controller Kind' },
  { key: 'service', label: 'Service' },
  { key: 'pod', label: 'Pod' },
  { key: 'container', label: 'Container' },
  { key: 'node', label: 'Node' },
  { key: 'instance_type', label: 'Instance Type' },
  { key: 'zone', label: 'Zone' },
  { key: 'storage_class', label: 'Storage Class' },
  { key: 'capacity_type', label: 'Capacity' },
  { key: 'cluster', label: 'Cluster' },
];

type SortKey = 'total_cost_usd' | 'projected_month_usd' | 'total_efficiency_pct' | 'gpu_cost_usd' | 'idle_cost_usd' | 'network_cost_usd';

export default function AllocationsPage() {
  const { window: win, cluster, refreshTick } = useFilters();
  const [aggregate, setAggregate] = useState('namespace');
  const [search, setSearch] = useState('');
  const [sortBy, setSortBy] = useState<SortKey>('total_cost_usd');
  const [sortAsc, setSortAsc] = useState(false);
  const [data, setData] = useState<AllocationsResponse | null>(null);
  const [selected, setSelected] = useState<AllocationItem | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let active = true;
    setLoading(true);
    api
      .allocations({ window: win, aggregate, cluster, search })
      .then((res) => {
        if (active) {
          setData(res);
          setLoading(false);
        }
      })
      .catch(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [win, aggregate, cluster, search, refreshTick]);

  const sortedItems = useMemo(() => {
    const list = [...(data?.items || [])];
    list.sort((a, b) => {
      const av = a[sortBy] ?? 0;
      const bv = b[sortBy] ?? 0;
      return sortAsc ? av - bv : bv - av;
    });
    return list;
  }, [data, sortBy, sortAsc]);

  const barOption = useMemo<EChartsOption>(() => {
    const top = sortedItems.slice(0, 10);
    return {
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
        backgroundColor: '#0b111e',
        borderColor: '#1e293b',
        textStyle: { color: '#e2e8f0', fontSize: 12 },
      },
      legend: { top: 0, textStyle: { color: '#94a3b8', fontSize: 11 }, itemWidth: 10, itemHeight: 10 },
      grid: { left: 56, right: 20, top: 36, bottom: 56 },
      xAxis: {
        type: 'category',
        data: top.map((t) => t.name),
        axisLine: { lineStyle: { color: '#1e293b' } },
        axisLabel: { color: '#94a3b8', fontSize: 11, rotate: 20 },
      },
      yAxis: {
        type: 'value',
        splitLine: { lineStyle: { color: 'rgba(30,41,59,0.5)', type: 'dashed' } },
        axisLabel: { color: '#64748b', fontSize: 11, formatter: (v: number) => `$${v}` },
      },
      series: [
        { name: 'GPU', type: 'bar', stack: 'a', itemStyle: { color: '#a78bfa' }, data: top.map((i) => i.gpu_cost_usd) },
        { name: 'CPU', type: 'bar', stack: 'a', itemStyle: { color: '#22d3ee' }, data: top.map((i) => i.cpu_cost_usd) },
        { name: 'Memory', type: 'bar', stack: 'a', itemStyle: { color: '#38bdf8' }, data: top.map((i) => i.mem_cost_usd) },
        { name: 'Storage', type: 'bar', stack: 'a', itemStyle: { color: '#f59e0b' }, data: top.map((i) => i.pv_cost_usd) },
        { name: 'Network', type: 'bar', stack: 'a', itemStyle: { color: '#fb7185' }, data: top.map((i) => i.network_cost_usd) },
        { name: 'Idle', type: 'bar', stack: 'a', itemStyle: { color: '#475569' }, data: top.map((i) => i.idle_cost_usd) },
      ],
    };
  }, [sortedItems]);

  const toggleSort = (k: SortKey) => {
    if (sortBy === k) {
      setSortAsc(!sortAsc);
    } else {
      setSortBy(k);
      setSortAsc(false);
    }
  };

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-white">Cost Allocation Explorer</h1>
          <p className="text-sm text-slate-400 mt-0.5">
            Multi-dimensional ClickHouse OLAP cost slicing — zero Prometheus cardinality limits
          </p>
        </div>
        <div className="flex items-center gap-4 text-xs vc-mono">
          <div className="vc-card px-3.5 py-2">
            <span className="text-slate-400">Window Total: </span>
            <strong className="text-white">{fmtUSD(data?.total_cost_usd)}</strong>
          </div>
          <div className="vc-card px-3.5 py-2">
            <span className="text-slate-400">Idle Slack: </span>
            <strong className="text-rose-400">{fmtUSD(data?.total_idle_usd)}</strong>
          </div>
          <div className="vc-card px-3.5 py-2">
            <span className="text-slate-400">Avg Efficiency: </span>
            <strong className={efficiencyColor(data?.avg_efficiency_pct ?? 0)}>{fmtPct(data?.avg_efficiency_pct)}</strong>
          </div>
        </div>
      </div>

      {/* Controls */}
      <div className="vc-card p-3.5 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-1.5 flex-wrap">
          <span className="text-xs text-slate-400 mr-1">Group by:</span>
          {AGGREGATES.map((agg) => (
            <button
              key={agg.key}
              onClick={() => setAggregate(agg.key)}
              className={`px-3 py-1.5 rounded-lg text-xs font-medium transition-colors ${
                aggregate === agg.key
                  ? 'bg-cyan-500/20 text-cyan-300 border border-cyan-500/40'
                  : 'text-slate-400 hover:text-slate-200 bg-slate-900/80 border border-slate-800'
              }`}
            >
              {agg.label}
            </button>
          ))}
        </div>

        <div className="relative w-64">
          <Search className="h-3.5 w-3.5 text-slate-500 absolute left-3 top-1/2 -translate-y-1/2" />
          <input
            type="text"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
            placeholder="Filter namespace, workload, pod, node, storage..."
            className="w-full pl-8 pr-3 py-1.5 rounded-lg bg-slate-900 border border-slate-700/80 text-xs text-slate-100 placeholder:text-slate-500 focus:outline-none focus:border-cyan-500"
          />
        </div>
      </div>

      {/* Stacked Top-10 Chart */}
      <div className="vc-card p-5">
        <h2 className="text-sm font-semibold text-white mb-2">
          Top 10 by {AGGREGATES.find((a) => a.key === aggregate)?.label} — Resource Breakdown
        </h2>
        <EChart option={barOption} height={260} />
      </div>

      {/* High-Density Allocation Table */}
      <div className="vc-card overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse">
            <thead>
              <tr className="border-b border-slate-800 bg-slate-900/70 text-[11px] uppercase tracking-wider text-slate-400">
                <th className="py-3 px-4 font-semibold">{AGGREGATES.find((a) => a.key === aggregate)?.label}</th>
                <th className="py-3 px-3 font-semibold text-right">Pods</th>
                <th className="py-3 px-3 font-semibold text-right">CPU (Use/Req)</th>
                <th className="py-3 px-3 font-semibold text-right">RAM (Use/Req)</th>
                <th className="py-3 px-3 font-semibold text-right">CPU $</th>
                <th className="py-3 px-3 font-semibold text-right">RAM $</th>
                <th className="py-3 px-3 font-semibold text-right cursor-pointer hover:text-white" onClick={() => toggleSort('gpu_cost_usd')}>
                  <span className="inline-flex items-center gap-1">GPU $ <ArrowUpDown className="h-3 w-3" /></span>
                </th>
                <th className="py-3 px-3 font-semibold text-right">PV $</th>
                <th className="py-3 px-3 font-semibold text-right cursor-pointer hover:text-white" onClick={() => toggleSort('network_cost_usd')}>
                  <span className="inline-flex items-center gap-1">Net $ <ArrowUpDown className="h-3 w-3" /></span>
                </th>
                <th className="py-3 px-3 font-semibold text-right cursor-pointer hover:text-white" onClick={() => toggleSort('idle_cost_usd')}>
                  <span className="inline-flex items-center gap-1">Idle $ <ArrowUpDown className="h-3 w-3" /></span>
                </th>
                <th className="py-3 px-3 font-semibold cursor-pointer hover:text-white" onClick={() => toggleSort('total_efficiency_pct')}>
                  <span className="inline-flex items-center gap-1">Efficiency <ArrowUpDown className="h-3 w-3" /></span>
                </th>
                <th className="py-3 px-3 font-semibold text-right cursor-pointer hover:text-white" onClick={() => toggleSort('total_cost_usd')}>
                  <span className="inline-flex items-center gap-1">Total $ <ArrowUpDown className="h-3 w-3" /></span>
                </th>
                <th className="py-3 px-4 font-semibold text-right cursor-pointer hover:text-white" onClick={() => toggleSort('projected_month_usd')}>
                  <span className="inline-flex items-center gap-1">Mo. Run Rate <ArrowUpDown className="h-3 w-3" /></span>
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70 text-xs vc-mono">
              {loading && sortedItems.length === 0 ? (
                <tr>
                  <td colSpan={13} className="py-12 text-center text-slate-500">
                    Querying ClickHouse OLAP...
                  </td>
                </tr>
              ) : sortedItems.length === 0 ? (
                <tr>
                  <td colSpan={13} className="py-12 text-center text-slate-500">
                    No allocation rows match the current filter.
                  </td>
                </tr>
              ) : (
                sortedItems.map((it) => (
                  <tr
                    key={`${it.name}-${it.cluster_id}`}
                    onClick={() => setSelected(it)}
                    className="hover:bg-slate-800/45 cursor-pointer transition-colors"
                  >
                    <td className="py-3 px-4 font-sans">
                      <div className="font-medium text-slate-100">{it.name}</div>
                      <div className="text-[11px] text-slate-500">
                        {[it.cluster_id, it.controller_kind, it.instance_type, it.zone].filter(Boolean).slice(0, 3).join(' · ')}
                      </div>
                    </td>
                    <td className="py-3 px-3 text-right text-slate-300">{it.pod_count}</td>
                    <td className="py-3 px-3 text-right text-slate-300">
                      <span className="text-cyan-300">{fmtCores(it.cpu_usage_cores)}</span>
                      <span className="text-slate-500"> / {fmtCores(it.cpu_request_cores)}</span>
                    </td>
                    <td className="py-3 px-3 text-right text-slate-300">
                      <span className="text-sky-300">{fmtGiB(it.mem_usage_gib)}</span>
                      <span className="text-slate-500"> / {fmtGiB(it.mem_request_gib)}</span>
                    </td>
                    <td className="py-3 px-3 text-right text-slate-200">{fmtUSD(it.cpu_cost_usd)}</td>
                    <td className="py-3 px-3 text-right text-slate-200">{fmtUSD(it.mem_cost_usd)}</td>
                    <td className="py-3 px-3 text-right text-violet-300">{it.gpu_cost_usd > 0 ? fmtUSD(it.gpu_cost_usd) : '—'}</td>
                    <td className="py-3 px-3 text-right text-amber-300">{it.pv_cost_usd > 0 ? fmtUSD(it.pv_cost_usd) : '—'}</td>
                    <td className="py-3 px-3 text-right text-rose-300">{it.network_cost_usd > 0 ? fmtUSD(it.network_cost_usd) : '—'}</td>
                    <td className="py-3 px-3 text-right text-slate-400">{fmtUSD(it.idle_cost_usd)}</td>
                    <td className="py-3 px-3">
                      <div className="flex items-center gap-2">
                        <div className="w-16 h-1.5 rounded-full bg-slate-800 overflow-hidden">
                          <div
                            className={`h-full rounded-full ${efficiencyBarColor(it.total_efficiency_pct)}`}
                            style={{ width: `${Math.min(100, it.total_efficiency_pct)}%` }}
                          />
                        </div>
                        <span className={efficiencyColor(it.total_efficiency_pct)}>{fmtPct(it.total_efficiency_pct, 0)}</span>
                      </div>
                    </td>
                    <td className="py-3 px-3 text-right font-semibold text-white">{fmtUSD(it.total_cost_usd)}</td>
                    <td className="py-3 px-4 text-right font-semibold text-cyan-300">{fmtUSD(it.projected_month_usd, 0)}</td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      {/* Workload Inspector Drawer */}
      {selected && (
        <div className="fixed inset-0 z-50 bg-black/60 backdrop-blur-xs flex justify-end" onClick={() => setSelected(null)}>
          <div
            className="w-full max-w-lg bg-[#0b111e] border-l border-slate-800 h-full p-6 overflow-y-auto space-y-5"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-start justify-between">
              <div>
                <div className="text-xs uppercase tracking-wider text-cyan-400 font-mono">{aggregate} detail</div>
                <h3 className="text-xl font-bold text-white mt-1">{selected.name}</h3>
                <div className="text-xs text-slate-400 mt-0.5">
                  Cluster: {selected.cluster_id} · Namespace: {selected.namespace} · {selected.controller_kind} · {selected.instance_type} ({selected.zone})
                </div>
              </div>
              <button onClick={() => setSelected(null)} className="p-1.5 rounded-lg hover:bg-slate-800 text-slate-400">
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="grid grid-cols-2 gap-3 vc-mono">
              <DetailStat label="Window Spend" value={fmtUSD(selected.total_cost_usd)} />
              <DetailStat label="Monthly Projection" value={fmtUSD(selected.projected_month_usd, 0)} />
              <DetailStat label="CPU Efficiency" value={fmtPct(selected.cpu_efficiency_pct)} />
              <DetailStat label="Memory Efficiency" value={fmtPct(selected.mem_efficiency_pct)} />
              <DetailStat label="GPU Requested / Util" value={selected.gpu_request > 0 ? `${selected.gpu_request} (${fmtPct(selected.gpu_util_pct)})` : 'None'} />
              <DetailStat label="Carbon Impact" value={`${selected.carbon_kg.toFixed(2)} kg CO₂e`} />
              <DetailStat label="Cross-AZ Traffic" value={`${selected.net_cross_az_gib.toFixed(2)} GiB`} />
              <DetailStat label="Internet Egress" value={`${selected.net_egress_gib.toFixed(2)} GiB`} />
            </div>

            <div className="rounded-xl border border-slate-800 bg-slate-900/60 p-4 space-y-2.5 text-xs vc-mono">
              <div className="font-sans font-semibold text-slate-200 mb-2">Cost Component Attribution</div>
              {[
                ['CPU Compute', selected.cpu_cost_usd, 'text-cyan-300'],
                ['Memory Compute', selected.mem_cost_usd, 'text-sky-300'],
                ['GPU Accelerators', selected.gpu_cost_usd, 'text-violet-300'],
                ['Persistent Volumes', selected.pv_cost_usd, 'text-amber-300'],
                ['Network Egress / Cross-AZ', selected.network_cost_usd, 'text-rose-300'],
                ['Attributed Node Idle Slack', selected.idle_cost_usd, 'text-slate-400'],
              ].map(([label, val, color]) => (
                <div key={String(label)} className="flex justify-between py-1 border-b border-slate-800/60 last:border-0">
                  <span className="text-slate-400 font-sans">{label}</span>
                  <span className={String(color)}>{fmtUSD(Number(val))}</span>
                </div>
              ))}
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

function DetailStat({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-lg border border-slate-800 bg-slate-900/70 p-3">
      <div className="text-[11px] font-sans text-slate-400">{label}</div>
      <div className="text-base font-semibold text-white mt-1">{value}</div>
    </div>
  );
}

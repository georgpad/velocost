'use client';

import React, { Suspense, useEffect, useMemo, useState } from 'react';
import { useSearchParams } from 'next/navigation';
import type { EChartsOption } from 'echarts';
import { CheckCircle2, Cpu, HardDrive, Network, Server, Zap } from 'lucide-react';
import { api } from '@/lib/api';
import type { ClusterDetailResponse, ClusterSummary } from '@/lib/types';
import { useFilters } from '@/components/FilterContext';
import { EChart } from '@/components/EChart';
import {
  capacityBadgeStyle,
  efficiencyColor,
  fmtPct,
  fmtUSD,
  fmtWindowBadge,
  providerBadgeStyle,
} from '@/lib/format';

function ClustersContent() {
  const searchParams = useSearchParams();
  const initialSel = searchParams.get('selected') || '';
  const { window: win, refreshTick } = useFilters();

  const [clusters, setClusters] = useState<ClusterSummary[]>([]);
  const [selectedId, setSelectedId] = useState<string>(initialSel);
  const [detail, setDetail] = useState<ClusterDetailResponse | null>(null);
  const [loadingDetail, setLoadingDetail] = useState(false);

  useEffect(() => {
    let active = true;
    api
      .clusters(win)
      .then((res) => {
        if (!active) return;
        const list = res.clusters || [];
        setClusters(list);
        if (!selectedId && list.length > 0) {
          setSelectedId(list[0].cluster_id);
        }
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [win, refreshTick, selectedId]);

  useEffect(() => {
    if (!selectedId) return;
    let active = true;
    setLoadingDetail(true);
    api
      .clusterDetails(selectedId, win)
      .then((res) => {
        if (active) {
          setDetail(res);
          setLoadingDetail(false);
        }
      })
      .catch(() => {
        if (active) setLoadingDetail(false);
      });
    return () => {
      active = false;
    };
  }, [selectedId, win, refreshTick]);

  const scatterOption = useMemo<EChartsOption>(() => {
    const nodes = detail?.nodes || [];
    const byCap: Record<string, Array<[number, number, number, string, string]>> = {
      'on-demand': [],
      spot: [],
      reserved: [],
      autopilot: [],
      'autopilot-spot': [],
      owned: [],
    };
    for (const n of nodes) {
      const bucket = byCap[n.capacity_type] ? n.capacity_type : 'on-demand';
      byCap[bucket].push([n.cpu_util_pct, n.mem_util_pct, n.hourly_cost_usd, n.node_name, n.instance_type]);
    }
    const colors: Record<string, string> = {
      'on-demand': '#94a3b8',
      spot: '#10b981',
      reserved: '#22d3ee',
      autopilot: '#38bdf8',
      'autopilot-spot': '#34d399',
      owned: '#a78bfa',
    };
    return {
      backgroundColor: 'transparent',
      tooltip: {
        backgroundColor: '#0b111e',
        borderColor: '#1e293b',
        textStyle: { color: '#e2e8f0', fontSize: 12 },
        formatter: (p: unknown) => {
          const d = (p as { data: [number, number, number, string, string] }).data;
          return `<div style="font-weight:600">${d[3]}</div>
            <div style="color:#94a3b8">${d[4]}</div>
            <div>CPU: <b>${d[0]}%</b> · RAM: <b>${d[1]}%</b></div>
            <div>Burn: <b>$${d[2].toFixed(3)}/hr</b> ($${(d[2] * 730).toFixed(0)}/mo)</div>`;
        },
      },
      legend: { top: 0, textStyle: { color: '#94a3b8', fontSize: 11 } },
      grid: { left: 48, right: 24, top: 38, bottom: 38 },
      xAxis: {
        name: 'CPU Util %',
        nameLocation: 'middle',
        nameGap: 24,
        min: 0,
        max: 100,
        splitLine: { lineStyle: { color: 'rgba(30,41,59,0.5)', type: 'dashed' } },
        axisLabel: { color: '#64748b', fontSize: 11 },
        nameTextStyle: { color: '#64748b', fontSize: 11 },
      },
      yAxis: {
        name: 'Memory Util %',
        min: 0,
        max: 100,
        splitLine: { lineStyle: { color: 'rgba(30,41,59,0.5)', type: 'dashed' } },
        axisLabel: { color: '#64748b', fontSize: 11 },
        nameTextStyle: { color: '#64748b', fontSize: 11 },
      },
      series: Object.entries(byCap)
        .filter(([, arr]) => arr.length > 0)
        .map(([cap, arr]) => ({
          name: cap,
          type: 'scatter' as const,
          itemStyle: { color: colors[cap], opacity: 0.85, borderColor: '#fff', borderWidth: 1 },
          symbolSize: (val: number[]) => Math.max(14, Math.min(54, 12 + Math.sqrt(val[2]) * 7)),
          data: arr,
        })),
    };
  }, [detail]);

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-white">Clusters & Node Topology</h1>
        <p className="text-sm text-slate-400 mt-0.5">
          Deep node-level telemetry across EKS, GKE, AKS, and Bare-Metal clusters — instance types, Spot mix, DCGM GPU power, and pod density
        </p>
      </div>

      {/* Multi-Cluster Cards */}
      <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-4 gap-4">
        {clusters.map((c) => {
          const active = c.cluster_id === selectedId;
          return (
            <button
              key={c.cluster_id}
              onClick={() => setSelectedId(c.cluster_id)}
              className={`vc-card text-left p-4 transition-all ${
                active ? 'border-cyan-400/70 bg-[#0e172a] ring-1 ring-cyan-500/30' : 'vc-card-hover'
              }`}
            >
              <div className="flex items-start justify-between gap-2">
                <div>
                  <div className="flex items-center gap-2">
                    <span className={`h-2 w-2 rounded-full ${c.status === 'healthy' ? 'bg-emerald-400' : 'bg-amber-400'}`} />
                    <span className="font-semibold text-sm text-white">{c.display_name}</span>
                  </div>
                  <div className="text-[11px] font-mono text-slate-400 mt-0.5">
                    {c.cluster_id} · {c.region}
                  </div>
                </div>
                <span className={`text-[10px] uppercase font-mono px-2 py-0.5 rounded border ${providerBadgeStyle(c.provider)}`}>
                  {c.provider}
                </span>
              </div>

              <div className="mt-4 flex items-baseline justify-between vc-mono">
                <div>
                  <div className="text-lg font-bold text-white">{fmtUSD(c.hourly_burn_usd)}/hr</div>
                  <div className="text-[11px] text-slate-400">{fmtUSD(c.projected_monthly_usd, 0)}/mo proj</div>
                </div>
                <div className="text-right">
                  <div className={`text-sm font-semibold ${efficiencyColor(c.efficiency_pct)}`}>{fmtPct(c.efficiency_pct, 0)} eff</div>
                  <div className="text-[11px] text-rose-400">{fmtPct(c.idle_pct, 0)} idle</div>
                </div>
              </div>

              <div className="mt-3 grid grid-cols-3 gap-2 pt-3 border-t border-slate-800/80 text-[11px] vc-mono text-slate-300">
                <div>
                  <span className="text-slate-500 block">Nodes</span>
                  {c.node_count}
                </div>
                <div>
                  <span className="text-slate-500 block">Pods</span>
                  {c.pod_count}
                </div>
                <div>
                  <span className="text-slate-500 block">GPUs</span>
                  <span className="text-violet-300">{c.gpu_count}</span>
                </div>
              </div>

              <div className="mt-3 flex items-center gap-1.5 flex-wrap text-[10px] font-mono">
                <span className="px-1.5 py-0.5 rounded bg-slate-800 text-slate-300">{c.k8s_version}</span>
                {c.labels?.gke_mode === 'autopilot' && (
                  <span className="px-1.5 py-0.5 rounded bg-sky-500/15 text-sky-300 border border-sky-500/30">Autopilot</span>
                )}
                {c.dcgm_enabled && (
                  <span className="px-1.5 py-0.5 rounded bg-violet-500/15 text-violet-300 border border-violet-500/30">DCGM</span>
                )}
                {c.ebpf_enabled && (
                  <span className="px-1.5 py-0.5 rounded bg-cyan-500/15 text-cyan-300 border border-cyan-500/30">eBPF</span>
                )}
                <span className="px-1.5 py-0.5 rounded bg-emerald-500/15 text-emerald-300">{fmtPct(c.spot_node_pct, 0)} Spot</span>
              </div>
            </button>
          );
        })}
      </div>

      {/* Selected Cluster Deep Dive */}
      {detail && (
        <div className="space-y-5">
          <div className="grid grid-cols-1 lg:grid-cols-12 gap-5">
            {/* Node Efficiency Scatter Plot */}
            <div className="vc-card p-5 lg:col-span-7">
              <div className="flex items-center justify-between mb-2">
                <div>
                  <h2 className="text-sm font-semibold text-white">
                    Node Utilization Matrix — {detail.cluster.display_name}
                  </h2>
                  <p className="text-xs text-slate-400">
                    Bubble size represents node hourly cost; bottom-left nodes are prime consolidation / bin-packing targets
                  </p>
                </div>
                {loadingDetail && <span className="text-xs text-cyan-400 animate-pulse">Refreshing...</span>}
              </div>
              <EChart option={scatterOption} height={290} />
            </div>

            {/* Cluster Telemetry Summary & Top Namespaces */}
            <div className="vc-card p-5 lg:col-span-5 flex flex-col justify-between">
              <div>
                <h2 className="text-sm font-semibold text-white mb-3 flex items-center gap-2">
                  <Server className="h-4 w-4 text-cyan-400" />
                  Cluster Health & Telemetry Specs
                </h2>
                <div className="grid grid-cols-2 gap-3 text-xs vc-mono mb-4">
                  <div className="rounded-lg bg-slate-900/80 border border-slate-800 p-3">
                    <div className="text-slate-400 font-sans">Avg CPU Util</div>
                    <div className="text-base font-bold text-cyan-300 mt-0.5">{fmtPct(detail.cluster.cpu_util_pct)}</div>
                  </div>
                  <div className="rounded-lg bg-slate-900/80 border border-slate-800 p-3">
                    <div className="text-slate-400 font-sans">Avg Memory Util</div>
                    <div className="text-base font-bold text-sky-300 mt-0.5">{fmtPct(detail.cluster.mem_util_pct)}</div>
                  </div>
                  <div className="rounded-lg bg-slate-900/80 border border-slate-800 p-3">
                    <div className="text-slate-400 font-sans">Avg GPU Util</div>
                    <div className="text-base font-bold text-violet-300 mt-0.5">{fmtPct(detail.cluster.gpu_util_pct)}</div>
                  </div>
                  <div className="rounded-lg bg-slate-900/80 border border-slate-800 p-3">
                    <div className="text-slate-400 font-sans">Carbon ({fmtWindowBadge(win)})</div>
                    <div className="text-base font-bold text-emerald-300 mt-0.5">{detail.cluster.carbon_kg.toFixed(1)} kg</div>
                  </div>
                </div>

                <h3 className="text-xs font-semibold uppercase tracking-wider text-slate-400 mb-2">Top Namespaces in Cluster</h3>
                <div className="space-y-2">
                  {detail.namespaces.slice(0, 5).map((ns) => (
                    <div key={ns.name} className="flex items-center justify-between text-xs py-1.5 border-b border-slate-800/60 last:border-0">
                      <span className="text-slate-200 font-medium">{ns.name}</span>
                      <div className="vc-mono flex items-center gap-3">
                        <span className={efficiencyColor(ns.total_efficiency_pct)}>{fmtPct(ns.total_efficiency_pct, 0)} eff</span>
                        <span className="text-white font-semibold w-20 text-right">{fmtUSD(ns.total_cost_usd)}</span>
                      </div>
                    </div>
                  ))}
                </div>
              </div>
            </div>
          </div>

          {/* Detailed Node Inventory Table */}
          <div className="vc-card overflow-hidden">
            <div className="px-5 py-4 border-b border-slate-800 flex items-center justify-between">
              <div>
                <h2 className="text-sm font-semibold text-white">Node Inventory ({detail.nodes.length} nodes)</h2>
                <p className="text-xs text-slate-400">Live Kubelet, cAdvisor, and NVIDIA DCGM hardware metrics</p>
              </div>
            </div>
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse">
                <thead>
                  <tr className="border-b border-slate-800 bg-slate-900/70 text-[11px] uppercase tracking-wider text-slate-400">
                    <th className="py-3 px-4">Node / Zone</th>
                    <th className="py-3 px-3">Instance / Arch</th>
                    <th className="py-3 px-3">Capacity</th>
                    <th className="py-3 px-3 text-right">CPU Use</th>
                    <th className="py-3 px-3 text-right">RAM Use</th>
                    <th className="py-3 px-3">GPU / DCGM Telemetry</th>
                    <th className="py-3 px-3 text-right">Pods</th>
                    <th className="py-3 px-3 text-right">Hourly $</th>
                    <th className="py-3 px-4 text-right">Monthly $</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-800/70 text-xs vc-mono">
                  {detail.nodes.map((n) => (
                    <tr key={n.node_name} className="hover:bg-slate-800/40">
                      <td className="py-3 px-4 font-sans">
                        <div className="flex items-center gap-1.5 font-medium text-slate-100">
                          <CheckCircle2 className={`h-3.5 w-3.5 ${n.ready ? 'text-emerald-400' : 'text-rose-400'}`} />
                          <span>{n.node_name}</span>
                        </div>
                        <div className="text-[11px] text-slate-500 mt-0.5">
                          {n.zone} · {n.os_image}
                        </div>
                      </td>
                      <td className="py-3 px-3">
                        <div className="text-slate-100 font-medium">{n.instance_type}</div>
                        <div className="text-[11px] text-slate-500">{n.architecture} · {n.kubelet_version}</div>
                      </td>
                      <td className="py-3 px-3">
                        <span className={`px-2 py-0.5 rounded border text-[11px] uppercase ${capacityBadgeStyle(n.capacity_type)}`}>
                          {n.capacity_type}
                        </span>
                      </td>
                      <td className="py-3 px-3 text-right">
                        <div className="text-cyan-300">{fmtPct(n.cpu_util_pct, 0)}</div>
                        <div className="text-[11px] text-slate-500">
                          {n.cpu_usage_cores.toFixed(1)}/{n.cpu_capacity_cores}c
                        </div>
                      </td>
                      <td className="py-3 px-3 text-right">
                        <div className="text-sky-300">{fmtPct(n.mem_util_pct, 0)}</div>
                        <div className="text-[11px] text-slate-500">
                          {n.mem_usage_gib.toFixed(0)}/{n.mem_capacity_gib.toFixed(0)} GiB
                        </div>
                      </td>
                      <td className="py-3 px-3">
                        {n.gpu_count > 0 ? (
                          <div>
                            <div className="text-violet-300 flex items-center gap-1">
                              <Cpu className="h-3 w-3" />
                              {n.gpu_count}x {n.gpu_model}
                            </div>
                            <div className="text-[11px] text-slate-400 flex items-center gap-2 mt-0.5">
                              <span>SM {fmtPct(n.gpu_utilization_pct, 0)}</span>
                              <span>·</span>
                              <span className="inline-flex items-center gap-0.5">
                                <HardDrive className="h-2.5 w-2.5" />
                                {n.gpu_mem_used_gib.toFixed(0)}/{n.gpu_mem_total_gib.toFixed(0)}G
                              </span>
                              <span>·</span>
                              <span className="inline-flex items-center gap-0.5 text-amber-300">
                                <Zap className="h-2.5 w-2.5" />
                                {n.gpu_power_watts.toFixed(0)}W
                              </span>
                            </div>
                          </div>
                        ) : (
                          <span className="text-slate-600 inline-flex items-center gap-1">
                            <Network className="h-3 w-3" /> CPU Node
                          </span>
                        )}
                      </td>
                      <td className="py-3 px-3 text-right text-slate-200">{n.pod_count}</td>
                      <td className="py-3 px-3 text-right text-slate-200">${n.hourly_cost_usd.toFixed(3)}</td>
                      <td className="py-3 px-4 text-right font-semibold text-white">{fmtUSD(n.monthly_cost_usd, 0)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

export default function ClustersPage() {
  return (
    <Suspense fallback={<div className="vc-card h-96 animate-pulse" />}>
      <ClustersContent />
    </Suspense>
  );
}

'use client';

import React, { useEffect, useMemo, useState } from 'react';
import type { EChartsOption } from 'echarts';
import { AlertTriangle, Cpu, DollarSign, Flame, Gauge, HardDrive, Zap } from 'lucide-react';
import { api } from '@/lib/api';
import type { GPUAnalyticsResponse } from '@/lib/types';
import { useFilters } from '@/components/FilterContext';
import { EChart } from '@/components/EChart';
import { efficiencyBarColor, efficiencyColor, fmtPct, fmtUSD, fmtWindowBadge, providerBadgeStyle } from '@/lib/format';

export default function GPUPage() {
  const { window: win, cluster, refreshTick } = useFilters();
  const [data, setData] = useState<GPUAnalyticsResponse | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let active = true;
    api
      .gpu(win, cluster)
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
  }, [win, cluster, refreshTick]);

  const workloadChartOption = useMemo<EChartsOption>(() => {
    const wls = data?.workloads || [];
    return {
      backgroundColor: 'transparent',
      tooltip: {
        trigger: 'axis',
        axisPointer: { type: 'shadow' },
        backgroundColor: '#0b111e',
        borderColor: '#1e293b',
        textStyle: { color: '#e2e8f0', fontSize: 12 },
      },
      legend: { top: 0, textStyle: { color: '#94a3b8', fontSize: 11 } },
      grid: { left: 56, right: 56, top: 38, bottom: 50 },
      xAxis: {
        type: 'category',
        data: wls.map((w) => w.controller_name),
        axisLine: { lineStyle: { color: '#1e293b' } },
        axisLabel: { color: '#94a3b8', fontSize: 11, rotate: 16 },
      },
      yAxis: [
        {
          type: 'value',
          name: 'Monthly $',
          nameTextStyle: { color: '#64748b', fontSize: 11 },
          splitLine: { lineStyle: { color: 'rgba(30,41,59,0.5)', type: 'dashed' } },
          axisLabel: { color: '#64748b', fontSize: 11, formatter: (v: number) => `$${v}` },
        },
        {
          type: 'value',
          name: 'SM Util %',
          min: 0,
          max: 100,
          nameTextStyle: { color: '#22d3ee', fontSize: 11 },
          splitLine: { show: false },
          axisLabel: { color: '#22d3ee', fontSize: 11, formatter: '{value}%' },
        },
      ],
      series: [
        {
          name: 'Active GPU Spend ($/mo)',
          type: 'bar',
          stack: 'gpu',
          barMaxWidth: 36,
          itemStyle: { color: '#a78bfa' },
          data: wls.map((w) => Number(Math.max(0, w.monthly_cost_usd - w.idle_waste_usd).toFixed(0))),
        },
        {
          name: 'Idle GPU Waste ($/mo)',
          type: 'bar',
          stack: 'gpu',
          barMaxWidth: 36,
          itemStyle: { color: '#fb7185', borderRadius: [4, 4, 0, 0] },
          data: wls.map((w) => Number(w.idle_waste_usd.toFixed(0))),
        },
        {
          name: 'Avg SM Util %',
          type: 'line',
          yAxisIndex: 1,
          smooth: true,
          symbolSize: 8,
          itemStyle: { color: '#22d3ee' },
          lineStyle: { width: 2.5, color: '#22d3ee' },
          data: wls.map((w) => w.avg_gpu_util_pct),
        },
      ],
    };
  }, [data]);

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold tracking-tight text-white">GPU & AI FinOps Intelligence</h1>
        <p className="text-sm text-slate-400 mt-0.5">
          NVIDIA DCGM telemetry across H100, A100, L4, and A10G fleets — SM utilization, VRAM saturation, power draw, and idle accelerator waste
        </p>
      </div>

      {/* KPI Strip */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-6 gap-4">
        <StatBox title="Active GPUs" value={String(data?.total_gpus ?? 0)} sub={`${data?.nodes.length ?? 0} GPU nodes`} icon={Cpu} accent="text-violet-400" />
        <StatBox title="GPU Monthly Burn" value={fmtUSD(data?.projected_monthly_usd, 0)} sub={`${fmtUSD(data?.total_gpu_cost_usd)} in ${fmtWindowBadge(win)}`} icon={DollarSign} accent="text-cyan-400" />
        <StatBox title="Idle GPU Savings" value={`${fmtUSD(data?.estimated_idle_savings_monthly_usd, 0)}/mo`} sub="Via MIG / scale-to-zero" icon={Flame} accent="text-rose-400" />
        <StatBox title="Avg SM Util" value={fmtPct(data?.avg_utilization_pct)} sub="DCGM_FI_DEV_GPU_UTIL" icon={Gauge} accent="text-emerald-400" />
        <StatBox title="Avg VRAM Util" value={fmtPct(data?.avg_vram_util_pct)} sub="Framebuffer memory" icon={HardDrive} accent="text-sky-400" />
        <StatBox title="GPU Power Draw" value={`${(data?.total_power_kw ?? 0).toFixed(2)} kW`} sub="Live DCGM wattage" icon={Zap} accent="text-amber-400" />
      </div>

      {/* Chart */}
      <div className="vc-card p-5">
        <h2 className="text-sm font-semibold text-white mb-1">GPU Workload Spend vs SM Utilization</h2>
        <p className="text-xs text-slate-400 mb-3">
          Tall rose bars paired with low cyan utilization reveal idle accelerators burning thousands per month
        </p>
        <EChart option={workloadChartOption} height={300} />
      </div>

      {/* GPU Workload Table */}
      <div className="vc-card overflow-hidden">
        <div className="px-5 py-4 border-b border-slate-800">
          <h2 className="text-sm font-semibold text-white">GPU Workload Cost & Efficiency Attribution</h2>
        </div>
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse">
            <thead>
              <tr className="border-b border-slate-800 bg-slate-900/70 text-[11px] uppercase tracking-wider text-slate-400">
                <th className="py-3 px-4">Workload</th>
                <th className="py-3 px-3">Accelerator</th>
                <th className="py-3 px-3 text-right">GPUs</th>
                <th className="py-3 px-3">Avg / P95 SM Util</th>
                <th className="py-3 px-3 text-right">VRAM Used</th>
                <th className="py-3 px-3 text-right">Monthly Burn</th>
                <th className="py-3 px-3 text-right">Idle Waste/Mo</th>
                <th className="py-3 px-4">Status</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70 text-xs vc-mono">
              {loading && !data ? (
                <tr>
                  <td colSpan={8} className="py-10 text-center text-slate-500">
                    Loading DCGM telemetry...
                  </td>
                </tr>
              ) : (
                (data?.workloads || []).map((w) => (
                  <tr key={`${w.cluster_id}-${w.namespace}-${w.controller_name}`} className="hover:bg-slate-800/40">
                    <td className="py-3 px-4 font-sans">
                      <div className="font-medium text-white">{w.controller_name}</div>
                      <div className="text-[11px] text-slate-500">
                        {w.cluster_id} · {w.namespace}
                      </div>
                    </td>
                    <td className="py-3 px-3 text-violet-300">{w.gpu_model}</td>
                    <td className="py-3 px-3 text-right text-slate-200">{w.gpu_requested}</td>
                    <td className="py-3 px-3">
                      <div className="flex items-center gap-2">
                        <div className="w-20 h-1.5 rounded-full bg-slate-800 overflow-hidden">
                          <div
                            className={`h-full rounded-full ${efficiencyBarColor(w.avg_gpu_util_pct)}`}
                            style={{ width: `${Math.min(100, w.avg_gpu_util_pct)}%` }}
                          />
                        </div>
                        <span className={efficiencyColor(w.avg_gpu_util_pct)}>{fmtPct(w.avg_gpu_util_pct)}</span>
                        <span className="text-slate-500">({fmtPct(w.peak_gpu_util_pct, 0)} pk)</span>
                      </div>
                    </td>
                    <td className="py-3 px-3 text-right text-sky-300">{w.avg_vram_used_gib.toFixed(1)} GiB</td>
                    <td className="py-3 px-3 text-right font-semibold text-white">{fmtUSD(w.monthly_cost_usd, 0)}</td>
                    <td className="py-3 px-3 text-right text-rose-400">{fmtUSD(w.idle_waste_usd, 0)}</td>
                    <td className="py-3 px-4">
                      {w.efficiency_status === 'critical-idle' ? (
                        <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-rose-500/15 text-rose-300 border border-rose-500/35">
                          <AlertTriangle className="h-3 w-3" /> Idle GPU
                        </span>
                      ) : w.efficiency_status === 'underutilized' ? (
                        <span className="px-2 py-0.5 rounded bg-amber-500/15 text-amber-300 border border-amber-500/35">Underutilized</span>
                      ) : (
                        <span className="px-2 py-0.5 rounded bg-emerald-500/15 text-emerald-300 border border-emerald-500/35">Optimal</span>
                      )}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </div>

      {/* GPU Node Fleet Cards */}
      <div>
        <h2 className="text-sm font-semibold text-white mb-3">GPU Hardware Nodes ({data?.nodes.length ?? 0})</h2>
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-4">
          {(data?.nodes || []).map((n) => (
            <div key={`${n.cluster_id}-${n.node_name}`} className="vc-card p-4 space-y-3">
              <div className="flex items-start justify-between gap-2">
                <div>
                  <div className="text-sm font-semibold text-white">{n.node_name}</div>
                  <div className="text-[11px] font-mono text-slate-400">
                    {n.cluster_id} · {n.instance_type}
                  </div>
                </div>
                <span className={`text-[10px] uppercase font-mono px-2 py-0.5 rounded border ${providerBadgeStyle(n.provider)}`}>
                  {n.provider}
                </span>
              </div>
              <div className="flex items-center justify-between text-xs vc-mono">
                <span className="text-violet-300 font-semibold">
                  {n.gpu_count}x {n.gpu_model}
                </span>
                <span className="text-white font-semibold">{fmtUSD(n.monthly_cost_usd, 0)}/mo</span>
              </div>
              <div className="grid grid-cols-3 gap-2 text-xs vc-mono pt-2 border-t border-slate-800/70">
                <div>
                  <span className="text-slate-500 block text-[10px]">SM UTIL</span>
                  <span className={efficiencyColor(n.gpu_utilization_pct)}>{fmtPct(n.gpu_utilization_pct)}</span>
                </div>
                <div>
                  <span className="text-slate-500 block text-[10px]">VRAM</span>
                  <span className="text-sky-300">
                    {n.gpu_mem_used_gib.toFixed(0)}/{n.gpu_mem_total_gib.toFixed(0)}G
                  </span>
                </div>
                <div>
                  <span className="text-slate-500 block text-[10px]">DCGM PWR</span>
                  <span className="text-amber-300">{n.gpu_power_watts.toFixed(0)}W</span>
                </div>
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function StatBox({
  title,
  value,
  sub,
  icon: Icon,
  accent,
}: {
  title: string;
  value: string;
  sub: string;
  icon: React.ComponentType<{ className?: string }>;
  accent: string;
}) {
  return (
    <div className="vc-card p-4">
      <div className="flex items-center justify-between text-[11px] uppercase tracking-wider text-slate-400">
        <span>{title}</span>
        <Icon className={`h-4 w-4 ${accent}`} />
      </div>
      <div className="text-2xl font-bold text-white vc-mono mt-2">{value}</div>
      <div className="text-[11px] text-slate-400 mt-1">{sub}</div>
    </div>
  );
}

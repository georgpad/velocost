'use client';

import React, { useEffect, useState } from 'react';
import { AlertTriangle, Check, Copy, Cpu, ShieldAlert, Sparkles, Terminal, TrendingDown, X } from 'lucide-react';
import { api } from '@/lib/api';
import type { RightsizingRecommendation, RightsizingResponse } from '@/lib/types';
import { useFilters } from '@/components/FilterContext';
import { fmtCores, fmtGiB, fmtUSD } from '@/lib/format';

type Profile = 'conservative' | 'balanced' | 'aggressive';

export default function RightsizingPage() {
  const { window: win, cluster, refreshTick } = useFilters();
  const [profile, setProfile] = useState<Profile>('balanced');
  const [data, setData] = useState<RightsizingResponse | null>(null);
  const [loading, setLoading] = useState(true);
  const [activeRec, setActiveRec] = useState<RightsizingRecommendation | null>(null);
  const [copiedKey, setCopiedKey] = useState<string | null>(null);

  useEffect(() => {
    let active = true;
    setLoading(true);
    api
      .rightsizing(win, cluster, profile)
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
  }, [win, cluster, profile, refreshTick]);

  const copyText = (key: string, text: string) => {
    navigator.clipboard?.writeText(text);
    setCopiedKey(key);
    setTimeout(() => setCopiedKey(null), 1800);
  };

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-white">Workload Rightsizing Engine</h1>
          <p className="text-sm text-slate-400 mt-0.5">
            Native ClickHouse P50 / P95 / P99 quantile analysis with copy-ready Kubernetes patches and OOM risk detection
          </p>
        </div>

        {/* Risk Profile Switcher */}
        <div className="flex items-center gap-1 bg-slate-900 border border-slate-800 rounded-lg p-1 text-xs">
          {(['conservative', 'balanced', 'aggressive'] as Profile[]).map((p) => (
            <button
              key={p}
              onClick={() => setProfile(p)}
              className={`px-3 py-1.5 rounded-md capitalize font-medium transition-colors ${
                profile === p ? 'bg-cyan-500/20 text-cyan-300' : 'text-slate-400 hover:text-slate-200'
              }`}
            >
              {p}
            </button>
          ))}
        </div>
      </div>

      {/* Savings Banner */}
      <div className="rounded-xl border border-emerald-500/30 bg-gradient-to-r from-emerald-950/40 via-[#0b1322] to-cyan-950/30 p-5 grid grid-cols-1 md:grid-cols-4 gap-5">
        <div>
          <div className="text-xs uppercase tracking-wider text-emerald-400 font-semibold flex items-center gap-1.5">
            <Sparkles className="h-3.5 w-3.5" /> Monthly Savings Potential
          </div>
          <div className="text-3xl font-bold text-white vc-mono mt-1">{fmtUSD(data?.total_monthly_savings_usd, 0)}/mo</div>
          <div className="text-xs text-slate-400 mt-1 vc-mono">{fmtUSD(data?.total_annual_savings_usd, 0)} annualized run-rate</div>
        </div>
        <div className="border-t md:border-t-0 md:border-l border-slate-800/80 pt-3 md:pt-0 md:pl-5">
          <div className="text-xs text-slate-400 flex items-center gap-1.5">
            <TrendingDown className="h-3.5 w-3.5 text-cyan-400" /> Over-Provisioned
          </div>
          <div className="text-2xl font-bold text-cyan-300 vc-mono mt-1">{data?.over_provisioned_count ?? 0}</div>
          <div className="text-xs text-slate-500">Workloads with excess CPU/RAM requests</div>
        </div>
        <div className="border-t md:border-t-0 md:border-l border-slate-800/80 pt-3 md:pt-0 md:pl-5">
          <div className="text-xs text-slate-400 flex items-center gap-1.5">
            <ShieldAlert className="h-3.5 w-3.5 text-amber-400" /> Under-Provisioned (Risk)
          </div>
          <div className="text-2xl font-bold text-amber-300 vc-mono mt-1">{data?.under_provisioned_count ?? 0}</div>
          <div className="text-xs text-slate-500">P99 approaching request limits (OOM/throttle)</div>
        </div>
        <div className="border-t md:border-t-0 md:border-l border-slate-800/80 pt-3 md:pt-0 md:pl-5">
          <div className="text-xs text-slate-400 flex items-center gap-1.5">
            <Cpu className="h-3.5 w-3.5 text-rose-400" /> Idle GPU Allocations
          </div>
          <div className="text-2xl font-bold text-rose-400 vc-mono mt-1">{data?.idle_gpu_count ?? 0}</div>
          <div className="text-xs text-slate-500">Accelerators running below 22% utilization</div>
        </div>
      </div>

      {/* Recommendations List */}
      <div className="space-y-3">
        {loading && !data ? (
          <div className="vc-card h-64 animate-pulse" />
        ) : (data?.recommendations || []).length === 0 ? (
          <div className="vc-card p-10 text-center text-slate-400 text-sm">
            No rightsizing recommendations for the selected window and cluster.
          </div>
        ) : (
          (data?.recommendations || []).map((rec) => (
            <div key={rec.id} className="vc-card p-4 hover:border-cyan-500/40 transition-colors">
              <div className="flex flex-wrap items-start justify-between gap-4">
                <div className="space-y-1">
                  <div className="flex items-center gap-2 flex-wrap">
                    <CategoryBadge category={rec.category} />
                    <span className="font-semibold text-white text-sm">
                      {rec.namespace}/{rec.controller_name}
                    </span>
                    <span className="text-xs font-mono text-slate-400">
                      ({rec.controller_kind} · container: {rec.container_name} · {rec.pod_count} pods)
                    </span>
                  </div>
                  <div className="text-xs text-slate-400">
                    <span className="font-mono text-slate-500 mr-2">{rec.cluster_id}</span>
                    {rec.reason}
                  </div>
                </div>

                <div className="flex items-center gap-4">
                  <div className="text-right vc-mono">
                    {rec.monthly_savings_usd > 0 ? (
                      <>
                        <div className="text-lg font-bold text-emerald-400">+{fmtUSD(rec.monthly_savings_usd, 0)}/mo</div>
                        <div className="text-[11px] text-slate-400">{rec.confidence_pct}% confidence</div>
                      </>
                    ) : (
                      <>
                        <div className="text-sm font-bold text-amber-400">Reliability Fix</div>
                        <div className="text-[11px] text-slate-400">Prevent OOM / Throttle</div>
                      </>
                    )}
                  </div>
                  <button
                    onClick={() => setActiveRec(rec)}
                    className="px-3 py-2 rounded-lg bg-cyan-500/15 border border-cyan-500/35 text-cyan-300 text-xs font-medium hover:bg-cyan-500/25 inline-flex items-center gap-1.5 transition-colors"
                  >
                    <Terminal className="h-3.5 w-3.5" />
                    View Patch
                  </button>
                </div>
              </div>

              {/* Metrics Comparison Bar */}
              <div className="mt-4 pt-3 border-t border-slate-800/70 grid grid-cols-1 md:grid-cols-2 gap-4 text-xs vc-mono">
                <div className="rounded-lg bg-slate-900/70 border border-slate-800/80 p-3 flex items-center justify-between">
                  <div>
                    <div className="text-[10px] text-slate-500 uppercase">CPU Request → Recommended</div>
                    <div className="mt-1 text-sm">
                      <span className="text-slate-400 line-through mr-2">{fmtCores(rec.current_cpu_req_cores)}</span>
                      <span className="text-cyan-300 font-semibold">{fmtCores(rec.recommended_cpu_req_cores)}</span>
                    </div>
                  </div>
                  <div className="text-right text-[11px] text-slate-400">
                    <div>P50: {fmtCores(rec.p50_cpu_usage_cores)}</div>
                    <div>
                      P95: <span className="text-slate-200">{fmtCores(rec.p95_cpu_usage_cores)}</span> · P99: {fmtCores(rec.p99_cpu_usage_cores)}
                    </div>
                  </div>
                </div>

                <div className="rounded-lg bg-slate-900/70 border border-slate-800/80 p-3 flex items-center justify-between">
                  <div>
                    <div className="text-[10px] text-slate-500 uppercase">Memory Request → Recommended</div>
                    <div className="mt-1 text-sm">
                      <span className="text-slate-400 line-through mr-2">{fmtGiB(rec.current_mem_req_gib)}</span>
                      <span className="text-sky-300 font-semibold">{fmtGiB(rec.recommended_mem_req_gib)}</span>
                    </div>
                  </div>
                  <div className="text-right text-[11px] text-slate-400">
                    <div>P50: {fmtGiB(rec.p50_mem_usage_gib)}</div>
                    <div>
                      P95: <span className="text-slate-200">{fmtGiB(rec.p95_mem_usage_gib)}</span> · P99: {fmtGiB(rec.p99_mem_usage_gib)}
                    </div>
                  </div>
                </div>
              </div>
            </div>
          ))
        )}
      </div>

      {/* Patch Modal */}
      {activeRec && (
        <div className="fixed inset-0 z-50 bg-black/70 backdrop-blur-xs flex items-center justify-center p-4" onClick={() => setActiveRec(null)}>
          <div className="vc-card max-w-2xl w-full p-6 space-y-4 border-cyan-500/40" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-start justify-between">
              <div>
                <h3 className="text-lg font-bold text-white">
                  Apply Rightsizing Patch — {activeRec.namespace}/{activeRec.controller_name}
                </h3>
                <p className="text-xs text-slate-400 mt-0.5">
                  Cluster: {activeRec.cluster_id} · Profile: {profile} · Est. savings: {fmtUSD(activeRec.monthly_savings_usd, 0)}/mo
                </p>
              </div>
              <button onClick={() => setActiveRec(null)} className="p-1.5 rounded-lg hover:bg-slate-800 text-slate-400">
                <X className="h-4 w-4" />
              </button>
            </div>

            <div>
              <div className="flex items-center justify-between mb-1.5">
                <span className="text-xs font-semibold text-slate-300">GitOps YAML Diff</span>
                <button
                  onClick={() => copyText('yaml', activeRec.yaml_manifest_diff)}
                  className="text-xs text-cyan-400 hover:text-cyan-300 inline-flex items-center gap-1"
                >
                  {copiedKey === 'yaml' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                  {copiedKey === 'yaml' ? 'Copied' : 'Copy YAML'}
                </button>
              </div>
              <pre className="rounded-lg bg-[#05080f] border border-slate-800 p-4 text-xs font-mono overflow-x-auto leading-relaxed">
                {activeRec.yaml_manifest_diff.split('\n').map((line, idx) => (
                  <div
                    key={idx}
                    className={
                      line.startsWith('+')
                        ? 'text-emerald-400 bg-emerald-500/10 px-1 -mx-1'
                        : line.startsWith('-')
                          ? 'text-rose-400 bg-rose-500/10 px-1 -mx-1'
                          : 'text-slate-300'
                    }
                  >
                    {line}
                  </div>
                ))}
              </pre>
            </div>

            <div>
              <div className="flex items-center justify-between mb-1.5">
                <span className="text-xs font-semibold text-slate-300">One-Click kubectl Command</span>
                <button
                  onClick={() => copyText('kubectl', activeRec.kubectl_patch)}
                  className="text-xs text-cyan-400 hover:text-cyan-300 inline-flex items-center gap-1"
                >
                  {copiedKey === 'kubectl' ? <Check className="h-3.5 w-3.5" /> : <Copy className="h-3.5 w-3.5" />}
                  {copiedKey === 'kubectl' ? 'Copied' : 'Copy Command'}
                </button>
              </div>
              <pre className="rounded-lg bg-[#05080f] border border-slate-800 p-3.5 text-xs font-mono text-cyan-300 overflow-x-auto whitespace-pre-wrap break-all">
                {activeRec.kubectl_patch}
              </pre>
            </div>
          </div>
        </div>
      )}
    </div>
  );
}

function CategoryBadge({ category }: { category: RightsizingRecommendation['category'] }) {
  if (category === 'idle-gpu') {
    return (
      <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded text-[11px] font-medium bg-rose-500/15 text-rose-300 border border-rose-500/35">
        <Cpu className="h-3 w-3" /> Idle GPU
      </span>
    );
  }
  if (category === 'under-provisioned') {
    return (
      <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded text-[11px] font-medium bg-amber-500/15 text-amber-300 border border-amber-500/35">
        <AlertTriangle className="h-3 w-3" /> Under-Provisioned
      </span>
    );
  }
  return (
    <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded text-[11px] font-medium bg-emerald-500/15 text-emerald-300 border border-emerald-500/35">
      <TrendingDown className="h-3 w-3" /> Over-Provisioned
    </span>
  );
}

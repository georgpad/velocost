'use client';

import React, { useEffect, useState } from 'react';
import { AlertTriangle, CheckCircle2, Flame, Network, TrendingUp } from 'lucide-react';
import { api } from '@/lib/api';
import type { AnomalyRecord } from '@/lib/types';
import { useFilters } from '@/components/FilterContext';
import { fmtUSD } from '@/lib/format';

export default function AnomaliesPage() {
  const { refreshTick } = useFilters();
  const [anomalies, setAnomalies] = useState<AnomalyRecord[]>([]);
  const [loading, setLoading] = useState(true);
  const [filterStatus, setFilterStatus] = useState<'all' | 'open' | 'acknowledged'>('all');

  const load = () => {
    api
      .anomalies('7d')
      .then((res) => {
        setAnomalies(res.anomalies || []);
        setLoading(false);
      })
      .catch(() => setLoading(false));
  };

  useEffect(() => {
    load();
  }, [refreshTick]);

  const handleAck = async (id: string) => {
    try {
      await api.ackAnomaly(id);
      setAnomalies((prev) => prev.map((a) => (a.id === id ? { ...a, status: 'acknowledged' } : a)));
    } catch {
      // ignore
    }
  };

  const filtered = anomalies.filter((a) => filterStatus === 'all' || a.status === filterStatus);
  const openCount = anomalies.filter((a) => a.status === 'open').length;

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-white">Cost & Egress Anomaly Detection</h1>
          <p className="text-sm text-slate-400 mt-0.5">
            Automated rolling 24h baseline vs real-time burn-rate detection for compute spikes and cross-AZ / internet egress surges
          </p>
        </div>

        <div className="flex items-center gap-1 bg-slate-900 border border-slate-800 rounded-lg p-1 text-xs">
          {(['all', 'open', 'acknowledged'] as const).map((st) => (
            <button
              key={st}
              onClick={() => setFilterStatus(st)}
              className={`px-3 py-1.5 rounded-md capitalize font-medium ${
                filterStatus === st ? 'bg-cyan-500/20 text-cyan-300' : 'text-slate-400 hover:text-slate-200'
              }`}
            >
              {st} {st === 'open' ? `(${openCount})` : ''}
            </button>
          ))}
        </div>
      </div>

      {loading && anomalies.length === 0 ? (
        <div className="vc-card h-64 animate-pulse" />
      ) : filtered.length === 0 ? (
        <div className="vc-card p-12 text-center">
          <CheckCircle2 className="h-8 w-8 text-emerald-400 mx-auto mb-2" />
          <div className="text-sm font-medium text-white">No anomalies matching filter</div>
          <div className="text-xs text-slate-400 mt-1">All clusters are tracking within normal baseline spend envelopes.</div>
        </div>
      ) : (
        <div className="space-y-3">
          {filtered.map((a) => {
            const sevStyles =
              a.severity === 'critical'
                ? 'bg-rose-500/15 text-rose-300 border-rose-500/40'
                : a.severity === 'high'
                  ? 'bg-amber-500/15 text-amber-300 border-amber-500/40'
                  : 'bg-cyan-500/15 text-cyan-300 border-cyan-500/40';
            const extraMonthly = Math.max(0, (a.current_hourly_usd - a.baseline_hourly_usd) * 730);
            const barRatio = Math.min(100, (a.baseline_hourly_usd / Math.max(a.current_hourly_usd, 0.01)) * 100);

            return (
              <div key={a.id} className="vc-card p-5 flex flex-col lg:flex-row lg:items-center justify-between gap-5">
                <div className="space-y-2 flex-1">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className={`text-[10px] uppercase font-mono font-semibold px-2 py-0.5 rounded border ${sevStyles}`}>
                      {a.severity}
                    </span>
                    <span className="inline-flex items-center gap-1 text-xs font-mono text-slate-300 bg-slate-800 px-2 py-0.5 rounded">
                      {a.metric === 'network_egress' ? (
                        <Network className="h-3 w-3 text-rose-400" />
                      ) : (
                        <Flame className="h-3 w-3 text-amber-400" />
                      )}
                      {a.metric}
                    </span>
                    <span className="text-sm font-semibold text-white">
                      {a.namespace}/{a.workload}
                    </span>
                    <span className="text-xs font-mono text-slate-500">{a.cluster_id}</span>
                  </div>
                  <p className="text-xs text-slate-300">{a.description}</p>
                  <div className="max-w-md pt-1">
                    <div className="flex justify-between text-[11px] font-mono text-slate-400 mb-1">
                      <span>Baseline: {fmtUSD(a.baseline_hourly_usd)}/hr</span>
                      <span className="text-rose-300 font-semibold">
                        Current: {fmtUSD(a.current_hourly_usd)}/hr (+{a.delta_pct.toFixed(0)}%)
                      </span>
                    </div>
                    <div className="h-2 rounded-full bg-rose-500/35 overflow-hidden relative">
                      <div className="h-full bg-cyan-400 rounded-full" style={{ width: `${barRatio}%` }} />
                    </div>
                  </div>
                </div>

                <div className="flex items-center gap-4 shrink-0">
                  <div className="text-right vc-mono">
                    <div className="text-xs text-slate-400 flex items-center justify-end gap-1">
                      <TrendingUp className="h-3.5 w-3.5 text-rose-400" /> Impact Run-Rate
                    </div>
                    <div className="text-lg font-bold text-rose-400">+{fmtUSD(extraMonthly, 0)}/mo</div>
                    <div className="text-[10px] text-slate-500">{new Date(a.detected_at).toLocaleString()}</div>
                  </div>

                  {a.status === 'open' ? (
                    <button
                      onClick={() => handleAck(a.id)}
                      className="px-3.5 py-2 rounded-lg bg-slate-800 hover:bg-cyan-500/20 border border-slate-700 hover:border-cyan-500/40 text-xs font-medium text-slate-200 hover:text-cyan-300 transition-colors"
                    >
                      Acknowledge
                    </button>
                  ) : (
                    <span className="inline-flex items-center gap-1 px-3 py-1.5 rounded-lg bg-emerald-500/15 border border-emerald-500/30 text-emerald-300 text-xs">
                      <CheckCircle2 className="h-3.5 w-3.5" /> Acknowledged
                    </span>
                  )}
                </div>
              </div>
            );
          })}
        </div>
      )}

      <div className="vc-card p-4 flex items-center gap-3 text-xs text-slate-400">
        <AlertTriangle className="h-4 w-4 text-cyan-400 shrink-0" />
        <span>
          Enterprise module hooks in <code className="text-cyan-300">ee/</code> support routing open anomalies to Slack, PagerDuty, Microsoft Teams, and automated GitHub PR rollback guards.
        </span>
      </div>
    </div>
  );
}

'use client';

import React, { useEffect, useState } from 'react';
import { Check, CloudDownload, Database, Download, Plus, RefreshCw, Tag } from 'lucide-react';
import { api } from '@/lib/api';
import type { InstanceRate, PricingResponse } from '@/lib/types';
import { useFilters } from '@/components/FilterContext';
import { providerBadgeStyle } from '@/lib/format';

export default function PricingPage() {
  const { window: win } = useFilters();
  const [data, setData] = useState<PricingResponse | null>(null);
  const [providerFilter, setProviderFilter] = useState('all');
  const [showForm, setShowForm] = useState(false);
  const [savedBanner, setSavedBanner] = useState<string | null>(null);
  const [syncing, setSyncing] = useState(false);

  const [form, setForm] = useState({
    provider: 'onprem',
    region: 'dc-frankfurt-1',
    instance_type: '',
    vcpu: 32,
    memory_gib: 128,
    gpu_count: 0,
    gpu_model: '',
    hourly_price_usd: 0.85,
  });

  const load = () => {
    api
      .pricing()
      .then((res) => setData(res))
      .catch(() => {});
  };

  useEffect(() => {
    load();
  }, []);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!form.instance_type.trim()) return;
    await api.upsertPricing({
      ...form,
      capacity_type: form.provider === 'onprem' ? 'owned' : 'on-demand',
      cpu_weight: form.gpu_count > 0 ? 0.15 : 0.65,
      mem_weight: form.gpu_count > 0 ? 0.1 : 0.35,
      gpu_weight: form.gpu_count > 0 ? 0.75 : 0,
    });
    setSavedBanner('Custom pricing rate card saved to ClickHouse (persists across pod restarts) and active immediately.');
    setShowForm(false);
    setForm((f) => ({ ...f, instance_type: '' }));
    load();
    setTimeout(() => setSavedBanner(null), 4000);
  };

  const handleSyncNow = async () => {
    setSyncing(true);
    try {
      const res = await api.syncPricing();
      const count = res.sync_status?.total_synced ?? 0;
      setSavedBanner(`Live cloud pricing sync complete — updated ${count} rate cards and persisted to ClickHouse.`);
      load();
      setTimeout(() => setSavedBanner(null), 5000);
    } catch {
      setSavedBanner('Pricing sync encountered a network error; built-in & persisted ClickHouse rates remain active.');
    } finally {
      setSyncing(false);
    }
  };

  const rates: InstanceRate[] = (data?.rates || []).filter(
    (r) => providerFilter === 'all' || r.provider.toLowerCase() === providerFilter
  );
  const spotMult = data?.spot_multiplier ?? 0.34;
  const resMult = data?.reserved_multiplier ?? 0.62;
  const sync = data?.sync_status;

  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-end justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold tracking-tight text-white">Cloud Pricing & Custom Rate Cards</h1>
          <p className="text-sm text-slate-400 mt-0.5">
            Automatic instant-on-deploy + monthly cloud pricing sync, persisted in ClickHouse across pod restarts
          </p>
        </div>

        <div className="flex items-center gap-2.5 flex-wrap">
          <button
            onClick={handleSyncNow}
            disabled={syncing || sync?.in_progress}
            className="px-3.5 py-2 rounded-lg bg-emerald-500/15 border border-emerald-500/35 text-emerald-300 text-xs font-medium hover:bg-emerald-500/25 disabled:opacity-50 inline-flex items-center gap-1.5 transition-colors"
          >
            <RefreshCw className={`h-3.5 w-3.5 ${syncing || sync?.in_progress ? 'animate-spin' : ''}`} />
            {syncing || sync?.in_progress ? 'Syncing Live Prices...' : 'Sync Live Prices Now'}
          </button>
          <button
            onClick={() => setShowForm(!showForm)}
            className="px-3.5 py-2 rounded-lg bg-cyan-500/20 border border-cyan-500/40 text-cyan-300 text-xs font-medium hover:bg-cyan-500/30 inline-flex items-center gap-1.5"
          >
            <Plus className="h-3.5 w-3.5" />
            Add / Override Rate Card
          </button>
          <a
            href={`/api/v1/export/focus?window=${encodeURIComponent(win)}`}
            className="px-3.5 py-2 rounded-lg bg-slate-900 border border-slate-700 hover:border-cyan-500/50 text-xs text-slate-200 inline-flex items-center gap-1.5"
          >
            <Download className="h-3.5 w-3.5 text-cyan-400" />
            Export FOCUS 1.0 CSV
          </a>
        </div>
      </div>

      {/* Live Sync & Persistence Status Card */}
      {sync && (
        <div className="vc-card p-4 flex flex-col lg:flex-row lg:items-center justify-between gap-4">
          <div className="flex items-start gap-3">
            <div className="p-2 rounded-lg bg-cyan-500/10 border border-cyan-500/25 text-cyan-400">
              <CloudDownload className="h-4 w-4" />
            </div>
            <div className="text-xs space-y-1">
              <div className="font-semibold text-white flex items-center gap-2 flex-wrap">
                <span>Live Cloud Pricing Sync</span>
                <span className="px-2 py-0.5 rounded bg-emerald-500/15 text-emerald-300 border border-emerald-500/30 font-mono text-[10px]">
                  Every {Math.round((sync.interval_hours || 720) / 24)}d (Monthly)
                </span>
                <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded bg-slate-800 text-slate-300 font-mono text-[10px]">
                  <Database className="h-2.5 w-2.5 text-cyan-400" /> ClickHouse Persisted
                </span>
              </div>
              <div className="text-slate-400 vc-mono">
                Last sync: <span className="text-slate-200">{sync.last_sync_at ? new Date(sync.last_sync_at).toLocaleString() : 'Running initial sync...'}</span>
                {sync.next_sync_at && (
                  <>
                    {' · '}Next refresh: <span className="text-slate-200">{new Date(sync.next_sync_at).toLocaleDateString()}</span>
                  </>
                )}
              </div>
            </div>
          </div>

          <div className="flex items-center gap-2 flex-wrap">
            {(sync.providers || []).map((p) => (
              <div
                key={p.provider}
                title={p.message}
                className="px-2.5 py-1.5 rounded-lg bg-slate-900 border border-slate-800 text-[11px] font-mono flex items-center gap-2"
              >
                <span
                  className={`h-2 w-2 rounded-full ${
                    p.status === 'ok' ? 'bg-emerald-400' : p.status === 'fallback' ? 'bg-amber-400' : 'bg-rose-400'
                  }`}
                />
                <span className="uppercase text-slate-200 font-semibold">{p.provider}</span>
                <span className="text-slate-400">{p.status === 'ok' ? `${p.rates_updated} live` : 'catalog'}</span>
              </div>
            ))}
          </div>
        </div>
      )}

      {savedBanner && (
        <div className="rounded-xl border border-emerald-500/40 bg-emerald-500/10 px-4 py-3 text-xs text-emerald-300 flex items-center gap-2">
          <Check className="h-4 w-4 shrink-0" /> {savedBanner}
        </div>
      )}

      {showForm && (
        <form onSubmit={handleSubmit} className="vc-card p-5 space-y-4 border-cyan-500/40">
          <div className="text-sm font-semibold text-white flex items-center gap-2">
            <Tag className="h-4 w-4 text-cyan-400" /> Define Custom / Negotiated Rate Card (Saved in ClickHouse)
          </div>
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3 text-xs">
            <label className="space-y-1">
              <span className="text-slate-400">Provider</span>
              <select
                value={form.provider}
                onChange={(e) => setForm({ ...form, provider: e.target.value })}
                className="w-full bg-slate-900 border border-slate-700 rounded-lg px-3 py-2 text-slate-100"
              >
                <option value="aws">AWS</option>
                <option value="gcp">GCP</option>
                <option value="azure">Azure</option>
                <option value="onprem">On-Prem</option>
              </select>
            </label>
            <label className="space-y-1">
              <span className="text-slate-400">Region / Datacenter</span>
              <input
                value={form.region}
                onChange={(e) => setForm({ ...form, region: e.target.value })}
                className="w-full bg-slate-900 border border-slate-700 rounded-lg px-3 py-2 text-slate-100"
              />
            </label>
            <label className="space-y-1">
              <span className="text-slate-400">Instance Type</span>
              <input
                required
                placeholder="e.g. e2-standard-8 or bm-gpu-02"
                value={form.instance_type}
                onChange={(e) => setForm({ ...form, instance_type: e.target.value })}
                className="w-full bg-slate-900 border border-slate-700 rounded-lg px-3 py-2 text-slate-100"
              />
            </label>
            <label className="space-y-1">
              <span className="text-slate-400">Hourly Rate (USD)</span>
              <input
                type="number"
                step="0.0001"
                min="0.001"
                value={form.hourly_price_usd}
                onChange={(e) => setForm({ ...form, hourly_price_usd: parseFloat(e.target.value) || 0 })}
                className="w-full bg-slate-900 border border-slate-700 rounded-lg px-3 py-2 text-slate-100"
              />
            </label>
            <label className="space-y-1">
              <span className="text-slate-400">vCPU</span>
              <input
                type="number"
                value={form.vcpu}
                onChange={(e) => setForm({ ...form, vcpu: parseInt(e.target.value, 10) || 1 })}
                className="w-full bg-slate-900 border border-slate-700 rounded-lg px-3 py-2 text-slate-100"
              />
            </label>
            <label className="space-y-1">
              <span className="text-slate-400">Memory (GiB)</span>
              <input
                type="number"
                value={form.memory_gib}
                onChange={(e) => setForm({ ...form, memory_gib: parseFloat(e.target.value) || 1 })}
                className="w-full bg-slate-900 border border-slate-700 rounded-lg px-3 py-2 text-slate-100"
              />
            </label>
            <label className="space-y-1">
              <span className="text-slate-400">GPU Count</span>
              <input
                type="number"
                value={form.gpu_count}
                onChange={(e) => setForm({ ...form, gpu_count: parseInt(e.target.value, 10) || 0 })}
                className="w-full bg-slate-900 border border-slate-700 rounded-lg px-3 py-2 text-slate-100"
              />
            </label>
            <label className="space-y-1">
              <span className="text-slate-400">GPU Model (optional)</span>
              <input
                placeholder="e.g. NVIDIA H200"
                value={form.gpu_model}
                onChange={(e) => setForm({ ...form, gpu_model: e.target.value })}
                className="w-full bg-slate-900 border border-slate-700 rounded-lg px-3 py-2 text-slate-100"
              />
            </label>
          </div>
          <div className="flex justify-end gap-2">
            <button type="button" onClick={() => setShowForm(false)} className="px-3 py-1.5 text-xs text-slate-400">
              Cancel
            </button>
            <button type="submit" className="px-4 py-2 rounded-lg bg-cyan-500 text-slate-950 font-semibold text-xs hover:bg-cyan-400">
              Save Rate Card
            </button>
          </div>
        </form>
      )}

      {/* Provider Filter Tabs */}
      <div className="flex items-center gap-1.5">
        {['all', 'aws', 'gcp', 'azure', 'onprem'].map((p) => (
          <button
            key={p}
            onClick={() => setProviderFilter(p)}
            className={`px-3 py-1.5 rounded-lg text-xs uppercase font-mono transition-colors ${
              providerFilter === p
                ? 'bg-cyan-500/20 text-cyan-300 border border-cyan-500/40'
                : 'bg-slate-900 text-slate-400 border border-slate-800 hover:text-slate-200'
            }`}
          >
            {p}
          </button>
        ))}
      </div>

      {/* Rate Card Table */}
      <div className="vc-card overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-left border-collapse">
            <thead>
              <tr className="border-b border-slate-800 bg-slate-900/70 text-[11px] uppercase tracking-wider text-slate-400">
                <th className="py-3 px-4">Provider</th>
                <th className="py-3 px-3">Instance Type</th>
                <th className="py-3 px-3">Region</th>
                <th className="py-3 px-3">Source</th>
                <th className="py-3 px-3 text-right">Specs</th>
                <th className="py-3 px-3">GPU</th>
                <th className="py-3 px-3 text-right">On-Demand /hr</th>
                <th className="py-3 px-3 text-right">Reserved /hr</th>
                <th className="py-3 px-3 text-right">Spot /hr</th>
                <th className="py-3 px-4 text-right">Carbon</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-800/70 text-xs vc-mono">
              {rates.map((r) => (
                <tr key={`${r.provider}-${r.region}-${r.instance_type}`} className="hover:bg-slate-800/40">
                  <td className="py-3 px-4">
                    <span className={`px-2 py-0.5 rounded border uppercase text-[10px] ${providerBadgeStyle(r.provider)}`}>
                      {r.provider}
                    </span>
                  </td>
                  <td className="py-3 px-3 font-semibold text-white">{r.instance_type}</td>
                  <td className="py-3 px-3 text-slate-400">{r.region}</td>
                  <td className="py-3 px-3">
                    <SourceBadge source={r.source || 'built-in'} />
                  </td>
                  <td className="py-3 px-3 text-right text-slate-300">
                    {r.vcpu} vCPU · {r.memory_gib} GiB
                  </td>
                  <td className="py-3 px-3 text-violet-300">{r.gpu_count > 0 ? `${r.gpu_count}x ${r.gpu_model}` : '—'}</td>
                  <td className="py-3 px-3 text-right text-white font-semibold">${r.hourly_price_usd.toFixed(4)}</td>
                  <td className="py-3 px-3 text-right text-cyan-300">
                    ${(r.provider === 'onprem' ? r.hourly_price_usd : r.hourly_price_usd * resMult).toFixed(4)}
                  </td>
                  <td className="py-3 px-3 text-right text-emerald-300">
                    ${(r.provider === 'onprem' ? r.hourly_price_usd : r.hourly_price_usd * spotMult).toFixed(4)}
                  </td>
                  <td className="py-3 px-4 text-right text-slate-300">{r.carbon_g_per_kwh.toFixed(0)} g/kWh</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </div>
    </div>
  );
}

function SourceBadge({ source }: { source: string }) {
  if (source === 'live-api') {
    return (
      <span className="px-1.5 py-0.5 rounded text-[10px] bg-emerald-500/15 text-emerald-300 border border-emerald-500/30">
        live-api
      </span>
    );
  }
  if (source === 'custom') {
    return (
      <span className="px-1.5 py-0.5 rounded text-[10px] bg-cyan-500/15 text-cyan-300 border border-cyan-500/30">
        custom
      </span>
    );
  }
  return <span className="px-1.5 py-0.5 rounded text-[10px] bg-slate-800 text-slate-400">built-in</span>;
}

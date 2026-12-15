'use client';

import React, { useEffect, useRef, useState } from 'react';
import Link from 'next/link';
import { usePathname } from 'next/navigation';
import {
  Activity,
  AlertTriangle,
  Calendar,
  ChevronDown,
  Clock,
  Cpu,
  Download,
  Gauge,
  Layers,
  RefreshCw,
  Server,
  SlidersHorizontal,
  Tag,
  Zap,
} from 'lucide-react';
import { useFilters } from './FilterContext';
import { fmtRefreshInterval, fmtWindowBadge } from '@/lib/format';

const NAV_ITEMS = [
  { href: '/', label: 'Overview', icon: Gauge },
  { href: '/allocations', label: 'Cost Allocations', icon: Layers },
  { href: '/clusters', label: 'Clusters & Nodes', icon: Server },
  { href: '/gpu', label: 'GPU & AI FinOps', icon: Cpu },
  { href: '/rightsizing', label: 'Rightsizing', icon: SlidersHorizontal },
  { href: '/anomalies', label: 'Anomalies', icon: AlertTriangle },
  { href: '/pricing', label: 'Cloud Pricing', icon: Tag },
];

const PRESET_WINDOWS = ['1h', '6h', '24h', '7d', '30d'];

const REFRESH_PRESETS = [
  { label: 'Off', sec: 0 },
  { label: '15s', sec: 15 },
  { label: '30s', sec: 30 },
  { label: '1m', sec: 60 },
  { label: '5m', sec: 300 },
  { label: '15m', sec: 900 },
  { label: '30m', sec: 1800 },
  { label: '1h', sec: 3600 },
];

function toDateTimeLocalValue(d: Date): string {
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function AppShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const {
    window: win,
    setWindow,
    cluster,
    setCluster,
    clusters,
    triggerRefresh,
    refreshIntervalSec,
    setRefreshIntervalSec,
  } = useFilters();

  const healthyCount = clusters.filter((c) => c.status === 'healthy').length;
  const isCustomWindow = !PRESET_WINDOWS.includes(win);

  // Custom period popover state
  const [periodOpen, setPeriodOpen] = useState(false);
  const [relAmount, setRelAmount] = useState('48');
  const [relUnit, setRelUnit] = useState<'m' | 'h' | 'd'>('h');
  const [startLocal, setStartLocal] = useState(() => toDateTimeLocalValue(new Date(Date.now() - 24 * 3600 * 1000)));
  const [endLocal, setEndLocal] = useState(() => toDateTimeLocalValue(new Date()));
  const periodRef = useRef<HTMLDivElement | null>(null);

  // Auto-refresh popover state
  const [refreshOpen, setRefreshOpen] = useState(false);
  const [customRefreshVal, setCustomRefreshVal] = useState('10');
  const [customRefreshUnit, setCustomRefreshUnit] = useState<'s' | 'm' | 'h'>('m');
  const refreshRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    const onDocClick = (e: MouseEvent) => {
      if (periodRef.current && !periodRef.current.contains(e.target as Node)) {
        setPeriodOpen(false);
      }
      if (refreshRef.current && !refreshRef.current.contains(e.target as Node)) {
        setRefreshOpen(false);
      }
    };
    document.addEventListener('mousedown', onDocClick);
    return () => document.removeEventListener('mousedown', onDocClick);
  }, []);

  const applyRelativePeriod = (e: React.FormEvent) => {
    e.preventDefault();
    const n = parseInt(relAmount, 10);
    if (!Number.isNaN(n) && n > 0) {
      setWindow(`${n}${relUnit}`);
      setPeriodOpen(false);
    }
  };

  const applyExactRange = (e: React.FormEvent) => {
    e.preventDefault();
    const s = new Date(startLocal);
    const en = new Date(endLocal);
    if (!Number.isNaN(s.getTime()) && !Number.isNaN(en.getTime()) && en > s) {
      setWindow(`custom:${s.toISOString()},${en.toISOString()}`);
      setPeriodOpen(false);
    }
  };

  const applyCustomRefresh = (e: React.FormEvent) => {
    e.preventDefault();
    const n = parseInt(customRefreshVal, 10);
    if (Number.isNaN(n) || n <= 0) return;
    const mult = customRefreshUnit === 'h' ? 3600 : customRefreshUnit === 'm' ? 60 : 1;
    setRefreshIntervalSec(n * mult);
    setRefreshOpen(false);
  };

  return (
    <div className="min-h-screen bg-[#060911] text-slate-100 flex">
      {/* Sidebar */}
      <aside className="w-64 shrink-0 border-r border-slate-800/80 bg-[#080d18] flex flex-col justify-between sticky top-0 h-screen">
        <div>
          <div className="px-5 py-5 border-b border-slate-800/80 flex items-center gap-3">
            <div className="h-9 w-9 rounded-lg bg-gradient-to-br from-cyan-400 via-sky-500 to-violet-600 flex items-center justify-center shadow-lg shadow-cyan-500/20">
              <Zap className="h-5 w-5 text-white" strokeWidth={2.5} />
            </div>
            <div>
              <div className="font-bold tracking-tight text-base text-white flex items-center gap-1.5">
                VeloCost
                <span className="text-[10px] font-mono font-medium uppercase px-1.5 py-0.5 rounded bg-cyan-500/15 text-cyan-300 border border-cyan-500/30">
                  OLAP
                </span>
              </div>
              <div className="text-[11px] text-slate-400">Real-Time K8s FinOps</div>
            </div>
          </div>

          <nav className="p-3 space-y-1">
            {NAV_ITEMS.map((item) => {
              const Icon = item.icon;
              const active = pathname === item.href || (item.href !== '/' && pathname.startsWith(item.href));
              return (
                <Link
                  key={item.href}
                  href={item.href}
                  className={`flex items-center gap-3 px-3 py-2.5 rounded-lg text-sm font-medium transition-all ${
                    active
                      ? 'bg-cyan-500/15 text-cyan-300 border border-cyan-500/30 shadow-sm shadow-cyan-950/50'
                      : 'text-slate-400 hover:text-slate-100 hover:bg-slate-800/50 border border-transparent'
                  }`}
                >
                  <Icon className={`h-4 w-4 ${active ? 'text-cyan-400' : 'text-slate-500'}`} />
                  <span>{item.label}</span>
                </Link>
              );
            })}
          </nav>
        </div>

        <div className="p-4 border-t border-slate-800/80 space-y-3">
          <div className="rounded-lg bg-slate-900/90 border border-slate-800 p-3">
            <div className="flex items-center justify-between text-xs mb-1.5">
              <span className="text-slate-400 flex items-center gap-1.5">
                <Activity className="h-3.5 w-3.5 text-emerald-400" />
                Engine Pipeline
              </span>
              <span className="inline-flex items-center gap-1 text-emerald-400 font-mono text-[11px]">
                <span className="h-1.5 w-1.5 rounded-full bg-emerald-400 animate-pulse" />
                LIVE
              </span>
            </div>
            <div className="text-[11px] text-slate-400 vc-mono">
              {healthyCount}/{clusters.length || 0} clusters streaming via gRPC
            </div>
            <div className="text-[10px] text-slate-500 mt-1">ClickHouse OLAP · Zero PromQL</div>
          </div>
        </div>
      </aside>

      {/* Main Column */}
      <div className="flex-1 min-w-0 flex flex-col">
        {/* Global Toolbar */}
        <header className="sticky top-0 z-30 min-h-16 py-2 border-b border-slate-800/80 bg-[#060911]/90 backdrop-blur-md px-6 flex items-center justify-between gap-4 flex-wrap">
          <div className="flex items-center gap-3 flex-wrap">
            {/* Cluster Selector */}
            <div className="flex items-center gap-2">
              <span className="text-xs text-slate-400 uppercase tracking-wider font-medium">Cluster</span>
              <select
                value={cluster}
                onChange={(e) => setCluster(e.target.value)}
                className="bg-slate-900 border border-slate-700/80 rounded-lg px-3 py-1.5 text-xs text-slate-100 focus:outline-none focus:border-cyan-500"
              >
                <option value="all">All Clusters ({clusters.length})</option>
                {clusters.map((c) => (
                  <option key={c.cluster_id} value={c.cluster_id}>
                    {c.display_name} ({c.provider.toUpperCase()})
                  </option>
                ))}
              </select>
            </div>

            {/* Time Window Selector + Custom Period Popover */}
            <div className="relative" ref={periodRef}>
              <div className="flex items-center bg-slate-900 border border-slate-800 rounded-lg p-0.5">
                {PRESET_WINDOWS.map((w) => (
                  <button
                    key={w}
                    onClick={() => {
                      setWindow(w);
                      setPeriodOpen(false);
                    }}
                    className={`px-2.5 py-1 rounded-md text-xs font-mono transition-colors ${
                      win === w ? 'bg-cyan-500/20 text-cyan-300 font-semibold' : 'text-slate-400 hover:text-slate-200'
                    }`}
                  >
                    {w}
                  </button>
                ))}
                <button
                  onClick={() => setPeriodOpen((o) => !o)}
                  className={`px-2.5 py-1 rounded-md text-xs font-mono inline-flex items-center gap-1 transition-colors ${
                    isCustomWindow || periodOpen
                      ? 'bg-cyan-500/20 text-cyan-300 font-semibold'
                      : 'text-slate-400 hover:text-slate-200'
                  }`}
                >
                  <Calendar className="h-3 w-3" />
                  <span>{isCustomWindow ? fmtWindowBadge(win) : 'Custom'}</span>
                  <ChevronDown className="h-3 w-3" />
                </button>
              </div>

              {periodOpen && (
                <div className="absolute left-0 mt-2 w-80 rounded-xl border border-slate-700/90 bg-[#0b111e] shadow-2xl shadow-black/60 p-4 z-50 space-y-4">
                  {/* Exact Date/Time Range */}
                  <form onSubmit={applyExactRange} className="space-y-2.5">
                    <div className="text-[11px] font-semibold uppercase tracking-wider text-cyan-400">
                      Exact Date &amp; Time Range
                    </div>
                    <div className="space-y-2 text-xs">
                      <label className="block">
                        <span className="text-slate-400 text-[11px]">From</span>
                        <input
                          type="datetime-local"
                          value={startLocal}
                          onChange={(e) => setStartLocal(e.target.value)}
                          className="mt-0.5 w-full bg-slate-900 border border-slate-700 rounded-lg px-2.5 py-1.5 text-slate-100 font-mono text-xs"
                        />
                      </label>
                      <label className="block">
                        <span className="text-slate-400 text-[11px]">To</span>
                        <input
                          type="datetime-local"
                          value={endLocal}
                          onChange={(e) => setEndLocal(e.target.value)}
                          className="mt-0.5 w-full bg-slate-900 border border-slate-700 rounded-lg px-2.5 py-1.5 text-slate-100 font-mono text-xs"
                        />
                      </label>
                    </div>
                    <button
                      type="submit"
                      className="w-full py-1.5 rounded-lg bg-cyan-500 text-slate-950 font-semibold text-xs hover:bg-cyan-400 transition-colors"
                    >
                      Apply Date Range
                    </button>
                  </form>

                  <div className="border-t border-slate-800 pt-3">
                    <form onSubmit={applyRelativePeriod} className="space-y-2">
                      <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-400">
                        Custom Relative Lookback
                      </div>
                      <div className="flex items-center gap-2">
                        <input
                          type="number"
                          min={1}
                          max={365}
                          value={relAmount}
                          onChange={(e) => setRelAmount(e.target.value)}
                          className="w-20 bg-slate-900 border border-slate-700 rounded-lg px-2.5 py-1.5 text-xs font-mono text-slate-100"
                        />
                        <select
                          value={relUnit}
                          onChange={(e) => setRelUnit(e.target.value as 'm' | 'h' | 'd')}
                          className="flex-1 bg-slate-900 border border-slate-700 rounded-lg px-2.5 py-1.5 text-xs text-slate-100"
                        >
                          <option value="m">Minutes</option>
                          <option value="h">Hours</option>
                          <option value="d">Days</option>
                        </select>
                        <button
                          type="submit"
                          className="px-3 py-1.5 rounded-lg bg-slate-800 hover:bg-cyan-500/20 border border-slate-700 hover:border-cyan-500/40 text-xs text-cyan-300 font-medium"
                        >
                          Apply
                        </button>
                      </div>
                    </form>
                  </div>
                </div>
              )}
            </div>
          </div>

          <div className="flex items-center gap-2.5">
            {/* Configurable Auto-Refresh Picker */}
            <div className="relative" ref={refreshRef}>
              <button
                onClick={() => setRefreshOpen((o) => !o)}
                className={`px-2.5 py-1.5 rounded-lg text-xs border flex items-center gap-1.5 transition-colors font-mono ${
                  refreshIntervalSec > 0
                    ? 'border-emerald-500/30 bg-emerald-500/10 text-emerald-300'
                    : 'border-slate-700 bg-slate-900 text-slate-400'
                }`}
                title="Configure auto-refresh interval"
              >
                <span
                  className={`h-1.5 w-1.5 rounded-full ${
                    refreshIntervalSec > 0 ? 'bg-emerald-400 animate-pulse' : 'bg-slate-500'
                  }`}
                />
                <span>Auto: {fmtRefreshInterval(refreshIntervalSec)}</span>
                <ChevronDown className="h-3 w-3 opacity-70" />
              </button>

              {refreshOpen && (
                <div className="absolute right-0 mt-2 w-64 rounded-xl border border-slate-700/90 bg-[#0b111e] shadow-2xl shadow-black/60 p-3.5 z-50 space-y-3">
                  <div className="text-[11px] font-semibold uppercase tracking-wider text-slate-400 flex items-center gap-1.5">
                    <Clock className="h-3 w-3 text-cyan-400" />
                    Auto-Refresh Interval
                  </div>

                  <div className="grid grid-cols-4 gap-1.5">
                    {REFRESH_PRESETS.map((p) => (
                      <button
                        key={p.label}
                        onClick={() => {
                          setRefreshIntervalSec(p.sec);
                          setRefreshOpen(false);
                        }}
                        className={`py-1.5 rounded-md text-xs font-mono border transition-colors ${
                          refreshIntervalSec === p.sec
                            ? 'bg-emerald-500/20 border-emerald-500/40 text-emerald-300 font-semibold'
                            : 'bg-slate-900 border-slate-800 text-slate-300 hover:border-slate-600'
                        }`}
                      >
                        {p.label}
                      </button>
                    ))}
                  </div>

                  <form onSubmit={applyCustomRefresh} className="pt-2 border-t border-slate-800 space-y-2">
                    <div className="text-[11px] text-slate-400">Custom interval (min 5s)</div>
                    <div className="flex items-center gap-1.5">
                      <input
                        type="number"
                        min={1}
                        max={1440}
                        value={customRefreshVal}
                        onChange={(e) => setCustomRefreshVal(e.target.value)}
                        className="w-16 bg-slate-900 border border-slate-700 rounded-lg px-2 py-1 text-xs font-mono text-slate-100"
                      />
                      <select
                        value={customRefreshUnit}
                        onChange={(e) => setCustomRefreshUnit(e.target.value as 's' | 'm' | 'h')}
                        className="flex-1 bg-slate-900 border border-slate-700 rounded-lg px-2 py-1 text-xs text-slate-100"
                      >
                        <option value="s">sec</option>
                        <option value="m">min</option>
                        <option value="h">hour</option>
                      </select>
                      <button
                        type="submit"
                        className="px-2.5 py-1 rounded-lg bg-cyan-500 text-slate-950 font-semibold text-xs hover:bg-cyan-400"
                      >
                        Set
                      </button>
                    </div>
                  </form>
                </div>
              )}
            </div>

            <button
              onClick={triggerRefresh}
              className="p-2 rounded-lg border border-slate-700/80 bg-slate-900 text-slate-300 hover:text-white hover:border-cyan-500/50 transition-colors"
              title="Refresh now"
            >
              <RefreshCw className="h-3.5 w-3.5" />
            </button>

            <a
              href={`/api/v1/export/focus?window=${encodeURIComponent(win)}`}
              className="px-3 py-1.5 rounded-lg border border-slate-700/80 bg-slate-900 hover:border-cyan-500/50 text-xs text-slate-200 flex items-center gap-1.5 transition-colors"
            >
              <Download className="h-3.5 w-3.5 text-cyan-400" />
              FOCUS 1.0 CSV
            </a>
          </div>
        </header>

        <main className="flex-1 p-6 max-w-[1680px] w-full mx-auto">{children}</main>
      </div>
    </div>
  );
}

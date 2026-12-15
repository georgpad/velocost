export function fmtUSD(val: number | undefined | null, decimals = 2): string {
  const n = Number(val ?? 0);
  if (!Number.isFinite(n)) return '$0.00';
  if (Math.abs(n) >= 1_000_000) {
    return `$${(n / 1_000_000).toFixed(2)}M`;
  }
  if (Math.abs(n) >= 10_000) {
    return `$${n.toLocaleString('en-US', { maximumFractionDigits: 0 })}`;
  }
  return `$${n.toLocaleString('en-US', {
    minimumFractionDigits: decimals,
    maximumFractionDigits: decimals,
  })}`;
}

export function fmtPct(val: number | undefined | null, decimals = 1): string {
  const n = Number(val ?? 0);
  if (!Number.isFinite(n)) return '0%';
  return `${n.toFixed(decimals)}%`;
}

export function fmtCores(val: number | undefined | null): string {
  const n = Number(val ?? 0);
  if (n < 1) return `${Math.round(n * 1000)}m`;
  return `${n.toFixed(2)}c`;
}

export function fmtGiB(val: number | undefined | null): string {
  const n = Number(val ?? 0);
  if (n >= 1024) return `${(n / 1024).toFixed(2)} TiB`;
  return `${n.toFixed(1)} GiB`;
}

export function fmtTimeLabel(iso: string, window: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  const w = window.toLowerCase();
  const isLong = w.endsWith('d') || w.startsWith('custom:');
  if (isLong) {
    return d.toLocaleDateString('en-US', { month: 'short', day: 'numeric', hour: '2-digit', hour12: false });
  }
  return d.toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit', hour12: false });
}

export function fmtRefreshInterval(sec: number): string {
  if (!sec || sec <= 0) return 'Off';
  if (sec < 60) return `${sec}s`;
  if (sec % 3600 === 0) return `${sec / 3600}h`;
  if (sec % 60 === 0) return `${sec / 60}m`;
  const m = Math.floor(sec / 60);
  const s = sec % 60;
  return `${m}m ${s}s`;
}

export function fmtWindowBadge(w: string): string {
  if (!w.startsWith('custom:')) return w;
  const parts = w.slice(7).split(',');
  if (parts.length !== 2) return 'Custom';
  const s = new Date(parts[0]);
  const e = new Date(parts[1]);
  if (Number.isNaN(s.getTime()) || Number.isNaN(e.getTime())) return 'Custom';
  const fmt = (d: Date) =>
    d.toLocaleDateString('en-US', { month: 'short', day: 'numeric' }) +
    ' ' +
    d.toLocaleTimeString('en-US', { hour: '2-digit', minute: '2-digit', hour12: false });
  return `${fmt(s)} – ${fmt(e)}`;
}

export function providerBadgeStyle(provider: string): string {
  switch (provider.toLowerCase()) {
    case 'aws':
      return 'bg-amber-500/15 text-amber-300 border-amber-500/30';
    case 'gcp':
      return 'bg-sky-500/15 text-sky-300 border-sky-500/30';
    case 'azure':
      return 'bg-blue-500/15 text-blue-300 border-blue-500/30';
    default:
      return 'bg-violet-500/15 text-violet-300 border-violet-500/30';
  }
}

export function capacityBadgeStyle(cap: string): string {
  switch (cap.toLowerCase()) {
    case 'spot':
    case 'preemptible':
    case 'autopilot-spot':
      return 'bg-emerald-500/15 text-emerald-300 border-emerald-500/30';
    case 'autopilot':
      return 'bg-sky-500/15 text-sky-300 border-sky-500/30';
    case 'reserved':
      return 'bg-cyan-500/15 text-cyan-300 border-cyan-500/30';
    case 'owned':
      return 'bg-violet-500/15 text-violet-300 border-violet-500/30';
    default:
      return 'bg-slate-700/40 text-slate-300 border-slate-600/40';
  }
}

export function efficiencyColor(pct: number): string {
  if (pct >= 70) return 'text-emerald-400';
  if (pct >= 45) return 'text-amber-400';
  return 'text-rose-400';
}

export function efficiencyBarColor(pct: number): string {
  if (pct >= 70) return 'bg-emerald-500';
  if (pct >= 45) return 'bg-amber-500';
  return 'bg-rose-500';
}

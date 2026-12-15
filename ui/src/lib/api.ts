import type {
  AllocationsResponse,
  AnomalyRecord,
  ClusterDetailResponse,
  ClusterSummary,
  GPUAnalyticsResponse,
  InstanceRate,
  NodeDetail,
  OverviewResponse,
  PricingResponse,
  RightsizingResponse,
} from './types';

async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    ...init,
    cache: 'no-store',
  });
  if (!res.ok) {
    const text = await res.text().catch(() => res.statusText);
    throw new Error(`API ${res.status}: ${text}`);
  }
  return res.json() as Promise<T>;
}

export const api = {
  overview: (window: string, cluster: string) =>
    apiFetch<OverviewResponse>(`/api/v1/overview?window=${encodeURIComponent(window)}&cluster=${encodeURIComponent(cluster)}`),

  clusters: (window: string) =>
    apiFetch<{ clusters: ClusterSummary[] }>(`/api/v1/clusters?window=${encodeURIComponent(window)}`),

  clusterDetails: (id: string, window: string) =>
    apiFetch<ClusterDetailResponse>(`/api/v1/clusters/${encodeURIComponent(id)}/details?window=${encodeURIComponent(window)}`),

  allocations: (params: { window: string; aggregate: string; cluster: string; namespace?: string; search?: string }) => {
    const q = new URLSearchParams({
      window: params.window,
      aggregate: params.aggregate,
      cluster: params.cluster,
    });
    if (params.namespace) q.set('namespace', params.namespace);
    if (params.search) q.set('search', params.search);
    return apiFetch<AllocationsResponse>(`/api/v1/allocations?${q.toString()}`);
  },

  nodes: (window: string, cluster: string) =>
    apiFetch<{ nodes: NodeDetail[] }>(`/api/v1/nodes?window=${encodeURIComponent(window)}&cluster=${encodeURIComponent(cluster)}`),

  gpu: (window: string, cluster: string) =>
    apiFetch<GPUAnalyticsResponse>(`/api/v1/gpu?window=${encodeURIComponent(window)}&cluster=${encodeURIComponent(cluster)}`),

  rightsizing: (window: string, cluster: string, profile: string) =>
    apiFetch<RightsizingResponse>(
      `/api/v1/rightsizing?window=${encodeURIComponent(window)}&cluster=${encodeURIComponent(cluster)}&profile=${encodeURIComponent(profile)}`
    ),

  anomalies: (window = '7d') =>
    apiFetch<{ anomalies: AnomalyRecord[] }>(`/api/v1/anomalies?window=${encodeURIComponent(window)}`),

  ackAnomaly: (id: string) =>
    apiFetch<{ ok: boolean }>(`/api/v1/anomalies/${encodeURIComponent(id)}/ack`, { method: 'POST' }),

  pricing: () => apiFetch<PricingResponse>(`/api/v1/pricing`),

  upsertPricing: (rate: Partial<InstanceRate>) =>
    apiFetch<{ ok: boolean; rate: InstanceRate; persisted?: boolean }>(`/api/v1/pricing`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(rate),
    }),

  syncPricing: () =>
    apiFetch<{ ok: boolean; sync_status: PricingResponse['sync_status'] }>(`/api/v1/pricing/sync`, {
      method: 'POST',
    }),
};

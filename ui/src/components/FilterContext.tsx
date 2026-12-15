'use client';

import React, { createContext, useCallback, useContext, useEffect, useState } from 'react';
import { api } from '@/lib/api';
import type { ClusterSummary } from '@/lib/types';

export type TimeWindow = string;

interface FilterContextValue {
  window: TimeWindow;
  setWindow: (w: TimeWindow) => void;
  cluster: string;
  setCluster: (c: string) => void;
  clusters: ClusterSummary[];
  refreshTick: number;
  triggerRefresh: () => void;
  refreshIntervalSec: number; // 0 = Off
  setRefreshIntervalSec: (sec: number) => void;
}

const FilterContext = createContext<FilterContextValue | null>(null);

const STORAGE_REFRESH_KEY = 'velocost_refresh_sec';

export function FilterProvider({ children }: { children: React.ReactNode }) {
  const [windowVal, setWindowVal] = useState<TimeWindow>('24h');
  const [cluster, setCluster] = useState<string>('all');
  const [clusters, setClusters] = useState<ClusterSummary[]>([]);
  const [refreshTick, setRefreshTick] = useState(0);
  const [refreshIntervalSec, setRefreshIntervalSecState] = useState<number>(30);

  useEffect(() => {
    try {
      const saved = localStorage.getItem(STORAGE_REFRESH_KEY);
      if (saved !== null) {
        const parsed = parseInt(saved, 10);
        if (!Number.isNaN(parsed) && parsed >= 0) {
          setRefreshIntervalSecState(parsed);
        }
      }
    } catch {
      // ignore storage errors
    }
  }, []);

  const setRefreshIntervalSec = useCallback((sec: number) => {
    const clean = Number.isFinite(sec) && sec > 0 ? Math.max(5, Math.round(sec)) : 0;
    setRefreshIntervalSecState(clean);
    try {
      localStorage.setItem(STORAGE_REFRESH_KEY, String(clean));
    } catch {
      // ignore
    }
  }, []);

  const triggerRefresh = useCallback(() => {
    setRefreshTick((t) => t + 1);
  }, []);

  useEffect(() => {
    let active = true;
    api
      .clusters(windowVal)
      .then((res) => {
        if (active) setClusters(res.clusters || []);
      })
      .catch(() => {});
    return () => {
      active = false;
    };
  }, [windowVal, refreshTick]);

  useEffect(() => {
    if (refreshIntervalSec <= 0) return;
    const id = setInterval(() => {
      setRefreshTick((t) => t + 1);
    }, refreshIntervalSec * 1000);
    return () => clearInterval(id);
  }, [refreshIntervalSec]);

  return (
    <FilterContext.Provider
      value={{
        window: windowVal,
        setWindow: setWindowVal,
        cluster,
        setCluster,
        clusters,
        refreshTick,
        triggerRefresh,
        refreshIntervalSec,
        setRefreshIntervalSec,
      }}
    >
      {children}
    </FilterContext.Provider>
  );
}

export function useFilters(): FilterContextValue {
  const ctx = useContext(FilterContext);
  if (!ctx) {
    throw new Error('useFilters must be used inside FilterProvider');
  }
  return ctx;
}

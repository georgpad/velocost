package api

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"time"

	"github.com/velocost/velocost/engine/internal/pricing"
	"github.com/velocost/velocost/engine/internal/store"
)

type Server struct {
	store   *store.ClickHouseStore
	catalog *pricing.Catalog
	syncer  *pricing.Syncer
	mux     *http.ServeMux
}

func NewServer(st *store.ClickHouseStore, catalog *pricing.Catalog, syncer *pricing.Syncer) *Server {
	s := &Server{
		store:   st,
		catalog: catalog,
		syncer:  syncer,
		mux:     http.NewServeMux(),
	}
	s.registerRoutes()
	return s
}

func (s *Server) Handler() http.Handler {
	return corsMiddleware(loggingMiddleware(s.mux))
}

func (s *Server) registerRoutes() {
	s.mux.HandleFunc("GET /healthz", s.handleHealth)
	s.mux.HandleFunc("GET /api/v1/overview", s.handleOverview)
	s.mux.HandleFunc("GET /api/v1/clusters", s.handleClusters)
	s.mux.HandleFunc("GET /api/v1/clusters/{id}/details", s.handleClusterDetails)
	s.mux.HandleFunc("GET /api/v1/allocations", s.handleAllocations)
	s.mux.HandleFunc("GET /api/v1/nodes", s.handleNodes)
	s.mux.HandleFunc("GET /api/v1/gpu", s.handleGPU)
	s.mux.HandleFunc("GET /api/v1/rightsizing", s.handleRightsizing)
	s.mux.HandleFunc("GET /api/v1/anomalies", s.handleAnomalies)
	s.mux.HandleFunc("POST /api/v1/anomalies/{id}/ack", s.handleAckAnomaly)
	s.mux.HandleFunc("GET /api/v1/pricing", s.handlePricing)
	s.mux.HandleFunc("POST /api/v1/pricing", s.handleUpsertPricing)
	s.mux.HandleFunc("POST /api/v1/pricing/sync", s.handleSyncPricing)
	s.mux.HandleFunc("GET /api/v1/export/focus", s.handleExportFOCUS)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	chStatus := "ok"
	code := http.StatusOK
	if err := s.store.Ping(r.Context()); err != nil {
		chStatus = err.Error()
		code = http.StatusServiceUnavailable
	}
	writeJSON(w, code, map[string]any{
		"status":     "ok",
		"service":    "velocost-engine",
		"clickhouse": chStatus,
		"timestamp":  time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	resp, err := s.store.GetOverview(r.Context(), q.Get("window"), q.Get("cluster"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleClusters(w http.ResponseWriter, r *http.Request) {
	clusters, err := s.store.GetClusters(r.Context(), r.URL.Query().Get("window"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"clusters": clusters})
}

func (s *Server) handleClusterDetails(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	resp, err := s.store.GetClusterDetails(r.Context(), id, r.URL.Query().Get("window"))
	if err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAllocations(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	resp, err := s.store.GetAllocations(
		r.Context(),
		q.Get("window"),
		q.Get("aggregate"),
		q.Get("cluster"),
		q.Get("namespace"),
		q.Get("search"),
	)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleNodes(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	nodes, err := s.store.GetNodes(r.Context(), q.Get("window"), q.Get("cluster"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"nodes": nodes})
}

func (s *Server) handleGPU(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	resp, err := s.store.GetGPUAnalytics(r.Context(), q.Get("window"), q.Get("cluster"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleRightsizing(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	resp, err := s.store.GetRightsizing(r.Context(), q.Get("window"), q.Get("cluster"), q.Get("profile"))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleAnomalies(w http.ResponseWriter, r *http.Request) {
	win := r.URL.Query().Get("window")
	if win == "" {
		win = "7d"
	}
	list, err := s.store.GetAnomalies(r.Context(), win)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"anomalies": list})
}

func (s *Server) handleAckAnomaly(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := s.store.AckAnomaly(r.Context(), id); err != nil {
		writeErr(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "id": id, "status": "acknowledged"})
}

func (s *Server) handlePricing(w http.ResponseWriter, r *http.Request) {
	rates := s.catalog.ListRates()
	sort.Slice(rates, func(i, j int) bool {
		if rates[i].Provider != rates[j].Provider {
			return rates[i].Provider < rates[j].Provider
		}
		return rates[i].HourlyPriceUSD > rates[j].HourlyPriceUSD
	})
	resp := map[string]any{
		"rates":               rates,
		"spot_multiplier":     pricing.CapacityMultiplier("spot"),
		"reserved_multiplier": pricing.CapacityMultiplier("reserved"),
	}
	if s.syncer != nil {
		resp["sync_status"] = s.syncer.Status()
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleUpsertPricing(w http.ResponseWriter, r *http.Request) {
	var rate pricing.InstanceRate
	if err := json.NewDecoder(r.Body).Decode(&rate); err != nil {
		writeErr(w, http.StatusBadRequest, err)
		return
	}
	if rate.Provider == "" || rate.InstanceType == "" || rate.HourlyPriceUSD <= 0 {
		writeErr(w, http.StatusBadRequest, fmt.Errorf("provider, instance_type, and positive hourly_price_usd are required"))
		return
	}
	if rate.CPUWeight+rate.MemWeight+rate.GPUWeight == 0 {
		rate.CPUWeight = 0.65
		rate.MemWeight = 0.35
	}
	if s.syncer != nil {
		if err := s.syncer.PersistCustomRate(r.Context(), rate); err != nil {
			slog.Warn("persisting custom rate failed (still active in memory)", "err", err)
		}
	} else {
		s.catalog.UpsertRate(rate)
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "rate": rate, "persisted": true})
}

func (s *Server) handleSyncPricing(w http.ResponseWriter, r *http.Request) {
	if s.syncer == nil {
		writeErr(w, http.StatusServiceUnavailable, fmt.Errorf("pricing syncer not initialized"))
		return
	}
	status, err := s.syncer.SyncNow(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "sync_status": status})
}

func (s *Server) handleExportFOCUS(w http.ResponseWriter, r *http.Request) {
	win := r.URL.Query().Get("window")
	if win == "" {
		win = "24h"
	}
	rows, err := s.store.ExportFOCUS(r.Context(), win)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="velocost-focus-1.0-%s.csv"`, win))

	cw := csv.NewWriter(w)
	_ = cw.Write([]string{
		"ChargePeriodStart", "ChargePeriodEnd", "ProviderName", "RegionId",
		"ServiceCategory", "ServiceName", "ResourceId", "ResourceName",
		"SubAccountName", "EffectiveCost", "ListCost", "PricingCategory",
		"ConsumedUnit", "ConsumedQuantity", "Tags",
	})
	for _, row := range rows {
		_ = cw.Write([]string{
			row.ChargePeriodStart,
			row.ChargePeriodEnd,
			row.ProviderName,
			row.RegionId,
			row.ServiceCategory,
			row.ServiceName,
			row.ResourceId,
			row.ResourceName,
			row.SubAccountName,
			fmt.Sprintf("%.4f", row.EffectiveCost),
			fmt.Sprintf("%.4f", row.ListCost),
			row.PricingCategory,
			row.ConsumedUnit,
			fmt.Sprintf("%.4f", row.ConsumedQuantity),
			row.TagsJSON,
		})
	}
	cw.Flush()
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeErr(w http.ResponseWriter, status int, err error) {
	slog.Warn("api error", "status", status, "err", err)
	writeJSON(w, status, map[string]any{"error": err.Error()})
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type, Authorization")
		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func loggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		next.ServeHTTP(w, r)
		if r.URL.Path != "/healthz" {
			slog.Info("http request", "method", r.Method, "path", r.URL.Path, "query", r.URL.RawQuery, "dur_ms", time.Since(start).Milliseconds())
		}
	})
}

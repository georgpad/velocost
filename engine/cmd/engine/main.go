package main

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"

	telemetryv1 "github.com/velocost/velocost/engine/gen/telemetry/v1"
	"github.com/velocost/velocost/engine/internal/allocation"
	"github.com/velocost/velocost/engine/internal/api"
	"github.com/velocost/velocost/engine/internal/config"
	"github.com/velocost/velocost/engine/internal/ingest"
	"github.com/velocost/velocost/engine/internal/pricing"
	"github.com/velocost/velocost/engine/internal/store"
	"github.com/velocost/velocost/engine/migrations"
)

// chPricingAdapter bridges store.ClickHouseStore and pricing.Persister without import cycles.
type chPricingAdapter struct {
	st *store.ClickHouseStore
}

func (a *chPricingAdapter) SaveRates(ctx context.Context, rates []pricing.InstanceRate) error {
	rows := make([]store.PersistedPricingRate, 0, len(rates))
	for _, r := range rates {
		ts := time.Now().UTC()
		if r.UpdatedAt != "" {
			if parsed, err := time.Parse(time.RFC3339, r.UpdatedAt); err == nil {
				ts = parsed
			}
		}
		rows = append(rows, store.PersistedPricingRate{
			Provider:       r.Provider,
			Region:         r.Region,
			InstanceType:   r.InstanceType,
			CapacityType:   r.CapacityType,
			VCPU:           r.VCPU,
			MemoryGiB:      r.MemoryGiB,
			GPUCount:       r.GPUCount,
			GPUModel:       r.GPUModel,
			HourlyPriceUSD: r.HourlyPriceUSD,
			CPUWeight:      r.CPUWeight,
			MemWeight:      r.MemWeight,
			GPUWeight:      r.GPUWeight,
			CarbonGPerKWh:  r.CarbonGPerKWh,
			Source:         r.Source,
			UpdatedAt:      ts,
		})
	}
	return a.st.SavePricingRates(ctx, rows)
}

func (a *chPricingAdapter) LoadRates(ctx context.Context) ([]pricing.InstanceRate, error) {
	rows, err := a.st.LoadPricingRates(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]pricing.InstanceRate, 0, len(rows))
	for _, r := range rows {
		out = append(out, pricing.InstanceRate{
			Provider:       r.Provider,
			Region:         r.Region,
			InstanceType:   r.InstanceType,
			CapacityType:   r.CapacityType,
			VCPU:           r.VCPU,
			MemoryGiB:      r.MemoryGiB,
			GPUCount:       r.GPUCount,
			GPUModel:       r.GPUModel,
			HourlyPriceUSD: r.HourlyPriceUSD,
			CPUWeight:      r.CPUWeight,
			MemWeight:      r.MemWeight,
			GPUWeight:      r.GPUWeight,
			CarbonGPerKWh:  r.CarbonGPerKWh,
			Source:         r.Source,
			UpdatedAt:      r.UpdatedAt.UTC().Format(time.RFC3339),
		})
	}
	return out, nil
}

func (a *chPricingAdapter) ActiveProviderRegions(ctx context.Context) ([]pricing.ProviderRegionPair, error) {
	prs, err := a.st.ListClusterRegions(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]pricing.ProviderRegionPair, 0, len(prs))
	for _, pr := range prs {
		out = append(out, pricing.ProviderRegionPair{Provider: pr.Provider, Region: pr.Region})
	}
	return out, nil
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg := config.Load()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	slog.Info("starting velocost central finops engine",
		"http_addr", cfg.HTTPAddr,
		"grpc_addr", cfg.GRPCAddr,
		"clickhouse_addr", cfg.ClickHouseAddr,
		"pricing_sync_enabled", cfg.PricingSyncEnabled,
		"pricing_sync_hours", cfg.PricingSyncHours,
	)

	chStore, err := store.NewClickHouseStore(
		ctx,
		cfg.ClickHouseAddr,
		cfg.ClickHouseDB,
		cfg.ClickHouseUser,
		cfg.ClickHousePass,
		migrations.InitSQL,
	)
	if err != nil {
		slog.Error("clickhouse init failed", "err", err)
		os.Exit(1)
	}
	defer chStore.Close()
	slog.Info("connected to ClickHouse and applied migrations")

	catalog := pricing.NewCatalog()
	pricingSyncer := pricing.NewSyncer(
		catalog,
		&chPricingAdapter{st: chStore},
		cfg.PricingSyncEnabled,
		cfg.PricingSyncHours,
		cfg.GCPBillingAPIKey,
	)
	// 1. Restore any persisted live/custom pricing rates from ClickHouse (survives pod restarts)
	pricingSyncer.RestoreFromStore(ctx)

	// 2. Apply any declarative custom pricing file mounted via Helm ConfigMap
	if cfg.CustomPricingFile != "" {
		n, err := catalog.LoadCustomFile(cfg.CustomPricingFile)
		if err != nil {
			slog.Warn("failed loading custom pricing file", "path", cfg.CustomPricingFile, "err", err)
		} else {
			slog.Info("loaded custom pricing overrides", "path", cfg.CustomPricingFile, "count", n)
		}
	}

	// 3. Start instant-on-deploy + monthly recurring live cloud pricing sync
	pricingSyncer.Start(ctx)

	allocEngine := allocation.NewEngine(catalog)

	// Start periodic anomaly detector
	go func() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(12 * time.Second):
		}
		_ = chStore.DetectAnomalies(ctx)

		ticker := time.NewTicker(time.Duration(cfg.AnomalyCheckSec) * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				if err := chStore.DetectAnomalies(ctx); err != nil {
					slog.Warn("anomaly detection error", "err", err)
				}
			}
		}
	}()

	// Start gRPC Telemetry Ingestion server
	var grpcOpts []grpc.ServerOption
	grpcOpts = append(grpcOpts, grpc.MaxRecvMsgSize(32*1024*1024))
	if cfg.TLSCertFile != "" && cfg.TLSKeyFile != "" {
		creds, err := credentials.NewServerTLSFromFile(cfg.TLSCertFile, cfg.TLSKeyFile)
		if err != nil {
			slog.Error("failed loading gRPC TLS credentials", "err", err)
			os.Exit(1)
		}
		grpcOpts = append(grpcOpts, grpc.Creds(creds))
		slog.Info("gRPC TLS enabled", "cert", cfg.TLSCertFile)
	}

	grpcServer := grpc.NewServer(grpcOpts...)
	telemetryv1.RegisterTelemetryServiceServer(grpcServer, ingest.NewServer(allocEngine, chStore))

	grpcLis, err := net.Listen("tcp", cfg.GRPCAddr)
	if err != nil {
		slog.Error("failed to listen on gRPC addr", "addr", cfg.GRPCAddr, "err", err)
		os.Exit(1)
	}
	go func() {
		slog.Info("gRPC ingestion server listening", "addr", cfg.GRPCAddr)
		if err := grpcServer.Serve(grpcLis); err != nil {
			slog.Error("gRPC server stopped", "err", err)
		}
	}()

	// Start REST API server
	apiServer := api.NewServer(chStore, catalog, pricingSyncer)
	httpSrv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           apiServer.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		slog.Info("REST API server listening", "addr", cfg.HTTPAddr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("HTTP server error", "err", err)
		}
	}()

	<-ctx.Done()
	slog.Info("shutting down velocost engine")

	shutCtx, shutCancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer shutCancel()
	_ = httpSrv.Shutdown(shutCtx)
	grpcServer.GracefulStop()
}

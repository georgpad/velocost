package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/velocost/velocost/agent/internal/collector"
	"github.com/velocost/velocost/agent/internal/config"
	"github.com/velocost/velocost/agent/internal/sender"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	cfg := config.Load()
	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	slog.Info("starting velocost cluster agent",
		"version", collector.AgentVersion,
		"mode", cfg.Mode,
		"engine_grpc", cfg.EngineAddr,
		"interval_sec", cfg.IntervalSec,
	)

	grpcSender, err := sender.NewGRPCSender(cfg.EngineAddr, cfg.TLSCAFile, cfg.TLSServerName)
	if err != nil {
		slog.Error("failed initializing gRPC sender", "err", err)
		os.Exit(1)
	}
	defer grpcSender.Close()

	if cfg.Mode == "simulator" {
		runSimulator(ctx, cfg, grpcSender)
		return
	}

	runKubernetes(ctx, cfg, grpcSender)
}

func runSimulator(ctx context.Context, cfg *config.Config, grpcSender *sender.GRPCSender) {
	sim := collector.NewFleetSimulator()

	// Backfill historical hourly windows on startup so charts, P95 rightsizing, and anomalies populate immediately.
	if cfg.BackfillHours > 0 {
		slog.Info("running initial historical telemetry backfill", "hours", cfg.BackfillHours)
		now := time.Now().UTC().Truncate(time.Minute)
		for h := cfg.BackfillHours; h >= 1; h-- {
			ts := now.Add(-time.Duration(h) * time.Hour)
			isSpike := h <= 2
			batches := sim.GenerateAt(ts, 3600, isSpike)
			for _, b := range batches {
				if _, err := grpcSender.SendBatch(ctx, b); err != nil {
					slog.Warn("backfill batch failed", "cluster", b.GetCluster().GetClusterId(), "err", err)
				}
			}
			select {
			case <-ctx.Done():
				return
			default:
			}
		}
		slog.Info("historical backfill completed across simulated fleet")
	}

	// Stream live real-time snapshots every IntervalSec
	ticker := time.NewTicker(time.Duration(cfg.IntervalSec) * time.Second)
	defer ticker.Stop()

	sendNow := func() {
		batches := sim.GenerateAt(time.Now().UTC(), uint32(cfg.IntervalSec), true)
		resp, err := grpcSender.SendStream(ctx, batches)
		if err != nil {
			slog.Warn("live telemetry stream failed, falling back to unary", "err", err)
			for _, b := range batches {
				_, _ = grpcSender.SendBatch(ctx, b)
			}
			return
		}
		slog.Info("streamed telemetry tick", "clusters", len(batches), "nodes", resp.GetNodesIngested(), "containers", resp.GetContainersIngested())
	}

	sendNow()
	for {
		select {
		case <-ctx.Done():
			slog.Info("stopping simulator agent")
			return
		case <-ticker.C:
			sendNow()
		}
	}
}

func runKubernetes(ctx context.Context, cfg *config.Config, grpcSender *sender.GRPCSender) {
	k8sCollector, err := collector.NewKubernetesCollector(cfg)
	if err != nil {
		slog.Error("failed initializing kubernetes collector", "err", err)
		os.Exit(1)
	}

	ticker := time.NewTicker(time.Duration(cfg.IntervalSec) * time.Second)
	defer ticker.Stop()

	collectAndSend := func() {
		batch, err := k8sCollector.Collect(ctx, uint32(cfg.IntervalSec))
		if err != nil {
			slog.Error("kubernetes collect error", "err", err)
			return
		}
		resp, err := grpcSender.SendBatch(ctx, batch)
		if err != nil {
			slog.Error("failed sending telemetry batch", "err", err)
			return
		}
		slog.Info("ingested cluster snapshot",
			"cluster", cfg.ClusterID,
			"nodes", resp.GetNodesIngested(),
			"containers", resp.GetContainersIngested(),
		)
	}

	collectAndSend()
	for {
		select {
		case <-ctx.Done():
			slog.Info("stopping kubernetes agent")
			return
		case <-ticker.C:
			collectAndSend()
		}
	}
}

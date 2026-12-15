package ingest

import (
	"context"
	"io"
	"log/slog"
	"time"

	telemetryv1 "github.com/velocost/velocost/engine/gen/telemetry/v1"
	"github.com/velocost/velocost/engine/internal/allocation"
	"github.com/velocost/velocost/engine/internal/store"
)

type Server struct {
	telemetryv1.UnimplementedTelemetryServiceServer
	alloc *allocation.Engine
	store *store.ClickHouseStore
}

func NewServer(alloc *allocation.Engine, st *store.ClickHouseStore) *Server {
	return &Server{
		alloc: alloc,
		store: st,
	}
}

func (s *Server) IngestBatch(ctx context.Context, batch *telemetryv1.TelemetryBatch) (*telemetryv1.IngestResponse, error) {
	processed := s.alloc.Process(batch)
	if err := s.store.InsertBatch(ctx, processed.Cluster, processed.Nodes, processed.Containers); err != nil {
		slog.Error("failed to persist telemetry batch", "cluster", processed.Cluster.ClusterID, "err", err)
		return &telemetryv1.IngestResponse{
			Accepted: false,
			Message:  err.Error(),
		}, err
	}
	return &telemetryv1.IngestResponse{
		Accepted:           true,
		NodesIngested:      uint64(len(processed.Nodes)),
		ContainersIngested: uint64(len(processed.Containers)),
		Message:            "ok",
	}, nil
}

func (s *Server) StreamTelemetry(stream telemetryv1.TelemetryService_StreamTelemetryServer) error {
	var totalNodes, totalContainers uint64
	for {
		batch, err := stream.Recv()
		if err == io.EOF {
			return stream.SendAndClose(&telemetryv1.IngestResponse{
				Accepted:           true,
				NodesIngested:      totalNodes,
				ContainersIngested: totalContainers,
				Message:            "stream complete",
			})
		}
		if err != nil {
			return err
		}
		processed := s.alloc.Process(batch)
		if err := s.store.InsertBatch(stream.Context(), processed.Cluster, processed.Nodes, processed.Containers); err != nil {
			slog.Error("stream batch persist error", "cluster", processed.Cluster.ClusterID, "err", err)
			return err
		}
		totalNodes += uint64(len(processed.Nodes))
		totalContainers += uint64(len(processed.Containers))
	}
}

func (s *Server) Heartbeat(ctx context.Context, info *telemetryv1.ClusterInfo) (*telemetryv1.HeartbeatResponse, error) {
	now := time.Now().UTC()
	row := store.ClusterRow{
		ClusterID:    info.GetClusterId(),
		DisplayName:  info.GetDisplayName(),
		Provider:     info.GetProvider(),
		Region:       info.GetRegion(),
		K8sVersion:   info.GetK8SVersion(),
		AgentVersion: info.GetAgentVersion(),
		DCGMEnabled:  info.GetDcgmEnabled(),
		EBPFEnabled:  info.GetEbpfEnabled(),
		NodeCount:    info.GetNodeCount(),
		PodCount:     info.GetPodCount(),
		GPUCount:     info.GetGpuCount(),
		Labels:       info.GetLabels(),
		LastSeen:     now,
	}
	if row.Labels == nil {
		row.Labels = map[string]string{}
	}
	if err := s.store.UpsertCluster(ctx, row); err != nil {
		return nil, err
	}
	return &telemetryv1.HeartbeatResponse{
		Ok:               true,
		ServerTimeUnixMs: now.UnixMilli(),
	}, nil
}

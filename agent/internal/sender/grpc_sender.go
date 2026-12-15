package sender

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"

	telemetryv1 "github.com/velocost/velocost/agent/gen/telemetry/v1"
)

type GRPCSender struct {
	conn   *grpc.ClientConn
	client telemetryv1.TelemetryServiceClient
}

func NewGRPCSender(addr, tlsCAFile, tlsServerName string) (*GRPCSender, error) {
	var creds credentials.TransportCredentials
	if tlsCAFile != "" {
		c, err := credentials.NewClientTLSFromFile(tlsCAFile, tlsServerName)
		if err != nil {
			return nil, fmt.Errorf("load TLS CA: %w", err)
		}
		creds = c
		slog.Info("agent gRPC TLS enabled", "ca", tlsCAFile)
	} else {
		creds = insecure.NewCredentials()
	}

	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, fmt.Errorf("create gRPC client: %w", err)
	}
	return &GRPCSender{
		conn:   conn,
		client: telemetryv1.NewTelemetryServiceClient(conn),
	}, nil
}

func (s *GRPCSender) Close() error {
	return s.conn.Close()
}

func (s *GRPCSender) SendBatch(ctx context.Context, batch *telemetryv1.TelemetryBatch) (*telemetryv1.IngestResponse, error) {
	var lastErr error
	for attempt := 1; attempt <= 5; attempt++ {
		callCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		resp, err := s.client.IngestBatch(callCtx, batch)
		cancel()
		if err == nil {
			return resp, nil
		}
		lastErr = err
		backoff := time.Duration(attempt) * 2 * time.Second
		slog.Warn("gRPC ingest retry", "cluster", batch.GetCluster().GetClusterId(), "attempt", attempt, "err", err)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(backoff):
		}
	}
	return nil, lastErr
}

func (s *GRPCSender) SendStream(ctx context.Context, batches []*telemetryv1.TelemetryBatch) (*telemetryv1.IngestResponse, error) {
	callCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	stream, err := s.client.StreamTelemetry(callCtx)
	if err != nil {
		return nil, err
	}
	for _, b := range batches {
		if err := stream.Send(b); err != nil {
			return nil, err
		}
	}
	return stream.CloseAndRecv()
}

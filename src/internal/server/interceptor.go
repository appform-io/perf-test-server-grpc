package server

import (
	"context"
	"log/slog"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

// noLogMethod is the full gRPC method name for PingNoLog.
// It is ALWAYS excluded from access logging, regardless of the NOLOG setting.
const noLogMethod = "/perftest.v1.PerfTestService/PingNoLog"

// LoggingInterceptor is a gRPC unary server interceptor that logs each request.
// It is installed only when the NOLOG environment variable is not set.
// Even when installed, it always skips logging for the PingNoLog RPC.
func LoggingInterceptor(
	ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (interface{}, error) {
	// PingNoLog is unconditionally excluded from logging.
	if info.FullMethod == noLogMethod {
		return handler(ctx, req)
	}

	start := time.Now()
	resp, err := handler(ctx, req)

	code := codes.OK
	if err != nil {
		code = status.Code(err)
	}

	peerAddr := "unknown"
	if p, ok := peer.FromContext(ctx); ok {
		peerAddr = p.Addr.String()
	}

	slog.Info("grpc access",
		"method", info.FullMethod,
		"peer", peerAddr,
		"status", code.String(),
		"duration_ms", time.Since(start).Milliseconds(),
	)

	return resp, err
}

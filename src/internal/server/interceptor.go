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

// noLogMethod is the full gRPC method name for PingNoLog, always excluded from access logging.
const noLogMethod = "/perftest.v1.PerfTestService/PingNoLog"

// LoggingInterceptor is a gRPC unary server interceptor that logs each request.
// It is installed only when NOLOG is unset, and always skips PingNoLog.
func LoggingInterceptor(
	ctx context.Context,
	req interface{},
	info *grpc.UnaryServerInfo,
	handler grpc.UnaryHandler,
) (interface{}, error) {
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

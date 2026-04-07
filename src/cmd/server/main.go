package main

import (
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"syscall"
	"time"

	perftestv1 "github.com/appform-io/perf-test-server-grpc/src/gen/perftest/v1"
	"github.com/appform-io/perf-test-server-grpc/src/internal/server"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

func main() {
	// ── Environment variables ────────────────────────────────────────────────
	port := envOr("PORT", "9000")

	nolog := os.Getenv("NOLOG") != ""

	cores := runtime.NumCPU()
	if coresStr := os.Getenv("CORES"); coresStr != "" {
		if n, err := strconv.Atoi(coresStr); err == nil && n > 0 {
			cores = n
		}
	}

	maxHealthy := int32(3)
	if hStr := os.Getenv("HEALTHCOUNT"); hStr != "" {
		if n, err := strconv.Atoi(hStr); err == nil && n >= 0 {
			maxHealthy = int32(n)
		}
	}

	// ── DIE_FAST: sleep then exit (must happen before server starts) ─────────
	if dieFast := os.Getenv("DIE_FAST"); dieFast != "" {
		secs, _ := strconv.Atoi(dieFast)
		fmt.Printf("Will sleep for %d seconds\n", secs)
		time.Sleep(time.Duration(secs) * time.Second)
		fmt.Println("Dying as requested")
		os.Exit(-1)
	}

	// ── Startup banner ───────────────────────────────────────────────────────
	fmt.Println("perf-test-server-grpc starting")
	fmt.Printf("Cores: %d\n", cores)
	fmt.Printf("Port: %s\n", port)
	fmt.Printf("NOLOG: %v\n", nolog)
	fmt.Printf("HEALTHCOUNT: %d\n", maxHealthy)

	// ── gRPC server options ──────────────────────────────────────────────────
	var opts []grpc.ServerOption
	if !nolog {
		// Install access-logging interceptor when NOLOG is not set.
		// The interceptor itself always skips the PingNoLog RPC.
		opts = append(opts, grpc.UnaryInterceptor(server.LoggingInterceptor))
	}

	grpcServer := grpc.NewServer(opts...)

	// Register the PerfTestService implementation.
	svc := server.New(nolog, maxHealthy)
	perftestv1.RegisterPerfTestServiceServer(grpcServer, svc)

	// Register gRPC reflection so grpcurl works without a local .proto file.
	reflection.Register(grpcServer)

	// ── Graceful shutdown ────────────────────────────────────────────────────
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-quit
		fmt.Println("Shutting down...")
		grpcServer.GracefulStop()
	}()

	// ── Start listener ───────────────────────────────────────────────────────
	lis, err := net.Listen("tcp", ":"+port)
	if err != nil {
		slog.Error("failed to listen", "error", err)
		os.Exit(1)
	}
	fmt.Printf("Listening on :%s\n", port)

	if err := grpcServer.Serve(lis); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}

// envOr returns the value of the environment variable key, or fallback if unset.
func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

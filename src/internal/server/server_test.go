package server_test

import (
	"context"
	"net"
	"strings"
	"testing"

	perftestv1 "github.com/appform-io/perf-test-server-grpc/src/gen/perftest/v1"
	"github.com/appform-io/perf-test-server-grpc/src/internal/server"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
)

const bufSize = 1 << 20 // 1 MiB

// newTestServer starts an in-process gRPC server using bufconn and returns a
// connected client. maxHealthy controls the HealthCheck threshold.
func newTestServer(t *testing.T, maxHealthy int32) perftestv1.PerfTestServiceClient {
	t.Helper()

	lis := bufconn.Listen(bufSize)
	grpcSrv := grpc.NewServer()
	svc := server.New(false, maxHealthy)
	perftestv1.RegisterPerfTestServiceServer(grpcSrv, svc)

	go func() {
		if err := grpcSrv.Serve(lis); err != nil {
			// Ignore "use of closed network connection" which happens on cleanup.
			if !strings.Contains(err.Error(), "closed") {
				t.Logf("bufconn server error: %v", err)
			}
		}
	}()

	t.Cleanup(func() { grpcSrv.GracefulStop() })

	conn, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return lis.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	if err != nil {
		t.Fatalf("grpc.NewClient: %v", err)
	}
	t.Cleanup(func() { conn.Close() })

	return perftestv1.NewPerfTestServiceClient(conn)
}

// Test 1: Ping returns "Hello World!" with no error.
func TestPing(t *testing.T) {
	client := newTestServer(t, 3)
	resp, err := client.Ping(context.Background(), &perftestv1.PingRequest{})
	if err != nil {
		t.Fatalf("Ping: unexpected error: %v", err)
	}
	if resp.GetMessage() != "Hello World!" {
		t.Errorf("Ping message = %q; want %q", resp.GetMessage(), "Hello World!")
	}
}

// Test 2: PingNoLog returns "Hello World!" with no error.
func TestPingNoLog(t *testing.T) {
	client := newTestServer(t, 3)
	resp, err := client.PingNoLog(context.Background(), &perftestv1.PingRequest{})
	if err != nil {
		t.Fatalf("PingNoLog: unexpected error: %v", err)
	}
	if resp.GetMessage() != "Hello World!" {
		t.Errorf("PingNoLog message = %q; want %q", resp.GetMessage(), "Hello World!")
	}
}

// Test 3: HealthCheck — first 3 calls (maxHealthy=3) return healthy.
func TestHealthCheck_Healthy(t *testing.T) {
	client := newTestServer(t, 3)
	for i := 1; i <= 3; i++ {
		resp, err := client.HealthCheck(context.Background(), &perftestv1.HealthCheckRequest{})
		if err != nil {
			t.Fatalf("HealthCheck call %d: unexpected error: %v", i, err)
		}
		if !resp.GetHealthy() {
			t.Errorf("HealthCheck call %d: healthy = false; want true", i)
		}
	}
}

// Test 4: HealthCheck — 4th and 5th calls return codes.Internal.
func TestHealthCheck_Unhealthy(t *testing.T) {
	client := newTestServer(t, 3)
	// Exhaust the healthy quota.
	for i := 0; i < 3; i++ {
		_, _ = client.HealthCheck(context.Background(), &perftestv1.HealthCheckRequest{})
	}
	// 4th call must return Internal.
	_, err := client.HealthCheck(context.Background(), &perftestv1.HealthCheckRequest{})
	if err == nil {
		t.Fatal("HealthCheck 4th call: expected error, got nil")
	}
	if code := status.Code(err); code != codes.Internal {
		t.Errorf("HealthCheck 4th call: code = %v; want %v", code, codes.Internal)
	}
	// 5th call must also return Internal.
	_, err = client.HealthCheck(context.Background(), &perftestv1.HealthCheckRequest{})
	if err == nil {
		t.Fatal("HealthCheck 5th call: expected error, got nil")
	}
	if code := status.Code(err); code != codes.Internal {
		t.Errorf("HealthCheck 5th call: code = %v; want %v", code, codes.Internal)
	}
}

// Test 5: GetFile with a known file returns the correct content.
func TestGetFile_KnownFile(t *testing.T) {
	client := newTestServer(t, 3)
	resp, err := client.GetFile(context.Background(), &perftestv1.GetFileRequest{Name: "test.txt"})
	if err != nil {
		t.Fatalf("GetFile(test.txt): unexpected error: %v", err)
	}
	want := "Test File\n"
	if got := string(resp.GetContent()); got != want {
		t.Errorf("GetFile content = %q; want %q", got, want)
	}
	// content_type should contain text/plain
	if ct := resp.GetContentType(); !strings.HasPrefix(ct, "text/plain") {
		t.Errorf("GetFile content_type = %q; want prefix %q", ct, "text/plain")
	}
}

// Test 6: GetFile with an unknown file returns codes.NotFound.
func TestGetFile_UnknownFile(t *testing.T) {
	client := newTestServer(t, 3)
	_, err := client.GetFile(context.Background(), &perftestv1.GetFileRequest{Name: "nonexistent.bin"})
	if err == nil {
		t.Fatal("GetFile(nonexistent.bin): expected error, got nil")
	}
	if code := status.Code(err); code != codes.NotFound {
		t.Errorf("GetFile(nonexistent.bin): code = %v; want %v", code, codes.NotFound)
	}
}

// Test 7: GetFile with a path traversal attempt returns codes.NotFound.
// filepath.Base("../go.mod") == "go.mod", which doesn't exist in testfiles.
func TestGetFile_PathTraversal(t *testing.T) {
	client := newTestServer(t, 3)
	_, err := client.GetFile(context.Background(), &perftestv1.GetFileRequest{Name: "../go.mod"})
	if err == nil {
		t.Fatal("GetFile(../go.mod): expected error, got nil")
	}
	if code := status.Code(err); code != codes.NotFound {
		t.Errorf("GetFile(../go.mod): code = %v; want %v", code, codes.NotFound)
	}
}

// Test 8: HealthCheck with maxHealthy=0 should be unhealthy from the first call.
func TestHealthCheck_ZeroThreshold(t *testing.T) {
	client := newTestServer(t, 0)
	_, err := client.HealthCheck(context.Background(), &perftestv1.HealthCheckRequest{})
	if err == nil {
		t.Fatal("HealthCheck (maxHealthy=0) 1st call: expected error, got nil")
	}
	if code := status.Code(err); code != codes.Internal {
		t.Errorf("HealthCheck (maxHealthy=0): code = %v; want %v", code, codes.Internal)
	}
}

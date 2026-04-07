package server

import (
	"context"
	"embed"
	"io/fs"
	"mime"
	"path/filepath"
	"sync/atomic"

	perftestv1 "github.com/appform-io/perf-test-server-grpc/src/gen/perftest/v1"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

//go:embed testfiles
var embeddedFiles embed.FS

// PerfTestServer implements perftestv1.PerfTestServiceServer.
type PerfTestServer struct {
	perftestv1.UnimplementedPerfTestServiceServer

	nolog      bool
	healthCtr  atomic.Int32 // counts HealthCheck invocations; incremented before comparison
	maxHealthy int32        // first maxHealthy calls return healthy; default 3

	files fs.ReadFileFS // sub-FS rooted at the embedded testfiles directory
}

// New creates a new PerfTestServer.
func New(nolog bool, maxHealthy int32) *PerfTestServer {
	sub, err := fs.Sub(embeddedFiles, "testfiles")
	if err != nil {
		// This should never happen since the directory is embedded at build time.
		panic("embedded testfiles directory not found: " + err.Error())
	}
	return &PerfTestServer{
		nolog:      nolog,
		maxHealthy: maxHealthy,
		files:      sub.(fs.ReadFileFS),
	}
}

// Ping returns "Hello World!". Logging is handled by the unary interceptor.
func (s *PerfTestServer) Ping(_ context.Context, _ *perftestv1.PingRequest) (*perftestv1.PingResponse, error) {
	return &perftestv1.PingResponse{Message: "Hello World!"}, nil
}

// PingNoLog returns "Hello World!" and is always excluded from access logging
// by the interceptor, regardless of the global NOLOG setting.
func (s *PerfTestServer) PingNoLog(_ context.Context, _ *perftestv1.PingRequest) (*perftestv1.PingResponse, error) {
	return &perftestv1.PingResponse{Message: "Hello World!"}, nil
}

// HealthCheck returns healthy for the first maxHealthy calls.
// On the (maxHealthy+1)th call and beyond it returns codes.Internal.
// The counter is incremented BEFORE the comparison, mirroring the reference implementation.
func (s *PerfTestServer) HealthCheck(_ context.Context, _ *perftestv1.HealthCheckRequest) (*perftestv1.HealthCheckResponse, error) {
	count := s.healthCtr.Add(1)
	if count > s.maxHealthy {
		return nil, status.Error(codes.Internal, "unhealthy")
	}
	return &perftestv1.HealthCheckResponse{Healthy: true, Message: "Hello World!"}, nil
}

// GetFile returns the contents of a file from the embedded testfiles directory.
// Path traversal is prevented via filepath.Base.
func (s *PerfTestServer) GetFile(_ context.Context, req *perftestv1.GetFileRequest) (*perftestv1.GetFileResponse, error) {
	// Sanitise: accept only the base file name to prevent path traversal.
	name := filepath.Base(req.GetName())
	if name == "." || name == "/" {
		return nil, status.Error(codes.InvalidArgument, "invalid file name")
	}

	data, err := s.files.ReadFile(name)
	if err != nil {
		return nil, status.Errorf(codes.NotFound, "file not found: %s", name)
	}

	ct := mime.TypeByExtension(filepath.Ext(name))
	if ct == "" {
		ct = "application/octet-stream"
	}
	return &perftestv1.GetFileResponse{Content: data, ContentType: ct}, nil
}

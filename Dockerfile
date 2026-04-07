# ---- build stage ----
FROM golang:1.24-alpine AS builder
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o perf-test-server-grpc ./src/cmd/server

# ---- runtime stage ----
FROM gcr.io/distroless/static:nonroot
COPY --from=builder /build/perf-test-server-grpc /perf-test-server-grpc
ENV PORT=8000
EXPOSE 8000
ENTRYPOINT ["/perf-test-server-grpc"]

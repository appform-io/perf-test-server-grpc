BINARY      := perf-test-server-grpc
PROTO_DIR   := proto
GEN_DIR     := src/gen
IMAGE_NAME  := perf-test-server-grpc

.PHONY: all proto build test docker clean vet

all: proto build test

proto:
	protoc \
		--go_out=$(GEN_DIR) \
		--go_opt=paths=source_relative \
		--go-grpc_out=$(GEN_DIR) \
		--go-grpc_opt=paths=source_relative \
		-I $(PROTO_DIR) \
		$(PROTO_DIR)/perftest/v1/perftest.proto

build:
	CGO_ENABLED=0 go build -o $(BINARY) ./src/cmd/server

vet:
	go vet ./src/...

test:
	go test ./src/...

docker:
	docker build -t $(IMAGE_NAME) .

clean:
	rm -f $(BINARY)
	rm -rf $(GEN_DIR)/perftest

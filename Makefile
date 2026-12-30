.RECIPEPREFIX := >
VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo dev)
BUILD_DATE := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
LDFLAGS := -s -w -X main.buildVersion=$(VERSION) -X main.buildDate=$(BUILD_DATE) -X main.buildCommit=$(COMMIT)
PROTOC_GEN_GO_VER := v1.36.12
PROTOC_GEN_GO_GRPC_VER := v1.6.2
GRPC_GATEWAY_VER := v2.35.0

.PHONY: install-tools generate

install-tools:
>go install google.golang.org/protobuf/cmd/protoc-gen-go@$(PROTOC_GEN_GO_VER)
>go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@$(PROTOC_GEN_GO_GRPC_VER)
>go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-grpc-gateway@$(GRPC_GATEWAY_VER)
>go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-openapiv2@$(GRPC_GATEWAY_VER)

generate:
>protoc -I api/proto \
>  --go_out=api/gen/go --go_opt=paths=source_relative,default_api_level=API_HYBRID \
>  --go-grpc_out=api/gen/go --go-grpc_opt=paths=source_relative \
>  --grpc-gateway_out=api/gen/go --grpc-gateway_opt=paths=source_relative \
>  --openapiv2_out=api/openapi --openapiv2_opt=allow_merge=true,merge_file_name=gophkeeper \
>  api/proto/gophkeeper.proto

.PHONY: all lint test cover build-all clean

all: lint test build-all

lint:
>go run ./cmd/staticlint ./internal/... ./cmd/...

test:
>go test -race -coverpkg=./internal/... -coverprofile=coverage.out ./internal/...
>go test -race -v ./tests/integration/...

cover: test
>go tool cover -func=coverage.out | grep total:

build-all:
>mkdir -p bin
>GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-server-linux-amd64 ./cmd/server
>GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-client-linux-amd64 ./cmd/client
>GOOS=darwin GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-client-darwin-amd64 ./cmd/client
>GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-client-darwin-arm64 ./cmd/client
>GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-client-windows-amd64.exe ./cmd/client

clean:
>rm -rf bin coverage.out

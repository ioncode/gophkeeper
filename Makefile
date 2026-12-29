VERSION ?= $(shell git describe --tags --always 2>/dev/null || echo dev)
BUILD_DATE := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
COMMIT := $(shell git rev-parse --short HEAD 2>/dev/null || echo "dev")
LDFLAGS := -s -w -X 'main.buildVersion=$(VERSION)' -X 'main.buildDate=$(BUILD_DATE)' -X 'main.buildCommit=$(COMMIT)'

.PHONY: all lint test cover build build-all clean

all: lint test build

lint:
go run ./cmd/staticlint ./internal/... ./cmd/...

test:
go test -race -coverpkg=./internal/... -coverprofile=coverage.out ./internal/... ./tests/integration/...

cover: test
go tool cover -func=coverage.out | grep total:

build:
mkdir -p bin
go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-server ./cmd/server
go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-client ./cmd/client

build-all:
mkdir -p bin
GOOS=linux   GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-client-linux-amd64 ./cmd/client
GOOS=darwin  GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-client-darwin-amd64 ./cmd/client
GOOS=darwin  GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-client-darwin-arm64 ./cmd/client
GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-client-windows-amd64.exe ./cmd/client
GOOS=linux   GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/gophkeeper-server-linux-amd64 ./cmd/server

clean:
rm -rf bin coverage.out
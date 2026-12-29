VER ?= $(shell git describe --tags --always 2>/dev/null || echo dev)
DT := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")
SHA := $(shell git rev-parse --short HEAD 2>/dev/null || echo none)
LD := -s -w -X main.buildVersion=$(VER) -X main.buildDate=$(DT) -X main.buildCommit=$(SHA)
.PHONY: all lint test cover build-all clean
all: lint test build-all
lint:
	
go run ./cmd/staticlint ./internal/... ./cmd/...
test:
	
go test -race -coverpkg=./internal/... -coverprofile=coverage.out ./internal/... ./tests/integration/...
cover: test
	
go tool cover -func=coverage.out | grep total:
build-all:
	
mkdir -p bin
	
GOOS=linux GOARCH=amd64 go build -ldflags "$(LD)" -o bin/gk-srv-linux ./cmd/server
	
GOOS=linux GOARCH=amd64 go build -ldflags "$(LD)" -o bin/gk-cli-linux ./cmd/client
	
GOOS=darwin GOARCH=amd64 go build -ldflags "$(LD)" -o bin/gk-cli-darwin-amd64 ./cmd/client
	
GOOS=darwin GOARCH=arm64 go build -ldflags "$(LD)" -o bin/gk-cli-darwin-arm64 ./cmd/client
	
GOOS=windows GOARCH=amd64 go build -ldflags "$(LD)" -o bin/gk-cli-win.exe ./cmd/client
clean:
	
rm -rf bin coverage.out

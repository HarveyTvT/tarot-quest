.PHONY: proto build test lint clean dev-backend migrate-status help

GO_BIN := $(shell go env GOPATH)/bin
VERSION ?= dev

help:
	@echo "Targets:"
	@echo "  proto         - regenerate protobuf and OpenAPI"
	@echo "  build         - build the tarot-quest binary into bin/"
	@echo "  test          - run all Go tests"
	@echo "  lint          - run go vet"
	@echo "  dev-backend   - run the server with air hot reload"
	@echo "  clean         - remove build artifacts"

proto:
	@echo ">>> Generating protobuf"
	@PATH=$(GO_BIN):$$PATH buf generate

build:
	@echo ">>> Building tarot-quest (version=$(VERSION))"
	@go build -ldflags "-X main.Version=$(VERSION)" -o bin/tarot-quest ./cmd/tarot-quest

test:
	@go test ./...

lint:
	@go vet ./...

dev-backend:
	@PATH=$(GO_BIN):$$PATH air

clean:
	@rm -rf bin/ tmp/ build-errors.log

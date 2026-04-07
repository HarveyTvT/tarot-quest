.PHONY: proto build test clean

PROTOC_GEN_GO := $(shell go env GOPATH)/bin/protoc-gen-go

proto:
	@echo ">>> Generating protobuf"
	@PATH=$(shell go env GOPATH)/bin:$$PATH buf generate

build:
	@echo ">>> Building tarot-quest"
	@go build -o bin/tarot-quest ./cmd/tarot-quest

test:
	@go test ./...

clean:
	@rm -rf bin/ tmp/

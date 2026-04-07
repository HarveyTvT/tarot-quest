.PHONY: proto build test lint clean dev-backend migrate-status docker-build docker-up docker-down docker-logs docker-clean help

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
	@echo ""
	@echo "Docker targets:"
	@echo "  docker-build  - build the docker image"
	@echo "  docker-up     - start the full stack (mysql + app) in the background"
	@echo "  docker-down   - stop and remove containers"
	@echo "  docker-logs   - tail logs for all services"
	@echo "  docker-clean  - remove stack and named volumes"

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

docker-build:
	@echo ">>> Building docker image"
	@docker compose build

docker-up:
	@echo ">>> Starting tarot-quest stack"
	@docker compose up -d --build
	@echo ">>> Waiting for app to be healthy..."
	@sleep 3
	@curl -fs http://localhost:8080/api/v1/health/check && echo "" && echo ">>> OK"

docker-down:
	@echo ">>> Stopping tarot-quest stack"
	@docker compose down

docker-logs:
	@docker compose logs -f --tail=100

docker-clean:
	@echo ">>> Removing stack and volumes"
	@docker compose down -v

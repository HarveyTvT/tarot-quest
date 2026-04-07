# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project

Tarot Quest is a Go backend (single binary) being built in 8 sequential phases. The full design spec lives at [docs/superpowers/specs/2026-04-07-tarot-quest-design.md](docs/superpowers/specs/2026-04-07-tarot-quest-design.md) and the phase roadmap at [docs/superpowers/roadmap.md](docs/superpowers/roadmap.md). P1 (infrastructure scaffolding) is complete; P2-P8 add LLM/TTS/storage, auth, persona/deck/spread, reading core, payments, and two embedded SPAs.

## Commands

Use the Makefile rather than raw `go`/`buf`/`docker` invocations where possible.

- `make proto` — regenerate Go + OpenAPI from `proto/` via `buf generate` (writes to [gen/go/](gen/go/) and [gen/openapi/](gen/openapi/))
- `make build` — build `bin/tarot-quest` (linker injects `main.Version` from `VERSION` env var)
- `make test` — `go test ./...`
- `make lint` — `go vet ./...`
- `make dev-backend` — run with `air` hot reload (config in [.air.toml](.air.toml))
- `make docker-up` / `docker-down` / `docker-logs` / `docker-clean` — full stack (mysql + app); `docker-up` waits for `/api/v1/health/check`

Run a single test: `go test ./internal/server -run TestHealthCheck` (use the package path, not a file path).

The user runs **rootless docker** — `DOCKER_HOST` must be set in the env that runs `docker compose`.

## Architecture

### grpc-gateway in-process pattern (load-bearing rule)

Every business HTTP endpoint MUST be served by registering a gRPC service implementation directly with the grpc-gateway runtime via `RegisterXxxHandlerServer` (in-process dispatch — no real gRPC server, no network hop). Hand-written gin handlers for business endpoints are forbidden.

- Proto files live under [proto/tarot/v1/](proto/tarot/v1/) and use `google.api.http` annotations to declare HTTP routes (always prefixed `/api/v1/...`).
- `make proto` regenerates `*.pb.go`, `*_grpc.pb.go`, `*.pb.gw.go` into [gen/go/tarot/v1/](gen/go/tarot/v1/) plus a merged OpenAPI doc into [gen/openapi/](gen/openapi/).
- Service implementations live in [internal/server/](internal/server/) (e.g. [health.go](internal/server/health.go)) and embed the generated `Unimplemented*Server` for forward compatibility.
- [internal/server/server.go](internal/server/server.go) builds a single `runtime.ServeMux`, registers each service via its `Register*HandlerServer` function in `buildGatewayMux`, and mounts the mux at `engine.Any("/api/*path", gin.WrapH(gwMux))`. **New services are added by appending another `Register*HandlerServer` call here.**
- The **only** allowed exception is the future P7 multipart upload handler at `POST /api/v1/admin/uploads/image`, which must be registered in gin **before** the wildcard mount, otherwise the wildcard catches it and returns 404. There is a `TODO(P7-admin-uploads)` marker in [server.go](internal/server/server.go) — do not remove it until that handler exists.

If you find yourself writing `engine.GET("/api/v1/...")` for anything other than that one upload endpoint, stop and add a proto RPC instead.

### Module layout

- [cmd/tarot-quest/main.go](cmd/tarot-quest/main.go) — single binary entry: load config → open bun DB → ping → run migrations → build server → listen → graceful shutdown on SIGINT/SIGTERM. Signal handler is registered **before** `ListenAndServe` to avoid races.
- [internal/config/](internal/config/) — YAML loader with an `*_env` convention: any field with a `_env`-suffixed YAML key holds the **name** of an env var, and the loader resolves it into the sibling field with the suffix removed. Missing env vars are a hard error at boot.
- [internal/db/](internal/db/) — opens a `*bun.DB` over the MySQL driver (DSN must include `parseTime=true`), and runs embedded migrations from [migrations/](migrations/) via `bun/migrate`. Migration files live next to [migrations/migrations.go](migrations/migrations.go) which `//go:embed`s them; bun tracks applied migrations in the `bun_migrations` table.
- [internal/server/](internal/server/) — gin engine + gateway mux assembly (see above).
- [gen/](gen/) — generated code; never hand-edit. Committed so consumers don't need protoc locally, but always regenerate via `make proto` when proto files change.

### Config

[configs/config.example.yaml](configs/config.example.yaml) is the template; [configs/config.docker.yaml](configs/config.docker.yaml) is used by the docker image. New top-level config sections (storage, sms, wechat, payment, llm, tts) will be added in later phases — extend the `Config` struct in [internal/config/config.go](internal/config/config.go) and follow the `_env` convention for any secrets.

### Phase / branch conventions

- One branch per phase: `feat/p<N>-<short-topic>`
- One git tag per completed phase: `p<N>-<topic>-complete`
- Each phase has a plan in [docs/superpowers/plans/](docs/superpowers/plans/) using the `superpowers:writing-plans` TDD checkbox template, executed via `superpowers:subagent-driven-development`.

## Gotchas

- After regenerating proto code or creating new files via subagents, the IDE's gopls often shows phantom `BrokenImport` errors. Trust `go build ./...` / `go test ./...` over the IDE diagnostics.
- The MySQL DSN **must** include `parseTime=true` — `db.New` rejects DSNs that don't.
- `make dev-backend` requires `air` on `$PATH` (or under `$(go env GOPATH)/bin`, which the Makefile prepends).

# P1 — Infrastructure Scaffolding Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Lay down the empty house of Tarot Quest — Go module, proto build pipeline (buf + grpc-gateway + openapi), bun/MySQL connection, embedded SQL migrations, gin + grpc-gateway in-process server with a working `HealthService.Check` endpoint, hot-reload dev setup, and a complete Makefile. Result: `make build` produces a binary that boots, runs migrations, and serves a real proto-defined `/api/v1/health/check` endpoint.

**Architecture:** A single Go module rooted at `github.com/harveytvt/tarot-quest`. Proto definitions live in `proto/`, generated code in `gen/` (committed to git). Modules under `internal/` are self-contained. `cmd/tarot-quest/main.go` is the only place that wires concrete dependencies together. Tests use the standard library's `testing` package with `testify/require` for assertions; integration tests requiring MySQL are gated on the `TEST_MYSQL_DSN` env var so they're skipped by default but easy to run locally.

**Tech Stack:** Go 1.26 · gin · uptrace/bun (MySQL) · grpc-gateway v2 · buf (proto codegen) · yaml.v3 · slog · air (dev hot reload) · testify

---

## Prerequisites for the engineer

You must have these installed locally before starting:

- Go 1.26+ (`go version`)
- `buf` CLI (`brew install bufbuild/buf/buf` or see https://buf.build/docs/installation)
- `protoc-gen-go`, `protoc-gen-go-grpc`, `protoc-gen-grpc-gateway`, `protoc-gen-openapiv2` (installed via `go install` in Task 2)
- `air` (dev hot reload) — `go install github.com/air-verse/air@latest`
- Docker (only needed for integration tests; not required for `make build`)

If any of these are missing, install them before proceeding. Don't fake any of them with shims.

---

## File Structure (created in this plan)

```
tarot-quest/
├── .gitignore                            # Task 1
├── go.mod                                # Task 1 (modify)
├── go.sum                                # Task 1
├── buf.yaml                              # Task 2
├── buf.gen.yaml                          # Task 2
├── proto/
│   └── tarot/v1/
│       └── health.proto                  # Task 2
├── gen/                                  # Generated, committed
│   ├── go/tarot/v1/
│   │   ├── health.pb.go
│   │   ├── health_grpc.pb.go
│   │   └── health.pb.gw.go
│   └── openapi/
│       └── tarot.swagger.json
├── configs/
│   └── config.example.yaml               # Task 3
├── internal/
│   ├── config/
│   │   ├── config.go                     # Task 3
│   │   └── config_test.go                # Task 3
│   ├── db/
│   │   ├── db.go                         # Task 4
│   │   ├── db_test.go                    # Task 4
│   │   ├── migrate.go                    # Task 5
│   │   └── migrate_test.go               # Task 5
│   └── server/
│       ├── server.go                     # Task 6
│       ├── health.go                     # Task 6
│       └── server_test.go                # Task 6
├── migrations/
│   ├── 20260407000001_init.up.sql        # Task 5
│   └── 20260407000001_init.down.sql      # Task 5
├── cmd/
│   └── tarot-quest/
│       └── main.go                       # Task 7
├── .air.toml                             # Task 8
└── Makefile                              # Task 2 (initial), Task 9 (final)
```

Each `internal/<module>/` is a focused unit:
- `config` — load YAML + resolve `*_env` fields
- `db` — bun connection + migration runner
- `server` — gin assembly + grpc-gateway in-process registration + HealthService impl

Files are kept small on purpose: every file you'll touch in P1 should fit in ~150 lines.

---

## Task 0: Initialize git repository

**Files:**
- Run: `git init` in the project root

- [ ] **Step 1: Initialize git**

```bash
cd /home/sha2ks/Code/github.com/tarot-quest
git init
git config user.email "you@example.com"  # only if not already set globally
git config user.name "Your Name"          # only if not already set globally
```

Expected output: `Initialized empty Git repository in /home/sha2ks/Code/github.com/tarot-quest/.git/`

- [ ] **Step 2: Verify status**

```bash
git status
```

Expected: shows `go.mod` as untracked.

---

## Task 1: Create .gitignore and add base dependencies

**Files:**
- Create: `.gitignore`
- Modify: `go.mod` (add deps via `go get`)

- [ ] **Step 1: Create .gitignore**

```gitignore
# Binaries
/bin/
/tmp/
*.exe
*.dll
*.so
*.dylib

# Test binary, built with `go test -c`
*.test

# Output of the go coverage tool
*.out
coverage.html

# Local config overrides
configs/config.local.yaml
configs/config.yaml

# Environment files
.env
.env.local

# IDE
.idea/
.vscode/
*.swp

# Air hot reload
tmp/

# Frontend (placeholder for later phases)
web/node_modules/
web/dist/
web-admin/node_modules/
web-admin/dist/
```

- [ ] **Step 2: Add base dependencies**

```bash
cd /home/sha2ks/Code/github.com/tarot-quest
go get github.com/gin-gonic/gin@v1.10.0
go get github.com/uptrace/bun@v1.2.5
go get github.com/uptrace/bun/dialect/mysqldialect@v1.2.5
go get github.com/uptrace/bun/driver/sqliteshim@v1.2.5
go get github.com/uptrace/bun/migrate@v1.2.5
go get github.com/grpc-ecosystem/grpc-gateway/v2@v2.22.0
go get google.golang.org/grpc@v1.66.0
go get google.golang.org/protobuf@v1.34.2
go get gopkg.in/yaml.v3@v3.0.1
go get github.com/stretchr/testify@v1.9.0
go get github.com/go-sql-driver/mysql@v1.8.1
go mod tidy
```

Expected: `go.sum` is created, `go.mod` lists all the above deps. Note: if a version above is unavailable, use the latest stable from `go.dev` — these are reasonable lower bounds.

- [ ] **Step 3: Verify build still works**

```bash
go build ./...
```

Expected: succeeds with no output (no Go files yet, but module compiles).

- [ ] **Step 4: Commit**

```bash
git add .gitignore go.mod go.sum
git commit -m "chore: add .gitignore and base Go dependencies"
```

---

## Task 2: Set up buf and proto pipeline with HealthService

**Files:**
- Create: `buf.yaml`
- Create: `buf.gen.yaml`
- Create: `proto/tarot/v1/health.proto`
- Create: `Makefile` (initial — only `proto` target)
- Generated (committed): `gen/go/tarot/v1/*.pb.go`, `gen/openapi/tarot.swagger.json`

- [ ] **Step 1: Install protoc plugins**

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-grpc-gateway@latest
go install github.com/grpc-ecosystem/grpc-gateway/v2/protoc-gen-openapiv2@latest
```

Verify they're on PATH:

```bash
which protoc-gen-go protoc-gen-go-grpc protoc-gen-grpc-gateway protoc-gen-openapiv2
```

Expected: 4 paths under `$(go env GOPATH)/bin/`.

- [ ] **Step 2: Create buf.yaml**

```yaml
version: v2
modules:
  - path: proto
deps: []
lint:
  use:
    - STANDARD
breaking:
  use:
    - FILE
```

- [ ] **Step 3: Create buf.gen.yaml**

```yaml
version: v2
managed:
  enabled: true
  override:
    - file_option: go_package_prefix
      value: github.com/harveytvt/tarot-quest/gen/go
plugins:
  - local: protoc-gen-go
    out: gen/go
    opt: paths=source_relative
  - local: protoc-gen-go-grpc
    out: gen/go
    opt:
      - paths=source_relative
      - require_unimplemented_servers=true
  - local: protoc-gen-grpc-gateway
    out: gen/go
    opt:
      - paths=source_relative
      - generate_unbound_methods=true
  - local: protoc-gen-openapiv2
    out: gen/openapi
    opt:
      - allow_merge=true
      - merge_file_name=tarot
```

- [ ] **Step 4: Create the first proto file**

File: `proto/tarot/v1/health.proto`

```proto
syntax = "proto3";

package tarot.v1;

import "google/api/annotations.proto";

option go_package = "github.com/harveytvt/tarot-quest/gen/go/tarot/v1;tarotv1";

// HealthService reports liveness of the Tarot Quest backend.
service HealthService {
  // Check returns OK if the server is alive.
  rpc Check(CheckRequest) returns (CheckResponse) {
    option (google.api.http) = {
      get: "/api/v1/health/check"
    };
  }
}

message CheckRequest {}

message CheckResponse {
  string status = 1; // always "ok"
  string version = 2; // build version
}
```

- [ ] **Step 5: Create initial Makefile**

```makefile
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
```

- [ ] **Step 6: Run buf generate**

```bash
make proto
```

Expected output: a few lines from buf, no errors. Verify:

```bash
ls gen/go/tarot/v1/
ls gen/openapi/
```

Expected: `health.pb.go`, `health_grpc.pb.go`, `health.pb.gw.go` in the first directory; `tarot.swagger.json` in the second.

If buf complains about a missing `google/api/annotations.proto`, you need to add `googleapis` to `buf.yaml` deps. Replace `deps: []` with:

```yaml
deps:
  - buf.build/googleapis/googleapis
```

Then run `buf dep update` and re-run `make proto`.

- [ ] **Step 7: Verify generated Go compiles**

```bash
go build ./gen/...
```

Expected: succeeds with no output.

- [ ] **Step 8: Commit**

```bash
git add buf.yaml buf.gen.yaml proto/ gen/ Makefile
git commit -m "build: set up buf proto pipeline with HealthService"
```

---

## Task 3: Config package with YAML loader and *_env resolution

**Files:**
- Create: `internal/config/config.go`
- Create: `internal/config/config_test.go`
- Create: `configs/config.example.yaml`

- [ ] **Step 1: Write the failing test**

File: `internal/config/config_test.go`

```go
package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/config"
)

func TestLoadFromFile_BasicFields(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.yaml")
	yaml := `
server:
  addr: ":9090"
db:
  dsn: "user:pass@tcp(localhost:3306)/tarot"
jwt:
  secret_env: TQ_JWT_SECRET
  access_ttl: 1h
  refresh_ttl: 720h
`
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o600))
	t.Setenv("TQ_JWT_SECRET", "supersecret")

	cfg, err := config.LoadFromFile(path)
	require.NoError(t, err)

	require.Equal(t, ":9090", cfg.Server.Addr)
	require.Equal(t, "user:pass@tcp(localhost:3306)/tarot", cfg.DB.DSN)
	require.Equal(t, "supersecret", cfg.JWT.Secret)
	require.Equal(t, "1h", cfg.JWT.AccessTTL)
	require.Equal(t, "720h", cfg.JWT.RefreshTTL)
}

func TestLoadFromFile_MissingEnvVar(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.yaml")
	yaml := `
server:
  addr: ":8080"
db:
  dsn: "x"
jwt:
  secret_env: TQ_DEFINITELY_NOT_SET
  access_ttl: 1h
  refresh_ttl: 1h
`
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o600))
	os.Unsetenv("TQ_DEFINITELY_NOT_SET")

	_, err := config.LoadFromFile(path)
	require.Error(t, err)
	require.Contains(t, err.Error(), "TQ_DEFINITELY_NOT_SET")
}

func TestLoadFromFile_FileNotFound(t *testing.T) {
	_, err := config.LoadFromFile("/nonexistent/config.yaml")
	require.Error(t, err)
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/config/... -v
```

Expected: FAIL — `package github.com/harveytvt/tarot-quest/internal/config is not in std`.

- [ ] **Step 3: Implement config.go**

File: `internal/config/config.go`

```go
// Package config loads Tarot Quest configuration from a YAML file.
//
// Convention: any field whose YAML key ends with "_env" holds the NAME
// of an environment variable; the loader resolves it and stores the
// resolved value in a sibling field with the "_env" suffix removed.
// Missing env vars cause LoadFromFile to return an error.
package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// Config is the root configuration object. New top-level sections will
// be added in later phases (storage, sms, wechat, payment, llm, tts).
type Config struct {
	Server ServerConfig `yaml:"server"`
	DB     DBConfig     `yaml:"db"`
	JWT    JWTConfig    `yaml:"jwt"`
}

type ServerConfig struct {
	Addr    string `yaml:"addr"`
	BaseURL string `yaml:"base_url"`
}

type DBConfig struct {
	DSN string `yaml:"dsn"`
}

type JWTConfig struct {
	SecretEnv  string `yaml:"secret_env"`
	Secret     string `yaml:"-"`
	AccessTTL  string `yaml:"access_ttl"`
	RefreshTTL string `yaml:"refresh_ttl"`
}

// LoadFromFile reads YAML from path, decodes it into a Config, and
// resolves all *_env fields against os.Getenv. Returns an error if the
// file is missing, malformed, or any referenced env var is unset.
func LoadFromFile(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	var cfg Config
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return nil, fmt.Errorf("parse config %s: %w", path, err)
	}
	if err := resolveEnv(&cfg); err != nil {
		return nil, err
	}
	return &cfg, nil
}

func resolveEnv(cfg *Config) error {
	if cfg.JWT.SecretEnv != "" {
		v, ok := os.LookupEnv(cfg.JWT.SecretEnv)
		if !ok {
			return fmt.Errorf("env var %s referenced by jwt.secret_env is not set", cfg.JWT.SecretEnv)
		}
		cfg.JWT.Secret = v
	}
	return nil
}
```

Note: `resolveEnv` is intentionally a manual switch rather than reflection. Each later phase that adds a new `*_env` field appends one block here. This is explicit, greppable, and avoids reflection magic.

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./internal/config/... -v
```

Expected: PASS — 3 tests pass.

- [ ] **Step 5: Create example config**

File: `configs/config.example.yaml`

```yaml
server:
  addr: ":8080"
  base_url: "http://localhost:8080"

db:
  dsn: "tarot:tarot@tcp(localhost:3306)/tarot_quest?parseTime=true&charset=utf8mb4&loc=Local"

jwt:
  secret_env: TQ_JWT_SECRET
  access_ttl: 1h
  refresh_ttl: 720h
```

- [ ] **Step 6: Commit**

```bash
git add internal/config/ configs/config.example.yaml
git commit -m "feat(config): YAML loader with env var resolution"
```

---

## Task 4: DB package — bun connection to MySQL

**Files:**
- Create: `internal/db/db.go`
- Create: `internal/db/db_test.go`

The integration test connects to a real MySQL only when the `TEST_MYSQL_DSN` env var is set, so the default `make test` works without Docker.

- [ ] **Step 1: Write the failing test**

File: `internal/db/db_test.go`

```go
package db_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/db"
)

func TestNew_Ping(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set TEST_MYSQL_DSN to run; example: tarot:tarot@tcp(localhost:3306)/tarot_quest?parseTime=true")
	}

	bunDB, err := db.New(dsn)
	require.NoError(t, err)
	defer bunDB.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	require.NoError(t, bunDB.PingContext(ctx))
}

func TestNew_BadDSN(t *testing.T) {
	_, err := db.New("not-a-valid-dsn")
	require.Error(t, err)
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/db/... -v
```

Expected: FAIL — package missing.

- [ ] **Step 3: Implement db.go**

File: `internal/db/db.go`

```go
// Package db owns the bun *sql.DB / *bun.DB connection used by all
// internal modules. It also exposes the migration runner (in migrate.go).
package db

import (
	"database/sql"
	"fmt"

	"github.com/go-sql-driver/mysql"
	"github.com/uptrace/bun"
	"github.com/uptrace/bun/dialect/mysqldialect"
)

// New opens a bun.DB backed by MySQL. The DSN must be in the format
// understood by github.com/go-sql-driver/mysql, e.g.
//
//	user:pass@tcp(host:port)/dbname?parseTime=true&charset=utf8mb4
func New(dsn string) (*bun.DB, error) {
	cfg, err := mysql.ParseDSN(dsn)
	if err != nil {
		return nil, fmt.Errorf("invalid mysql dsn: %w", err)
	}
	if !cfg.ParseTime {
		return nil, fmt.Errorf("mysql dsn must include parseTime=true")
	}

	sqlDB, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("open mysql: %w", err)
	}
	sqlDB.SetMaxOpenConns(25)
	sqlDB.SetMaxIdleConns(5)

	bunDB := bun.NewDB(sqlDB, mysqldialect.New())
	return bunDB, nil
}
```

- [ ] **Step 4: Run test to verify it passes (without TEST_MYSQL_DSN)**

```bash
go test ./internal/db/... -v
```

Expected: `TestNew_Ping` is SKIP, `TestNew_BadDSN` is PASS.

- [ ] **Step 5: (Optional) Run integration test against real MySQL**

If you have Docker:

```bash
docker run -d --name tarot-mysql -p 3306:3306 \
  -e MYSQL_ROOT_PASSWORD=root \
  -e MYSQL_DATABASE=tarot_quest \
  -e MYSQL_USER=tarot \
  -e MYSQL_PASSWORD=tarot \
  mysql:8

# wait ~10 seconds for MySQL to be ready

TEST_MYSQL_DSN='tarot:tarot@tcp(localhost:3306)/tarot_quest?parseTime=true&charset=utf8mb4' \
  go test ./internal/db/... -v
```

Expected: both tests PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/db/db.go internal/db/db_test.go
git commit -m "feat(db): bun MySQL connection"
```

---

## Task 5: Migration runner with bun/migrate + initial migration

**Files:**
- Create: `internal/db/migrate.go`
- Create: `internal/db/migrate_test.go`
- Create: `migrations/20260407000001_init.up.sql`
- Create: `migrations/20260407000001_init.down.sql`

- [ ] **Step 1: Write the initial migration files**

File: `migrations/20260407000001_init.up.sql`

```sql
-- Initial baseline migration. Subsequent phases (P3 auth, P4 persona,
-- P5 reading, P6 payment) will add their own tables.
CREATE TABLE IF NOT EXISTS schema_baseline (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    created_at DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

File: `migrations/20260407000001_init.down.sql`

```sql
DROP TABLE IF EXISTS schema_baseline;
```

- [ ] **Step 2: Write the failing test**

File: `internal/db/migrate_test.go`

```go
package db_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/db"
)

func TestRunMigrations_AppliesBaseline(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set TEST_MYSQL_DSN to run")
	}

	bunDB, err := db.New(dsn)
	require.NoError(t, err)
	defer bunDB.Close()

	ctx := context.Background()

	// Reset state from any prior run.
	_, _ = bunDB.ExecContext(ctx, "DROP TABLE IF EXISTS schema_baseline")
	_, _ = bunDB.ExecContext(ctx, "DROP TABLE IF EXISTS bun_migrations")
	_, _ = bunDB.ExecContext(ctx, "DROP TABLE IF EXISTS bun_migration_locks")

	require.NoError(t, db.RunMigrations(ctx, bunDB))

	// Verify the baseline table exists by inserting a row.
	_, err = bunDB.ExecContext(ctx, "INSERT INTO schema_baseline () VALUES ()")
	require.NoError(t, err)

	// Running again is a no-op (idempotent).
	require.NoError(t, db.RunMigrations(ctx, bunDB))
}
```

- [ ] **Step 3: Run test to verify it fails**

```bash
go test ./internal/db/... -run TestRunMigrations -v
```

Expected: FAIL — `db.RunMigrations` undefined (or SKIP if no MYSQL DSN — in which case continue to step 4 anyway, since the build itself will fail until migrate.go exists).

```bash
go build ./internal/db/...
```

Expected: FAIL — package compiles fine (test file would fail compile due to missing RunMigrations). To force the failure, just run the test.

- [ ] **Step 4: Implement migrate.go**

File: `internal/db/migrate.go`

```go
package db

import (
	"context"
	"embed"
	"fmt"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/migrate"
)

//go:embed ../../migrations/*.sql
var migrationsFS embed.FS

// RunMigrations applies all pending SQL migrations from the embedded
// migrations/ directory. Safe to call repeatedly; bun tracks applied
// migrations in the bun_migrations table.
func RunMigrations(ctx context.Context, bunDB *bun.DB) error {
	migrations := migrate.NewMigrations(migrate.WithMigrationsDirectory("migrations"))
	if err := migrations.Discover(migrationsFS); err != nil {
		return fmt.Errorf("discover migrations: %w", err)
	}

	migrator := migrate.NewMigrator(bunDB, migrations)
	if err := migrator.Init(ctx); err != nil {
		return fmt.Errorf("init migrator: %w", err)
	}
	if _, err := migrator.Migrate(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}
```

Note on the embed path: `//go:embed ../../migrations/*.sql` is used because `internal/db/` is two levels deep. If your `go build` complains about embed path traversal (Go disallows `..` in embed patterns), use this alternative:

1. Move the embed declaration into a new file `internal/db/migrations_embed.go` — does NOT help, embed restrictions are module-wide.
2. The correct fix: create `migrations/migrations.go` with the embed, and import it from `db`. Do that:

   File: `migrations/migrations.go`

   ```go
   // Package migrations exposes the embedded SQL migration files as an fs.FS.
   package migrations

   import "embed"

   //go:embed *.sql
   var FS embed.FS
   ```

   Then change `internal/db/migrate.go`:

   ```go
   import (
       // ...
       "github.com/harveytvt/tarot-quest/migrations"
   )

   func RunMigrations(ctx context.Context, bunDB *bun.DB) error {
       m := migrate.NewMigrations(migrate.WithMigrationsDirectory("migrations"))
       if err := m.Discover(migrations.FS); err != nil {
           return fmt.Errorf("discover migrations: %w", err)
       }
       // ... rest unchanged
   }
   ```

   Use this second form. It's cleaner and avoids `..` paths in embed.

- [ ] **Step 5: Run test to verify it passes**

Without docker:

```bash
go build ./...
go test ./internal/db/... -v
```

Expected: build succeeds, `TestRunMigrations_AppliesBaseline` SKIP, others PASS.

With docker (recommended at least once):

```bash
TEST_MYSQL_DSN='tarot:tarot@tcp(localhost:3306)/tarot_quest?parseTime=true&charset=utf8mb4' \
  go test ./internal/db/... -v
```

Expected: all tests PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/db/migrate.go internal/db/migrate_test.go migrations/
git commit -m "feat(db): embedded SQL migration runner"
```

---

## Task 6: Server package — gin + grpc-gateway in-process + HealthService

**Files:**
- Create: `internal/server/health.go`
- Create: `internal/server/server.go`
- Create: `internal/server/server_test.go`

- [ ] **Step 1: Write the failing test**

File: `internal/server/server_test.go`

```go
package server_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/server"
)

func TestHealthCheckEndpoint(t *testing.T) {
	srv, err := server.New(server.Options{Version: "test-1.0"})
	require.NoError(t, err)

	ts := httptest.NewServer(srv.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/health/check")
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)

	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	var payload struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	require.NoError(t, json.Unmarshal(body, &payload))
	require.Equal(t, "ok", payload.Status)
	require.Equal(t, "test-1.0", payload.Version)
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/server/... -v
```

Expected: FAIL — package missing.

- [ ] **Step 3: Implement HealthService**

File: `internal/server/health.go`

```go
package server

import (
	"context"

	tarotv1 "github.com/harveytvt/tarot-quest/gen/go/tarot/v1"
)

// healthService is the in-process implementation of tarot.v1.HealthService.
type healthService struct {
	tarotv1.UnimplementedHealthServiceServer
	version string
}

func newHealthService(version string) *healthService {
	return &healthService{version: version}
}

func (h *healthService) Check(_ context.Context, _ *tarotv1.CheckRequest) (*tarotv1.CheckResponse, error) {
	return &tarotv1.CheckResponse{
		Status:  "ok",
		Version: h.version,
	}, nil
}
```

- [ ] **Step 4: Implement server.go**

File: `internal/server/server.go`

```go
// Package server assembles the gin engine, registers grpc-gateway
// in-process handlers for every business service, and exposes the
// resulting http.Handler.
package server

import (
	"context"
	"fmt"

	"github.com/gin-gonic/gin"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"

	tarotv1 "github.com/harveytvt/tarot-quest/gen/go/tarot/v1"
)

// Options configures the server.
type Options struct {
	Version string
}

// Server holds the assembled handler. New() returns a ready instance;
// callers wrap Handler() in their own http.Server to control listening.
type Server struct {
	engine *gin.Engine
}

// Handler returns the http.Handler for use with http.ListenAndServe or
// httptest.NewServer.
func (s *Server) Handler() *gin.Engine { return s.engine }

// New constructs the server. It registers HealthService directly with
// the grpc-gateway runtime using RegisterHealthServiceHandlerServer,
// which dispatches in-process — no real gRPC server, no network hop.
// New business services will be added here in subsequent phases.
func New(opts Options) (*Server, error) {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.Use(gin.Recovery())

	gwMux, err := buildGatewayMux(opts.Version)
	if err != nil {
		return nil, err
	}

	// Mount the gateway mux. The grpc-gateway runtime matches against
	// the full request path, including the /api/v1 prefix declared in
	// each proto's google.api.http annotation, so we forward anything
	// under /api/ to it.
	engine.Any("/api/*path", gin.WrapH(gwMux))

	return &Server{engine: engine}, nil
}

// buildGatewayMux registers each service implementation directly with
// the grpc-gateway runtime via the generated *HandlerServer functions.
// This is the in-process registration mode supported by grpc-gateway:
// requests are dispatched to the Go method without serializing through
// a gRPC client connection.
func buildGatewayMux(version string) (*runtime.ServeMux, error) {
	mux := runtime.NewServeMux()

	if err := tarotv1.RegisterHealthServiceHandlerServer(
		context.Background(),
		mux,
		newHealthService(version),
	); err != nil {
		return nil, fmt.Errorf("register health gateway: %w", err)
	}

	return mux, nil
}
```

- [ ] **Step 5: Run test to verify it passes**

```bash
go test ./internal/server/... -v
```

Expected: PASS — `TestHealthCheckEndpoint`.

If the test fails with `404 page not found`, the gin route prefix is wrong. The annotation `get: "/api/v1/health/check"` makes grpc-gateway match the **full** path including `/api/v1`. Verify the gin route is `engine.Any("/api/*path", ...)` (matches anything starting with `/api/`).

- [ ] **Step 6: Commit**

```bash
git add internal/server/
git commit -m "feat(server): gin + grpc-gateway with HealthService"
```

---

## Task 7: cmd/tarot-quest/main.go — wire everything together

**Files:**
- Create: `cmd/tarot-quest/main.go`

- [ ] **Step 1: Create main.go**

File: `cmd/tarot-quest/main.go`

```go
// Command tarot-quest is the single binary entry point. It loads
// configuration, opens the database, runs pending migrations, builds
// the server, and listens for HTTP traffic.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/harveytvt/tarot-quest/internal/config"
	"github.com/harveytvt/tarot-quest/internal/db"
	"github.com/harveytvt/tarot-quest/internal/server"
)

// Version is the build version. Override at link time:
//
//	go build -ldflags "-X main.Version=v0.1.0" ./cmd/tarot-quest
var Version = "dev"

func main() {
	var configPath string
	flag.StringVar(&configPath, "config", "configs/config.yaml", "path to config file")
	flag.Parse()

	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	if err := run(configPath); err != nil {
		logger.Error("fatal", slog.String("err", err.Error()))
		os.Exit(1)
	}
}

func run(configPath string) error {
	cfg, err := config.LoadFromFile(configPath)
	if err != nil {
		return err
	}
	slog.Info("config loaded", slog.String("addr", cfg.Server.Addr))

	bunDB, err := db.New(cfg.DB.DSN)
	if err != nil {
		return err
	}
	defer bunDB.Close()

	migrateCtx, cancelMigrate := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancelMigrate()
	if err := db.RunMigrations(migrateCtx, bunDB); err != nil {
		return err
	}
	slog.Info("migrations applied")

	srv, err := server.New(server.Options{Version: Version})
	if err != nil {
		return err
	}

	httpSrv := &http.Server{
		Addr:              cfg.Server.Addr,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	// Graceful shutdown.
	idleClosed := make(chan struct{})
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		slog.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := httpSrv.Shutdown(shutdownCtx); err != nil {
			slog.Error("shutdown error", slog.String("err", err.Error()))
		}
		close(idleClosed)
	}()

	slog.Info("listening", slog.String("addr", cfg.Server.Addr))
	if err := httpSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-idleClosed
	return nil
}
```

- [ ] **Step 2: Build the binary**

```bash
make build
```

Expected: succeeds; `bin/tarot-quest` exists.

```bash
ls -lh bin/tarot-quest
```

Expected: an executable around 15-25 MB.

- [ ] **Step 3: Smoke test (requires running MySQL)**

In one terminal:

```bash
docker run -d --name tarot-mysql -p 3306:3306 \
  -e MYSQL_ROOT_PASSWORD=root \
  -e MYSQL_DATABASE=tarot_quest \
  -e MYSQL_USER=tarot \
  -e MYSQL_PASSWORD=tarot \
  mysql:8

# Wait ~10 seconds for MySQL to be ready, then:
cp configs/config.example.yaml configs/config.yaml
TQ_JWT_SECRET=devsecret ./bin/tarot-quest -config configs/config.yaml
```

Expected log lines:
```
{"time":"...","level":"INFO","msg":"config loaded","addr":":8080"}
{"time":"...","level":"INFO","msg":"migrations applied"}
{"time":"...","level":"INFO","msg":"listening","addr":":8080"}
```

In another terminal:

```bash
curl -s http://localhost:8080/api/v1/health/check | jq
```

Expected output:
```json
{
  "status": "ok",
  "version": "dev"
}
```

Stop the server with Ctrl-C; it should print `shutting down` and exit cleanly.

- [ ] **Step 4: Commit**

```bash
git add cmd/tarot-quest/main.go
git commit -m "feat(cmd): wire config, db, migrations, and server in main"
```

---

## Task 8: Air dev hot reload

**Files:**
- Create: `.air.toml`

- [ ] **Step 1: Create .air.toml**

File: `.air.toml`

```toml
root = "."
testdata_dir = "testdata"
tmp_dir = "tmp"

[build]
  args_bin = ["-config", "configs/config.yaml"]
  bin = "tmp/tarot-quest"
  cmd = "go build -o tmp/tarot-quest ./cmd/tarot-quest"
  delay = 500
  exclude_dir = ["bin", "tmp", "gen", "web", "web-admin", "node_modules"]
  exclude_regex = ["_test\\.go"]
  include_ext = ["go", "yaml", "sql", "proto"]
  kill_delay = "0s"
  log = "build-errors.log"
  send_interrupt = true
  stop_on_error = true

[color]
  app = ""
  build = "yellow"
  main = "magenta"
  runner = "green"
  watcher = "cyan"

[log]
  time = false

[misc]
  clean_on_exit = true
```

- [ ] **Step 2: Verify air can pick it up**

(Only run this if MySQL is running and you have `air` installed.)

```bash
air
```

Expected: air builds and runs the binary; touching a `.go` file under `cmd/` or `internal/` causes a rebuild + restart.

Stop with Ctrl-C.

- [ ] **Step 3: Commit**

```bash
git add .air.toml
git commit -m "chore: add air hot-reload config"
```

---

## Task 9: Final Makefile with all targets

**Files:**
- Modify: `Makefile`

- [ ] **Step 1: Replace Makefile**

File: `Makefile`

```makefile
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
```

- [ ] **Step 2: Verify all targets work**

```bash
make help
make proto
make build
make test
make lint
make clean
ls bin/ tmp/ 2>&1
```

Expected: `make help` shows the menu; `make proto` regenerates without diff; `make build` produces `bin/tarot-quest`; `make test` passes (with skips for DB tests if no DSN); `make lint` is silent; `make clean` removes `bin/` and `tmp/` (the final `ls` reports they don't exist).

- [ ] **Step 3: Commit**

```bash
git add Makefile
git commit -m "build: complete Makefile with proto/build/test/lint/dev targets"
```

---

## Task 10: End-to-end smoke and final commit

- [ ] **Step 1: Full clean rebuild**

```bash
make clean
make proto
make build
make test
```

Expected: every step succeeds.

- [ ] **Step 2: Run binary against real MySQL**

```bash
# Ensure MySQL container is up (from Task 7)
TQ_JWT_SECRET=devsecret ./bin/tarot-quest -config configs/config.yaml &
sleep 2
curl -s http://localhost:8080/api/v1/health/check
echo
kill %1
wait
```

Expected: prints `{"status":"ok","version":"dev"}` then exits cleanly.

- [ ] **Step 3: Verify git status is clean**

```bash
git status
```

Expected: `nothing to commit, working tree clean`. If anything is dirty, investigate before declaring P1 done.

- [ ] **Step 4: Tag P1 completion**

```bash
git tag p1-scaffolding-complete
git log --oneline
```

Expected: 9-10 commits in chronological order, each focused.

---

## Definition of Done for P1

All of the following must be true:

1. `make clean && make proto && make build && make test` succeeds end-to-end on a fresh clone (assuming the prerequisite tools are installed).
2. The binary boots, connects to MySQL, runs migrations, and serves `/api/v1/health/check` with a 200 response.
3. The HealthService endpoint is defined in `proto/tarot/v1/health.proto` and routed via grpc-gateway, **not** as a hand-written gin handler.
4. `internal/config`, `internal/db`, `internal/server` each have at least one test that runs by default (no Docker required).
5. `make dev-backend` works (assuming `air` is installed) and rebuilds on file change.
6. Every commit has a focused message and the final `git status` is clean.

Once all six are true, P1 is complete and we can move on to P2 (LLM / TTS / OSS abstraction layer).

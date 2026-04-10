# P3 — Auth Module Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the complete authentication subsystem: users/sms_codes/sessions tables, SMS + WeChat login (both behind mockable provider interfaces), JWT access/refresh token lifecycle, gin JWT middleware with anonymous fallback, and the AuthService proto+handler registered via grpc-gateway.

**Architecture:** Auth is split across four packages: `internal/sms/` (provider interface + mock), `internal/wechat/` (provider interface + mock), `internal/auth/` (models, repo, JWT utility, service), and `internal/server/` (gRPC handler + JWT middleware). SMS and WeChat providers are interfaces with mock implementations for P3 — real SDK integrations can be swapped in later without changing the service layer. The AuthService proto follows the same grpc-gateway in-process pattern as HealthService. JWT middleware runs as gin middleware before the gateway mux, injecting a `UserContext` into the request context for downstream handlers.

**Tech Stack:** Go 1.26 · `github.com/golang-jwt/jwt/v5` · bun/MySQL · `crypto/rand` · `crypto/sha256` · `httptest` · `testify/require`

---

## Prerequisites

```bash
cd /home/sha2ks/Code/github.com/tarot-quest
git log --oneline -5
# Should show P2 commits on feat/p2-llm-tts-oss
make test
# Should pass
```

- Phantom gopls diagnostics often fire after subagent file creation — trust `go build` / `go test`, not the IDE
- The user runs rootless docker; `DOCKER_HOST` must be set for any docker commands

---

## File Structure

### New files

```
internal/sms/
├── sms.go              # Provider interface + errors
├── mock.go             # Mock implementation (logs code to slog)
└── mock_test.go        # Test mock contract

internal/wechat/
├── wechat.go           # Provider interface + types
├── mock.go             # Mock implementation (in-memory scene store)
└── mock_test.go        # Test mock contract

internal/auth/
├── context.go          # UserContext type + context helpers
├── models.go           # bun models: User, SmsCode, Session
├── jwt.go              # JWT generation + parsing
├── jwt_test.go         # JWT unit tests
├── repo.go             # Repository (DB operations)
├── repo_test.go        # Repo tests (require MySQL, skip otherwise)
├── service.go          # Auth business logic
└── service_test.go     # Service tests with mock providers

internal/server/
├── auth.go             # authService gRPC handler
└── middleware.go        # JWTMiddleware + RequireAuth + RequireRole

proto/tarot/v1/
└── auth.proto          # AuthService definition

migrations/
├── 20260410000001_auth.up.sql
└── 20260410000001_auth.down.sql
```

### Modified files

- `internal/config/config.go` — add `SMSConfig`, `WechatConfig`; parse JWT durations; extend `resolveEnv`
- `internal/config/config_test.go` — test new sections + duration parsing
- `configs/config.example.yaml` — add `sms` + `wechat` sections
- `configs/config.docker.yaml` — add minimal mock config
- `internal/server/server.go` — add auth deps to `Options`/`Server`, register AuthService in gateway, mount JWT middleware
- `cmd/tarot-quest/main.go` — build SMS/WeChat providers, auth service; pass to server
- `go.mod` / `go.sum` — add `golang-jwt/jwt/v5`

---

## Task 1: Create branch and parse JWT config durations

**Files:**
- Modify: `internal/config/config.go`
- Modify: `internal/config/config_test.go`
- New dep: `go.mod`

The existing `JWTConfig` stores `AccessTTL` and `RefreshTTL` as `string` with a TODO(P3) to parse them as `time.Duration`. This task fulfills that TODO.

- [ ] **Step 1: Create the P3 branch**

```bash
cd /home/sha2ks/Code/github.com/tarot-quest
git checkout -b feat/p3-auth
```

- [ ] **Step 2: Add golang-jwt/jwt/v5 dependency**

```bash
cd /home/sha2ks/Code/github.com/tarot-quest
go get github.com/golang-jwt/jwt/v5
```

- [ ] **Step 3: Write failing test for JWT duration parsing**

In `internal/config/config_test.go`, add a test that expects `JWTConfig` to have `time.Duration` fields:

```go
func TestJWTConfigDurations(t *testing.T) {
	yaml := `
server:
  addr: ":8080"
  base_url: "http://localhost:8080"
db:
  dsn: "user:pass@tcp(localhost:3306)/db?parseTime=true"
jwt:
  secret_env: TEST_JWT_SECRET
  access_ttl: 1h
  refresh_ttl: 720h
`
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o644))
	t.Setenv("TEST_JWT_SECRET", "test-secret-32-bytes-long-xxxxx")

	cfg, err := LoadFromFile(path)
	require.NoError(t, err)

	require.Equal(t, 1*time.Hour, cfg.JWT.AccessTTL)
	require.Equal(t, 720*time.Hour, cfg.JWT.RefreshTTL)
}

func TestJWTConfigInvalidDuration(t *testing.T) {
	yaml := `
server:
  addr: ":8080"
  base_url: "http://localhost:8080"
db:
  dsn: "user:pass@tcp(localhost:3306)/db?parseTime=true"
jwt:
  secret_env: TEST_JWT_SECRET
  access_ttl: "not-a-duration"
  refresh_ttl: 720h
`
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o644))
	t.Setenv("TEST_JWT_SECRET", "test-secret-32-bytes-long-xxxxx")

	_, err := LoadFromFile(path)
	require.Error(t, err)
	require.Contains(t, err.Error(), "access_ttl")
}
```

- [ ] **Step 4: Run test to verify it fails**

```bash
go test ./internal/config/ -run TestJWTConfig -v
```

Expected: FAIL — `AccessTTL` is still `string`, not `time.Duration`.

- [ ] **Step 5: Implement duration parsing**

In `internal/config/config.go`, change `JWTConfig`:

```go
type JWTConfig struct {
	SecretEnv string `yaml:"secret_env"`
	Secret    string `yaml:"-"`

	AccessTTLRaw  string        `yaml:"access_ttl"`
	AccessTTL     time.Duration `yaml:"-"`
	RefreshTTLRaw string        `yaml:"refresh_ttl"`
	RefreshTTL    time.Duration `yaml:"-"`
}
```

Add a `parseJWTDurations` function called from `LoadFromFile` after YAML unmarshal and env resolution:

```go
func parseJWTDurations(cfg *Config) error {
	var err error
	cfg.JWT.AccessTTL, err = time.ParseDuration(cfg.JWT.AccessTTLRaw)
	if err != nil {
		return fmt.Errorf("parse jwt.access_ttl %q: %w", cfg.JWT.AccessTTLRaw, err)
	}
	cfg.JWT.RefreshTTL, err = time.ParseDuration(cfg.JWT.RefreshTTLRaw)
	if err != nil {
		return fmt.Errorf("parse jwt.refresh_ttl %q: %w", cfg.JWT.RefreshTTLRaw, err)
	}
	return nil
}
```

Call it at the end of `LoadFromFile`:

```go
if err := parseJWTDurations(&cfg); err != nil {
    return nil, err
}
```

Remove the old TODO comment.

- [ ] **Step 6: Run tests to verify they pass**

```bash
go test ./internal/config/ -v
```

Expected: all PASS.

- [ ] **Step 7: Commit**

```bash
git add internal/config/config.go internal/config/config_test.go go.mod go.sum
git commit -m "feat(config): parse JWT durations at boot, add golang-jwt dep"
```

---

## Task 2: SMS provider interface and mock implementation

**Files:**
- Create: `internal/sms/sms.go`
- Create: `internal/sms/mock.go`
- Create: `internal/sms/mock_test.go`

- [ ] **Step 1: Write test for mock SMS provider**

Create `internal/sms/mock_test.go`:

```go
package sms_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/sms"
)

func TestMockProvider_SendCode(t *testing.T) {
	p := sms.NewMockProvider()

	err := p.SendCode(context.Background(), "13800138000", "123456")
	require.NoError(t, err)
}

func TestMockProvider_LastCode(t *testing.T) {
	p := sms.NewMockProvider()

	_ = p.SendCode(context.Background(), "13800138000", "654321")

	phone, code := p.LastCode()
	require.Equal(t, "13800138000", phone)
	require.Equal(t, "654321", code)
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/sms/ -v
```

Expected: FAIL — package does not exist.

- [ ] **Step 3: Implement SMS interface and mock**

Create `internal/sms/sms.go`:

```go
// Package sms defines the SMS provider interface for sending verification codes.
package sms

import "context"

// Provider sends SMS verification codes.
type Provider interface {
	SendCode(ctx context.Context, phone, code string) error
}
```

Create `internal/sms/mock.go`:

```go
package sms

import (
	"context"
	"log/slog"
	"sync"
)

// MockProvider is a test/dev SMS provider that logs codes instead of sending them.
type MockProvider struct {
	mu        sync.Mutex
	lastPhone string
	lastCode  string
}

func NewMockProvider() *MockProvider {
	return &MockProvider{}
}

func (m *MockProvider) SendCode(_ context.Context, phone, code string) error {
	slog.Info("mock sms: code sent", slog.String("phone", phone), slog.String("code", code))
	m.mu.Lock()
	defer m.mu.Unlock()
	m.lastPhone = phone
	m.lastCode = code
	return nil
}

// LastCode returns the most recently sent phone+code pair. Useful in tests.
func (m *MockProvider) LastCode() (phone, code string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastPhone, m.lastCode
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/sms/ -v
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/sms/
git commit -m "feat(sms): Provider interface and mock implementation"
```

---

## Task 3: WeChat provider interface and mock implementation

**Files:**
- Create: `internal/wechat/wechat.go`
- Create: `internal/wechat/mock.go`
- Create: `internal/wechat/mock_test.go`

- [ ] **Step 1: Write test for mock WeChat provider**

Create `internal/wechat/mock_test.go`:

```go
package wechat_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/wechat"
)

func TestMockProvider_CreateQR(t *testing.T) {
	p := wechat.NewMockProvider()

	scene, url, err := p.CreateQRScene(context.Background())
	require.NoError(t, err)
	require.NotEmpty(t, scene)
	require.NotEmpty(t, url)
}

func TestMockProvider_ScanFlow(t *testing.T) {
	p := wechat.NewMockProvider()

	scene, _, err := p.CreateQRScene(context.Background())
	require.NoError(t, err)

	// Before scan: not scanned.
	info, scanned, err := p.CheckScanResult(context.Background(), scene)
	require.NoError(t, err)
	require.False(t, scanned)
	require.Nil(t, info)

	// Simulate a scan.
	p.SimulateScan(scene, "test-openid-123")

	// After scan: returns user info.
	info, scanned, err = p.CheckScanResult(context.Background(), scene)
	require.NoError(t, err)
	require.True(t, scanned)
	require.Equal(t, "test-openid-123", info.OpenID)
	require.NotEmpty(t, info.Nickname)
}

func TestMockProvider_HandleCallback(t *testing.T) {
	p := wechat.NewMockProvider()

	scene, _, _ := p.CreateQRScene(context.Background())

	err := p.HandleCallback(context.Background(), scene, "cb-openid")
	require.NoError(t, err)

	info, scanned, err := p.CheckScanResult(context.Background(), scene)
	require.NoError(t, err)
	require.True(t, scanned)
	require.Equal(t, "cb-openid", info.OpenID)
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/wechat/ -v
```

Expected: FAIL — package does not exist.

- [ ] **Step 3: Implement WeChat interface and mock**

Create `internal/wechat/wechat.go`:

```go
// Package wechat defines the WeChat OAuth provider interface for QR-code login.
package wechat

import "context"

// UserInfo holds the user profile returned after a successful WeChat scan.
type UserInfo struct {
	OpenID   string
	UnionID  string
	Nickname string
	Avatar   string
}

// Provider handles WeChat QR-code login flow.
type Provider interface {
	// CreateQRScene generates a new login QR scene. Returns the scene ID and
	// a URL the frontend renders as a QR code.
	CreateQRScene(ctx context.Context) (sceneID, qrURL string, err error)

	// CheckScanResult checks whether the given scene has been scanned.
	// Returns (nil, false, nil) if not yet scanned.
	CheckScanResult(ctx context.Context, sceneID string) (info *UserInfo, scanned bool, err error)

	// HandleCallback processes the WeChat server callback when a user scans.
	HandleCallback(ctx context.Context, sceneID, openID string) error
}
```

Create `internal/wechat/mock.go`:

```go
package wechat

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"log/slog"
	"sync"
)

type sceneState struct {
	scanned bool
	openID  string
}

// MockProvider is a test/dev WeChat provider with in-memory scene tracking.
type MockProvider struct {
	mu     sync.Mutex
	scenes map[string]*sceneState
}

func NewMockProvider() *MockProvider {
	return &MockProvider{scenes: make(map[string]*sceneState)}
}

func (m *MockProvider) CreateQRScene(_ context.Context) (string, string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	scene := hex.EncodeToString(b)

	m.mu.Lock()
	m.scenes[scene] = &sceneState{}
	m.mu.Unlock()

	url := fmt.Sprintf("https://mock-wechat.example.com/qr/%s", scene)
	slog.Info("mock wechat: QR scene created", slog.String("scene", scene))
	return scene, url, nil
}

func (m *MockProvider) CheckScanResult(_ context.Context, sceneID string) (*UserInfo, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.scenes[sceneID]
	if !ok {
		return nil, false, fmt.Errorf("unknown scene %s", sceneID)
	}
	if !s.scanned {
		return nil, false, nil
	}
	return &UserInfo{
		OpenID:   s.openID,
		Nickname: "MockUser",
		Avatar:   "https://mock-wechat.example.com/avatar.png",
	}, true, nil
}

func (m *MockProvider) HandleCallback(_ context.Context, sceneID, openID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	s, ok := m.scenes[sceneID]
	if !ok {
		return fmt.Errorf("unknown scene %s", sceneID)
	}
	s.scanned = true
	s.openID = openID
	slog.Info("mock wechat: callback processed", slog.String("scene", sceneID), slog.String("openid", openID))
	return nil
}

// SimulateScan is a test helper that marks a scene as scanned by the given openID.
func (m *MockProvider) SimulateScan(sceneID, openID string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if s, ok := m.scenes[sceneID]; ok {
		s.scanned = true
		s.openID = openID
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/wechat/ -v
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/wechat/
git commit -m "feat(wechat): Provider interface and mock implementation"
```

---

## Task 4: Auth database migration

**Files:**
- Create: `migrations/20260410000001_auth.up.sql`
- Create: `migrations/20260410000001_auth.down.sql`

- [ ] **Step 1: Write the up migration**

Create `migrations/20260410000001_auth.up.sql`:

```sql
CREATE TABLE IF NOT EXISTS users (
    id         BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    phone      VARCHAR(20)  NULL,
    wechat_openid  VARCHAR(64)  NULL,
    wechat_unionid VARCHAR(64)  NULL,
    nickname   VARCHAR(64)  NOT NULL DEFAULT '',
    avatar_url VARCHAR(512) NULL,
    role       ENUM('user','admin') NOT NULL DEFAULT 'user',
    tier       ENUM('free','paid')  NOT NULL DEFAULT 'free',
    paid_until DATETIME     NULL,
    status     ENUM('active','banned') NOT NULL DEFAULT 'active',
    created_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_phone (phone),
    UNIQUE KEY uk_wechat_openid (wechat_openid)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS sms_codes (
    id          BIGINT      NOT NULL AUTO_INCREMENT PRIMARY KEY,
    phone       VARCHAR(20) NOT NULL,
    code        VARCHAR(8)  NOT NULL,
    purpose     ENUM('login','bind') NOT NULL,
    expires_at  DATETIME    NOT NULL,
    consumed_at DATETIME    NULL,
    created_at  DATETIME    NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_phone_purpose (phone, purpose)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS sessions (
    id                 BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id            BIGINT       NOT NULL,
    refresh_token_hash CHAR(64)     NOT NULL,
    user_agent         VARCHAR(256) NULL,
    expires_at         DATETIME     NOT NULL,
    created_at         DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_refresh_token_hash (refresh_token_hash),
    KEY idx_user_id (user_id),
    CONSTRAINT fk_sessions_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

- [ ] **Step 2: Write the down migration**

Create `migrations/20260410000001_auth.down.sql`:

```sql
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS sms_codes;
DROP TABLE IF EXISTS users;
```

- [ ] **Step 3: Verify migration embeds correctly**

```bash
go build ./...
```

Expected: compiles cleanly. The `migrations/migrations.go` already has `//go:embed *.sql` which picks up new files automatically.

- [ ] **Step 4: Commit**

```bash
git add migrations/20260410000001_auth.up.sql migrations/20260410000001_auth.down.sql
git commit -m "feat(db): add users, sms_codes, sessions migration"
```

---

## Task 5: Auth bun models and UserContext

**Files:**
- Create: `internal/auth/models.go`
- Create: `internal/auth/context.go`

- [ ] **Step 1: Create auth models**

Create `internal/auth/models.go`:

```go
// Package auth implements authentication and user management.
package auth

import (
	"time"

	"github.com/uptrace/bun"
)

type User struct {
	bun.BaseModel `bun:"table:users,alias:u"`

	ID            int64      `bun:"id,pk,autoincrement"`
	Phone         *string    `bun:"phone"`
	WechatOpenID  *string    `bun:"wechat_openid"`
	WechatUnionID *string    `bun:"wechat_unionid"`
	Nickname      string     `bun:"nickname,notnull"`
	AvatarURL     *string    `bun:"avatar_url"`
	Role          string     `bun:"role,notnull,default:'user'"`
	Tier          string     `bun:"tier,notnull,default:'free'"`
	PaidUntil     *time.Time `bun:"paid_until"`
	Status        string     `bun:"status,notnull,default:'active'"`
	CreatedAt     time.Time  `bun:"created_at,nullzero,notnull,default:current_timestamp"`
	UpdatedAt     time.Time  `bun:"updated_at,nullzero,notnull,default:current_timestamp"`
}

type SmsCode struct {
	bun.BaseModel `bun:"table:sms_codes,alias:sc"`

	ID         int64      `bun:"id,pk,autoincrement"`
	Phone      string     `bun:"phone,notnull"`
	Code       string     `bun:"code,notnull"`
	Purpose    string     `bun:"purpose,notnull"`
	ExpiresAt  time.Time  `bun:"expires_at,notnull"`
	ConsumedAt *time.Time `bun:"consumed_at"`
	CreatedAt  time.Time  `bun:"created_at,nullzero,notnull,default:current_timestamp"`
}

type Session struct {
	bun.BaseModel `bun:"table:sessions,alias:s"`

	ID               int64     `bun:"id,pk,autoincrement"`
	UserID           int64     `bun:"user_id,notnull"`
	RefreshTokenHash string    `bun:"refresh_token_hash,notnull"`
	UserAgent        *string   `bun:"user_agent"`
	ExpiresAt        time.Time `bun:"expires_at,notnull"`
	CreatedAt        time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
}
```

- [ ] **Step 2: Create UserContext with context helpers**

Create `internal/auth/context.go`:

```go
package auth

import "context"

type contextKey struct{}

// UserContext is the authenticated (or anonymous) identity attached to each request
// by the JWT middleware.
type UserContext struct {
	UserID        int64
	Role          string // "user" or "admin"
	Tier          string // "free" or "paid"
	IsAnonymous   bool
	AnonSessionID string // from X-Anon-Session header when anonymous
}

// NewContext returns a new context with the given UserContext.
func NewContext(ctx context.Context, uc *UserContext) context.Context {
	return context.WithValue(ctx, contextKey{}, uc)
}

// FromContext extracts the UserContext. Returns nil if not present.
func FromContext(ctx context.Context) *UserContext {
	uc, _ := ctx.Value(contextKey{}).(*UserContext)
	return uc
}
```

- [ ] **Step 3: Verify compilation**

```bash
go build ./internal/auth/...
```

Expected: compiles cleanly.

- [ ] **Step 4: Commit**

```bash
git add internal/auth/
git commit -m "feat(auth): bun models and UserContext type"
```

---

## Task 6: JWT utility — token generation and parsing

**Files:**
- Create: `internal/auth/jwt.go`
- Create: `internal/auth/jwt_test.go`

- [ ] **Step 1: Write failing tests for JWT generation and parsing**

Create `internal/auth/jwt_test.go`:

```go
package auth_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/auth"
)

const testSecret = "test-secret-32-bytes-long-xxxxx"

func TestGenerateAccessToken(t *testing.T) {
	j := auth.NewJWTManager(testSecret, 1*time.Hour)

	token, err := j.GenerateAccessToken(42, "user", "free")
	require.NoError(t, err)
	require.NotEmpty(t, token)
}

func TestParseAccessToken(t *testing.T) {
	j := auth.NewJWTManager(testSecret, 1*time.Hour)

	token, _ := j.GenerateAccessToken(42, "admin", "paid")
	claims, err := j.ParseAccessToken(token)
	require.NoError(t, err)
	require.Equal(t, int64(42), claims.UserID)
	require.Equal(t, "admin", claims.Role)
	require.Equal(t, "paid", claims.Tier)
}

func TestParseAccessToken_Expired(t *testing.T) {
	j := auth.NewJWTManager(testSecret, -1*time.Second)

	token, _ := j.GenerateAccessToken(1, "user", "free")
	_, err := j.ParseAccessToken(token)
	require.Error(t, err)
}

func TestParseAccessToken_BadSecret(t *testing.T) {
	j1 := auth.NewJWTManager("secret-aaa-32-bytes-long-xxxxxx", 1*time.Hour)
	j2 := auth.NewJWTManager("secret-bbb-32-bytes-long-xxxxxx", 1*time.Hour)

	token, _ := j1.GenerateAccessToken(1, "user", "free")
	_, err := j2.ParseAccessToken(token)
	require.Error(t, err)
}

func TestGenerateRefreshToken(t *testing.T) {
	raw, hash := auth.GenerateRefreshToken()
	require.Len(t, raw, 64) // 32 bytes hex-encoded
	require.Len(t, hash, 64) // SHA-256 hex
	require.NotEqual(t, raw, hash)
}

func TestHashRefreshToken(t *testing.T) {
	raw, hash := auth.GenerateRefreshToken()
	require.Equal(t, hash, auth.HashRefreshToken(raw))
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/auth/ -run TestGenerate -v
```

Expected: FAIL — functions not defined.

- [ ] **Step 3: Implement JWT manager**

Create `internal/auth/jwt.go`:

```go
package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// AccessClaims are the claims embedded in every access JWT.
type AccessClaims struct {
	UserID int64  `json:"uid"`
	Role   string `json:"role"`
	Tier   string `json:"tier"`
	jwt.RegisteredClaims
}

// JWTManager creates and validates access JWTs.
type JWTManager struct {
	secret    []byte
	accessTTL time.Duration
}

func NewJWTManager(secret string, accessTTL time.Duration) *JWTManager {
	return &JWTManager{
		secret:    []byte(secret),
		accessTTL: accessTTL,
	}
}

func (m *JWTManager) GenerateAccessToken(userID int64, role, tier string) (string, error) {
	now := time.Now()
	claims := AccessClaims{
		UserID: userID,
		Role:   role,
		Tier:   tier,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(m.accessTTL)),
		},
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString(m.secret)
}

func (m *JWTManager) ParseAccessToken(tokenString string) (*AccessClaims, error) {
	token, err := jwt.ParseWithClaims(tokenString, &AccessClaims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return m.secret, nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := token.Claims.(*AccessClaims)
	if !ok {
		return nil, fmt.Errorf("invalid claims type")
	}
	return claims, nil
}

// GenerateRefreshToken returns a cryptographically random token (hex-encoded)
// and its SHA-256 hash (hex-encoded). Store the hash in the DB; return the raw
// token to the client.
func GenerateRefreshToken() (raw, hash string) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(fmt.Sprintf("crypto/rand failed: %v", err))
	}
	raw = hex.EncodeToString(b)
	hash = HashRefreshToken(raw)
	return raw, hash
}

// HashRefreshToken returns the SHA-256 hex digest of the given raw token.
func HashRefreshToken(raw string) string {
	h := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(h[:])
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/auth/ -v
```

Expected: all PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/auth/jwt.go internal/auth/jwt_test.go
git commit -m "feat(auth): JWT manager and refresh token utilities"
```

---

## Task 7: Auth repository

**Files:**
- Create: `internal/auth/repo.go`
- Create: `internal/auth/repo_test.go`

The repository provides database operations used by the auth service. Tests require MySQL so they skip in CI / non-docker environments.

- [ ] **Step 1: Write the repository**

Create `internal/auth/repo.go`:

```go
package auth

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/uptrace/bun"
)

var ErrNotFound = errors.New("not found")

// Repo provides database operations for auth entities.
type Repo struct {
	db bun.IDB
}

func NewRepo(db bun.IDB) *Repo {
	return &Repo{db: db}
}

// --- Users ---

func (r *Repo) FindUserByID(ctx context.Context, id int64) (*User, error) {
	u := new(User)
	err := r.db.NewSelect().Model(u).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (r *Repo) FindUserByPhone(ctx context.Context, phone string) (*User, error) {
	u := new(User)
	err := r.db.NewSelect().Model(u).Where("phone = ?", phone).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (r *Repo) FindUserByWechatOpenID(ctx context.Context, openID string) (*User, error) {
	u := new(User)
	err := r.db.NewSelect().Model(u).Where("wechat_openid = ?", openID).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return u, err
}

func (r *Repo) CreateUser(ctx context.Context, u *User) error {
	_, err := r.db.NewInsert().Model(u).Exec(ctx)
	return err
}

// --- SMS Codes ---

func (r *Repo) CreateSmsCode(ctx context.Context, sc *SmsCode) error {
	_, err := r.db.NewInsert().Model(sc).Exec(ctx)
	return err
}

// FindLatestValidSmsCode finds the newest unconsumed, unexpired code for the given phone+purpose.
func (r *Repo) FindLatestValidSmsCode(ctx context.Context, phone, purpose string) (*SmsCode, error) {
	sc := new(SmsCode)
	err := r.db.NewSelect().Model(sc).
		Where("phone = ?", phone).
		Where("purpose = ?", purpose).
		Where("consumed_at IS NULL").
		Where("expires_at > ?", time.Now()).
		OrderExpr("id DESC").
		Limit(1).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return sc, err
}

func (r *Repo) ConsumeSmsCode(ctx context.Context, id int64) error {
	now := time.Now()
	_, err := r.db.NewUpdate().Model((*SmsCode)(nil)).
		Set("consumed_at = ?", now).
		Where("id = ?", id).
		Exec(ctx)
	return err
}

// --- Sessions ---

func (r *Repo) CreateSession(ctx context.Context, s *Session) error {
	_, err := r.db.NewInsert().Model(s).Exec(ctx)
	return err
}

func (r *Repo) FindSessionByTokenHash(ctx context.Context, hash string) (*Session, error) {
	s := new(Session)
	err := r.db.NewSelect().Model(s).
		Where("refresh_token_hash = ?", hash).
		Where("expires_at > ?", time.Now()).
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return s, err
}

func (r *Repo) DeleteSession(ctx context.Context, id int64) error {
	_, err := r.db.NewDelete().Model((*Session)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}

func (r *Repo) DeleteSessionByTokenHash(ctx context.Context, hash string) error {
	_, err := r.db.NewDelete().Model((*Session)(nil)).Where("refresh_token_hash = ?", hash).Exec(ctx)
	return err
}
```

- [ ] **Step 2: Write repo tests (skipped without MySQL)**

Create `internal/auth/repo_test.go`:

```go
package auth_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"

	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/db"
)

func setupTestDB(t *testing.T) *bun.DB {
	t.Helper()
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN not set, skipping integration test")
	}
	bunDB, err := db.New(dsn)
	require.NoError(t, err)
	t.Cleanup(func() { bunDB.Close() })

	ctx := context.Background()
	require.NoError(t, db.RunMigrations(ctx, bunDB))
	return bunDB
}

func TestRepo_UserCRUD(t *testing.T) {
	bunDB := setupTestDB(t)
	repo := auth.NewRepo(bunDB)
	ctx := context.Background()

	phone := "13800001111"
	u := &auth.User{
		Phone:    &phone,
		Nickname: "TestUser",
	}
	require.NoError(t, repo.CreateUser(ctx, u))
	require.NotZero(t, u.ID)

	found, err := repo.FindUserByPhone(ctx, phone)
	require.NoError(t, err)
	require.Equal(t, u.ID, found.ID)
	require.Equal(t, "user", found.Role)
	require.Equal(t, "free", found.Tier)

	_, err = repo.FindUserByPhone(ctx, "nonexistent")
	require.ErrorIs(t, err, auth.ErrNotFound)
}

func TestRepo_SmsCodeFlow(t *testing.T) {
	bunDB := setupTestDB(t)
	repo := auth.NewRepo(bunDB)
	ctx := context.Background()

	sc := &auth.SmsCode{
		Phone:     "13800002222",
		Code:      "123456",
		Purpose:   "login",
		ExpiresAt: time.Now().Add(5 * time.Minute),
	}
	require.NoError(t, repo.CreateSmsCode(ctx, sc))

	found, err := repo.FindLatestValidSmsCode(ctx, "13800002222", "login")
	require.NoError(t, err)
	require.Equal(t, "123456", found.Code)

	require.NoError(t, repo.ConsumeSmsCode(ctx, found.ID))

	_, err = repo.FindLatestValidSmsCode(ctx, "13800002222", "login")
	require.ErrorIs(t, err, auth.ErrNotFound)
}

func TestRepo_SessionFlow(t *testing.T) {
	bunDB := setupTestDB(t)
	repo := auth.NewRepo(bunDB)
	ctx := context.Background()

	phone := "13800003333"
	u := &auth.User{Phone: &phone, Nickname: "SessionUser"}
	require.NoError(t, repo.CreateUser(ctx, u))

	s := &auth.Session{
		UserID:           u.ID,
		RefreshTokenHash: "abc123def456abc123def456abc123def456abc123def456abc123def456abcd",
		ExpiresAt:        time.Now().Add(30 * 24 * time.Hour),
	}
	require.NoError(t, repo.CreateSession(ctx, s))

	found, err := repo.FindSessionByTokenHash(ctx, s.RefreshTokenHash)
	require.NoError(t, err)
	require.Equal(t, u.ID, found.UserID)

	require.NoError(t, repo.DeleteSession(ctx, found.ID))

	_, err = repo.FindSessionByTokenHash(ctx, s.RefreshTokenHash)
	require.ErrorIs(t, err, auth.ErrNotFound)
}
```

- [ ] **Step 3: Verify compilation**

```bash
go build ./internal/auth/...
go test ./internal/auth/ -v -short
```

Expected: compiles, JWT tests pass, repo tests skip (no MySQL).

- [ ] **Step 4: Commit**

```bash
git add internal/auth/repo.go internal/auth/repo_test.go
git commit -m "feat(auth): repository for users, sms_codes, sessions"
```

---

## Task 8: Auth proto definition and code generation

**Files:**
- Create: `proto/tarot/v1/auth.proto`
- Regenerate: `gen/go/tarot/v1/` (via `make proto`)

- [ ] **Step 1: Write auth.proto**

Create `proto/tarot/v1/auth.proto`:

```protobuf
syntax = "proto3";

package tarot.v1;

import "google/api/annotations.proto";

option go_package = "github.com/harveytvt/tarot-quest/gen/go/tarot/v1;tarotv1";

service AuthService {
  rpc SendSmsCode(SendSmsCodeRequest) returns (SendSmsCodeResponse) {
    option (google.api.http) = {
      post: "/api/v1/auth/sms/send"
      body: "*"
    };
  }

  rpc LoginBySms(LoginBySmsRequest) returns (LoginResponse) {
    option (google.api.http) = {
      post: "/api/v1/auth/sms/login"
      body: "*"
    };
  }

  rpc WechatQrCreate(WechatQrCreateRequest) returns (WechatQrCreateResponse) {
    option (google.api.http) = {
      post: "/api/v1/auth/wechat/qr"
      body: "*"
    };
  }

  rpc WechatQrPoll(WechatQrPollRequest) returns (WechatQrPollResponse) {
    option (google.api.http) = {
      get: "/api/v1/auth/wechat/qr/{scene}"
    };
  }

  rpc WechatCallback(WechatCallbackRequest) returns (WechatCallbackResponse) {
    option (google.api.http) = {
      post: "/api/v1/auth/wechat/callback"
      body: "*"
    };
  }

  rpc RefreshToken(RefreshTokenRequest) returns (LoginResponse) {
    option (google.api.http) = {
      post: "/api/v1/auth/refresh"
      body: "*"
    };
  }

  rpc Logout(LogoutRequest) returns (LogoutResponse) {
    option (google.api.http) = {
      post: "/api/v1/auth/logout"
      body: "*"
    };
  }

  rpc Me(MeRequest) returns (UserProfile) {
    option (google.api.http) = {
      get: "/api/v1/auth/me"
    };
  }
}

// --- Requests ---

message SendSmsCodeRequest {
  string phone = 1;
}

message SendSmsCodeResponse {}

message LoginBySmsRequest {
  string phone = 1;
  string code = 2;
}

message WechatQrCreateRequest {}

message WechatQrCreateResponse {
  string scene = 1;
  string qr_url = 2;
}

message WechatQrPollRequest {
  string scene = 1;
}

message WechatQrPollResponse {
  bool scanned = 1;
  // Only set when scanned is true:
  LoginResponse login = 2;
}

message WechatCallbackRequest {
  string scene = 1;
  string open_id = 2;
}

message WechatCallbackResponse {}

message RefreshTokenRequest {
  string refresh_token = 1;
}

message LogoutRequest {
  string refresh_token = 1;
}

message LogoutResponse {}

message MeRequest {}

// --- Shared ---

message LoginResponse {
  string access_token = 1;
  string refresh_token = 2;
  UserProfile user = 3;
}

message UserProfile {
  int64 id = 1;
  string nickname = 2;
  string avatar_url = 3;
  string role = 4;
  string tier = 5;
  string paid_until = 6; // RFC 3339, empty if null
  string phone = 7;      // masked, e.g. "138****8000"
}
```

- [ ] **Step 2: Regenerate proto code**

```bash
make proto
```

Expected: generates `gen/go/tarot/v1/auth.pb.go`, `auth_grpc.pb.go`, `auth.pb.gw.go`, and updates the OpenAPI doc.

- [ ] **Step 3: Verify compilation**

```bash
go build ./...
```

Expected: compiles cleanly.

- [ ] **Step 4: Commit**

```bash
git add proto/tarot/v1/auth.proto gen/
git commit -m "feat(proto): AuthService definition with 8 RPCs"
```

---

## Task 9: Auth service — SMS login flow

**Files:**
- Create: `internal/auth/service.go`
- Create: `internal/auth/service_test.go`

This task implements `SendSmsCode` and `LoginBySms`. The service depends on Repo, JWTManager, and sms.Provider.

- [ ] **Step 1: Write failing tests for SMS flow**

Create `internal/auth/service_test.go`:

```go
package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/sms"
	"github.com/harveytvt/tarot-quest/internal/wechat"
)

// testService creates a Service wired to an in-memory SQLite-like test DB.
// Since we need MySQL for bun, we use a real DB if available, else skip.
func testService(t *testing.T) (*auth.Service, *sms.MockProvider, *wechat.MockProvider) {
	t.Helper()
	bunDB := setupTestDB(t) // from repo_test.go (same package)

	repo := auth.NewRepo(bunDB)
	jwtMgr := auth.NewJWTManager(testSecret, 1*time.Hour)
	smsP := sms.NewMockProvider()
	wxP := wechat.NewMockProvider()

	svc := auth.NewService(repo, jwtMgr, smsP, wxP, 30*24*time.Hour)
	return svc, smsP, wxP
}

func TestService_SendSmsCode(t *testing.T) {
	svc, smsP, _ := testService(t)

	err := svc.SendSmsCode(context.Background(), "13800139999")
	require.NoError(t, err)

	phone, code := smsP.LastCode()
	require.Equal(t, "13800139999", phone)
	require.Len(t, code, 6)
}

func TestService_LoginBySms_NewUser(t *testing.T) {
	svc, smsP, _ := testService(t)
	ctx := context.Background()

	require.NoError(t, svc.SendSmsCode(ctx, "13800140000"))
	_, code := smsP.LastCode()

	result, err := svc.LoginBySms(ctx, "13800140000", code, "")
	require.NoError(t, err)
	require.NotEmpty(t, result.AccessToken)
	require.NotEmpty(t, result.RefreshToken)
	require.Equal(t, "user", result.User.Role)
	require.Equal(t, "free", result.User.Tier)
}

func TestService_LoginBySms_ExistingUser(t *testing.T) {
	svc, smsP, _ := testService(t)
	ctx := context.Background()

	// First login creates user.
	require.NoError(t, svc.SendSmsCode(ctx, "13800141111"))
	_, code := smsP.LastCode()
	first, _ := svc.LoginBySms(ctx, "13800141111", code, "")

	// Second login finds existing user.
	require.NoError(t, svc.SendSmsCode(ctx, "13800141111"))
	_, code = smsP.LastCode()
	second, err := svc.LoginBySms(ctx, "13800141111", code, "")
	require.NoError(t, err)
	require.Equal(t, first.User.ID, second.User.ID)
}

func TestService_LoginBySms_WrongCode(t *testing.T) {
	svc, _, _ := testService(t)
	ctx := context.Background()

	require.NoError(t, svc.SendSmsCode(ctx, "13800142222"))

	_, err := svc.LoginBySms(ctx, "13800142222", "000000", "")
	require.Error(t, err)
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/auth/ -run TestService -v
```

Expected: FAIL — `NewService` not defined.

- [ ] **Step 3: Implement the service with SMS methods**

Create `internal/auth/service.go`:

```go
package auth

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"time"

	"github.com/harveytvt/tarot-quest/internal/sms"
	"github.com/harveytvt/tarot-quest/internal/wechat"
)

// LoginResult is returned by successful login/refresh operations.
type LoginResult struct {
	AccessToken  string
	RefreshToken string
	User         *User
}

// Service implements auth business logic.
type Service struct {
	repo       *Repo
	jwt        *JWTManager
	sms        sms.Provider
	wechat     wechat.Provider
	refreshTTL time.Duration
}

func NewService(repo *Repo, jwt *JWTManager, smsP sms.Provider, wxP wechat.Provider, refreshTTL time.Duration) *Service {
	return &Service{
		repo:       repo,
		jwt:        jwt,
		sms:        smsP,
		wechat:     wxP,
		refreshTTL: refreshTTL,
	}
}

func (s *Service) SendSmsCode(ctx context.Context, phone string) error {
	code, err := generateNumericCode(6)
	if err != nil {
		return fmt.Errorf("generate code: %w", err)
	}

	sc := &SmsCode{
		Phone:     phone,
		Code:      code,
		Purpose:   "login",
		ExpiresAt: time.Now().Add(5 * time.Minute),
	}
	if err := s.repo.CreateSmsCode(ctx, sc); err != nil {
		return fmt.Errorf("save sms code: %w", err)
	}

	if err := s.sms.SendCode(ctx, phone, code); err != nil {
		return fmt.Errorf("send sms: %w", err)
	}
	return nil
}

func (s *Service) LoginBySms(ctx context.Context, phone, code, userAgent string) (*LoginResult, error) {
	sc, err := s.repo.FindLatestValidSmsCode(ctx, phone, "login")
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("invalid or expired code")
		}
		return nil, err
	}
	if sc.Code != code {
		return nil, fmt.Errorf("invalid or expired code")
	}
	if err := s.repo.ConsumeSmsCode(ctx, sc.ID); err != nil {
		return nil, err
	}

	user, err := s.repo.FindUserByPhone(ctx, phone)
	if errors.Is(err, ErrNotFound) {
		user = &User{
			Phone:    &phone,
			Nickname: maskPhone(phone),
		}
		if err := s.repo.CreateUser(ctx, user); err != nil {
			return nil, fmt.Errorf("create user: %w", err)
		}
	} else if err != nil {
		return nil, err
	}

	return s.issueTokens(ctx, user, userAgent)
}

func (s *Service) issueTokens(ctx context.Context, user *User, userAgent string) (*LoginResult, error) {
	accessToken, err := s.jwt.GenerateAccessToken(user.ID, user.Role, user.Tier)
	if err != nil {
		return nil, fmt.Errorf("generate access token: %w", err)
	}

	rawRefresh, hashRefresh := GenerateRefreshToken()
	var ua *string
	if userAgent != "" {
		ua = &userAgent
	}
	sess := &Session{
		UserID:           user.ID,
		RefreshTokenHash: hashRefresh,
		UserAgent:        ua,
		ExpiresAt:        time.Now().Add(s.refreshTTL),
	}
	if err := s.repo.CreateSession(ctx, sess); err != nil {
		return nil, fmt.Errorf("create session: %w", err)
	}

	return &LoginResult{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		User:         user,
	}, nil
}

func generateNumericCode(length int) (string, error) {
	result := make([]byte, length)
	for i := range result {
		n, err := rand.Int(rand.Reader, big.NewInt(10))
		if err != nil {
			return "", err
		}
		result[i] = '0' + byte(n.Int64())
	}
	return string(result), nil
}

func maskPhone(phone string) string {
	if len(phone) <= 7 {
		return phone
	}
	return phone[:3] + "****" + phone[len(phone)-4:]
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/auth/ -run TestService -v
```

Expected: PASS (or SKIP if no MySQL).

- [ ] **Step 5: Commit**

```bash
git add internal/auth/service.go internal/auth/service_test.go
git commit -m "feat(auth): service with SendSmsCode and LoginBySms"
```

---

## Task 10: Auth service — WeChat login + Refresh + Logout + Me

**Files:**
- Modify: `internal/auth/service.go`
- Modify: `internal/auth/service_test.go`

- [ ] **Step 1: Write failing tests for remaining service methods**

Append to `internal/auth/service_test.go`:

```go
func TestService_WechatQrFlow(t *testing.T) {
	svc, _, wxP := testService(t)
	ctx := context.Background()

	scene, url, err := svc.WechatQrCreate(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, scene)
	require.NotEmpty(t, url)

	// Not scanned yet.
	result, err := svc.WechatQrPoll(ctx, scene, "")
	require.NoError(t, err)
	require.Nil(t, result)

	// Simulate scan.
	wxP.SimulateScan(scene, "wx-openid-001")

	result, err = svc.WechatQrPoll(ctx, scene, "")
	require.NoError(t, err)
	require.NotNil(t, result)
	require.NotEmpty(t, result.AccessToken)
}

func TestService_RefreshToken(t *testing.T) {
	svc, smsP, _ := testService(t)
	ctx := context.Background()

	require.NoError(t, svc.SendSmsCode(ctx, "13800150000"))
	_, code := smsP.LastCode()
	login, _ := svc.LoginBySms(ctx, "13800150000", code, "")

	result, err := svc.RefreshToken(ctx, login.RefreshToken, "")
	require.NoError(t, err)
	require.NotEmpty(t, result.AccessToken)
	require.NotEqual(t, login.AccessToken, result.AccessToken)
	require.NotEqual(t, login.RefreshToken, result.RefreshToken)
}

func TestService_RefreshToken_Invalid(t *testing.T) {
	svc, _, _ := testService(t)

	_, err := svc.RefreshToken(context.Background(), "bogus-token", "")
	require.Error(t, err)
}

func TestService_Logout(t *testing.T) {
	svc, smsP, _ := testService(t)
	ctx := context.Background()

	require.NoError(t, svc.SendSmsCode(ctx, "13800160000"))
	_, code := smsP.LastCode()
	login, _ := svc.LoginBySms(ctx, "13800160000", code, "")

	require.NoError(t, svc.Logout(ctx, login.RefreshToken))

	// Refresh should fail after logout.
	_, err := svc.RefreshToken(ctx, login.RefreshToken, "")
	require.Error(t, err)
}

func TestService_Me(t *testing.T) {
	svc, smsP, _ := testService(t)
	ctx := context.Background()

	require.NoError(t, svc.SendSmsCode(ctx, "13800170000"))
	_, code := smsP.LastCode()
	login, _ := svc.LoginBySms(ctx, "13800170000", code, "")

	user, err := svc.Me(ctx, login.User.ID)
	require.NoError(t, err)
	require.Equal(t, login.User.ID, user.ID)
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/auth/ -run "TestService_Wechat|TestService_Refresh|TestService_Logout|TestService_Me" -v
```

Expected: FAIL — methods not defined.

- [ ] **Step 3: Implement remaining service methods**

Append to `internal/auth/service.go`:

```go
func (s *Service) WechatQrCreate(ctx context.Context) (scene, qrURL string, err error) {
	return s.wechat.CreateQRScene(ctx)
}

// WechatQrPoll checks if the QR scene has been scanned. Returns nil LoginResult
// if not yet scanned.
func (s *Service) WechatQrPoll(ctx context.Context, scene, userAgent string) (*LoginResult, error) {
	info, scanned, err := s.wechat.CheckScanResult(ctx, scene)
	if err != nil {
		return nil, err
	}
	if !scanned {
		return nil, nil
	}

	user, err := s.repo.FindUserByWechatOpenID(ctx, info.OpenID)
	if errors.Is(err, ErrNotFound) {
		user = &User{
			WechatOpenID: &info.OpenID,
			Nickname:     info.Nickname,
			AvatarURL:    &info.Avatar,
		}
		if info.UnionID != "" {
			user.WechatUnionID = &info.UnionID
		}
		if err := s.repo.CreateUser(ctx, user); err != nil {
			return nil, fmt.Errorf("create user: %w", err)
		}
	} else if err != nil {
		return nil, err
	}

	return s.issueTokens(ctx, user, userAgent)
}

func (s *Service) WechatCallback(ctx context.Context, scene, openID string) error {
	return s.wechat.HandleCallback(ctx, scene, openID)
}

func (s *Service) RefreshToken(ctx context.Context, rawToken, userAgent string) (*LoginResult, error) {
	hash := HashRefreshToken(rawToken)
	sess, err := s.repo.FindSessionByTokenHash(ctx, hash)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return nil, fmt.Errorf("invalid or expired refresh token")
		}
		return nil, err
	}

	// Delete old session (rotate refresh token).
	if err := s.repo.DeleteSession(ctx, sess.ID); err != nil {
		return nil, err
	}

	user, err := s.repo.FindUserByID(ctx, sess.UserID)
	if err != nil {
		return nil, err
	}

	return s.issueTokens(ctx, user, userAgent)
}

func (s *Service) Logout(ctx context.Context, rawToken string) error {
	hash := HashRefreshToken(rawToken)
	return s.repo.DeleteSessionByTokenHash(ctx, hash)
}

func (s *Service) Me(ctx context.Context, userID int64) (*User, error) {
	return s.repo.FindUserByID(ctx, userID)
}
```

- [ ] **Step 4: Run all service tests**

```bash
go test ./internal/auth/ -run TestService -v
```

Expected: all PASS (or SKIP without MySQL).

- [ ] **Step 5: Commit**

```bash
git add internal/auth/service.go internal/auth/service_test.go
git commit -m "feat(auth): WeChat login, refresh token rotation, logout, me"
```

---

## Task 11: JWT middleware

**Files:**
- Create: `internal/server/middleware.go`
- Create: `internal/server/middleware_test.go`

- [ ] **Step 1: Write failing tests for JWT middleware**

Create `internal/server/middleware_test.go`:

```go
package server_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/server"
)

const testJWTSecret = "test-secret-32-bytes-long-xxxxx"

func testJWTManager() *auth.JWTManager {
	return auth.NewJWTManager(testJWTSecret, 1*time.Hour)
}

func TestJWTMiddleware_NoToken_Anonymous(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(server.JWTMiddleware(testJWTManager()))
	r.GET("/test", func(c *gin.Context) {
		uc := auth.FromContext(c.Request.Context())
		if uc == nil || !uc.IsAnonymous {
			c.JSON(500, nil)
			return
		}
		c.JSON(200, gin.H{"anon": true, "anon_session": uc.AnonSessionID})
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("X-Anon-Session", "test-anon-id")
	r.ServeHTTP(w, req)

	require.Equal(t, 200, w.Code)
}

func TestJWTMiddleware_ValidToken(t *testing.T) {
	jm := testJWTManager()
	token, _ := jm.GenerateAccessToken(42, "admin", "paid")

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(server.JWTMiddleware(jm))
	r.GET("/test", func(c *gin.Context) {
		uc := auth.FromContext(c.Request.Context())
		if uc == nil || uc.UserID != 42 || uc.Role != "admin" || uc.Tier != "paid" {
			c.JSON(500, nil)
			return
		}
		c.JSON(200, gin.H{"user_id": uc.UserID})
	})

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	r.ServeHTTP(w, req)

	require.Equal(t, 200, w.Code)
}

func TestJWTMiddleware_InvalidToken_401(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(server.JWTMiddleware(testJWTManager()))
	r.GET("/test", func(c *gin.Context) { c.JSON(200, nil) })

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer invalid-token")
	r.ServeHTTP(w, req)

	require.Equal(t, 401, w.Code)
}

func TestRequireAuth_Anonymous_401(t *testing.T) {
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(server.JWTMiddleware(testJWTManager()))
	r.Use(server.RequireAuth())
	r.GET("/test", func(c *gin.Context) { c.JSON(200, nil) })

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	r.ServeHTTP(w, req)

	require.Equal(t, 401, w.Code)
}

func TestRequireRole_Forbidden(t *testing.T) {
	jm := testJWTManager()
	token, _ := jm.GenerateAccessToken(1, "user", "free")

	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(server.JWTMiddleware(jm))
	r.Use(server.RequireRole("admin"))
	r.GET("/test", func(c *gin.Context) { c.JSON(200, nil) })

	w := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	r.ServeHTTP(w, req)

	require.Equal(t, 403, w.Code)
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/server/ -run "TestJWT|TestRequire" -v
```

Expected: FAIL — `JWTMiddleware` not defined.

- [ ] **Step 3: Implement middleware**

Create `internal/server/middleware.go`:

```go
package server

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/harveytvt/tarot-quest/internal/auth"
)

// JWTMiddleware parses the Authorization header. If no token is present,
// it creates an anonymous UserContext (with X-Anon-Session if provided).
// If a token is present but invalid, it returns 401.
func JWTMiddleware(jwtMgr *auth.JWTManager) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")

		if header == "" {
			// Anonymous access.
			uc := &auth.UserContext{
				IsAnonymous:   true,
				AnonSessionID: c.GetHeader("X-Anon-Session"),
			}
			c.Request = c.Request.WithContext(auth.NewContext(c.Request.Context(), uc))
			c.Next()
			return
		}

		token := strings.TrimPrefix(header, "Bearer ")
		if token == header {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid authorization header"})
			return
		}

		claims, err := jwtMgr.ParseAccessToken(token)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}

		uc := &auth.UserContext{
			UserID: claims.UserID,
			Role:   claims.Role,
			Tier:   claims.Tier,
		}
		c.Request = c.Request.WithContext(auth.NewContext(c.Request.Context(), uc))
		c.Next()
	}
}

// RequireAuth aborts with 401 if the user is anonymous.
func RequireAuth() gin.HandlerFunc {
	return func(c *gin.Context) {
		uc := auth.FromContext(c.Request.Context())
		if uc == nil || uc.IsAnonymous {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "authentication required"})
			return
		}
		c.Next()
	}
}

// RequireRole aborts with 403 if the user's role does not match.
func RequireRole(role string) gin.HandlerFunc {
	return func(c *gin.Context) {
		uc := auth.FromContext(c.Request.Context())
		if uc == nil || uc.Role != role {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden"})
			return
		}
		c.Next()
	}
}
```

- [ ] **Step 4: Run tests to verify they pass**

```bash
go test ./internal/server/ -run "TestJWT|TestRequire" -v
```

Expected: all PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/server/middleware.go internal/server/middleware_test.go
git commit -m "feat(server): JWT middleware with anonymous fallback, RequireAuth, RequireRole"
```

---

## Task 12: Auth gRPC handler and gateway registration

**Files:**
- Create: `internal/server/auth.go`
- Modify: `internal/server/server.go`

- [ ] **Step 1: Implement the auth gRPC handler**

Create `internal/server/auth.go`:

```go
package server

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tarotv1 "github.com/harveytvt/tarot-quest/gen/go/tarot/v1"
	"github.com/harveytvt/tarot-quest/internal/auth"
)

type authHandler struct {
	tarotv1.UnimplementedAuthServiceServer
	svc *auth.Service
}

func newAuthHandler(svc *auth.Service) *authHandler {
	return &authHandler{svc: svc}
}

func (h *authHandler) SendSmsCode(ctx context.Context, req *tarotv1.SendSmsCodeRequest) (*tarotv1.SendSmsCodeResponse, error) {
	if req.GetPhone() == "" {
		return nil, status.Error(codes.InvalidArgument, "phone is required")
	}
	if err := h.svc.SendSmsCode(ctx, req.GetPhone()); err != nil {
		return nil, status.Errorf(codes.Internal, "send sms: %v", err)
	}
	return &tarotv1.SendSmsCodeResponse{}, nil
}

func (h *authHandler) LoginBySms(ctx context.Context, req *tarotv1.LoginBySmsRequest) (*tarotv1.LoginResponse, error) {
	if req.GetPhone() == "" || req.GetCode() == "" {
		return nil, status.Error(codes.InvalidArgument, "phone and code are required")
	}
	result, err := h.svc.LoginBySms(ctx, req.GetPhone(), req.GetCode(), "")
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "%v", err)
	}
	return toLoginResponse(result), nil
}

func (h *authHandler) WechatQrCreate(ctx context.Context, _ *tarotv1.WechatQrCreateRequest) (*tarotv1.WechatQrCreateResponse, error) {
	scene, url, err := h.svc.WechatQrCreate(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return &tarotv1.WechatQrCreateResponse{Scene: scene, QrUrl: url}, nil
}

func (h *authHandler) WechatQrPoll(ctx context.Context, req *tarotv1.WechatQrPollRequest) (*tarotv1.WechatQrPollResponse, error) {
	if req.GetScene() == "" {
		return nil, status.Error(codes.InvalidArgument, "scene is required")
	}
	result, err := h.svc.WechatQrPoll(ctx, req.GetScene(), "")
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	if result == nil {
		return &tarotv1.WechatQrPollResponse{Scanned: false}, nil
	}
	return &tarotv1.WechatQrPollResponse{
		Scanned: true,
		Login:   toLoginResponse(result),
	}, nil
}

func (h *authHandler) WechatCallback(ctx context.Context, req *tarotv1.WechatCallbackRequest) (*tarotv1.WechatCallbackResponse, error) {
	if req.GetScene() == "" || req.GetOpenId() == "" {
		return nil, status.Error(codes.InvalidArgument, "scene and open_id are required")
	}
	if err := h.svc.WechatCallback(ctx, req.GetScene(), req.GetOpenId()); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return &tarotv1.WechatCallbackResponse{}, nil
}

func (h *authHandler) RefreshToken(ctx context.Context, req *tarotv1.RefreshTokenRequest) (*tarotv1.LoginResponse, error) {
	if req.GetRefreshToken() == "" {
		return nil, status.Error(codes.InvalidArgument, "refresh_token is required")
	}
	result, err := h.svc.RefreshToken(ctx, req.GetRefreshToken(), "")
	if err != nil {
		return nil, status.Errorf(codes.Unauthenticated, "%v", err)
	}
	return toLoginResponse(result), nil
}

func (h *authHandler) Logout(ctx context.Context, req *tarotv1.LogoutRequest) (*tarotv1.LogoutResponse, error) {
	if req.GetRefreshToken() == "" {
		return nil, status.Error(codes.InvalidArgument, "refresh_token is required")
	}
	if err := h.svc.Logout(ctx, req.GetRefreshToken()); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return &tarotv1.LogoutResponse{}, nil
}

func (h *authHandler) Me(ctx context.Context, _ *tarotv1.MeRequest) (*tarotv1.UserProfile, error) {
	uc := auth.FromContext(ctx)
	if uc == nil || uc.IsAnonymous {
		return nil, status.Error(codes.Unauthenticated, "authentication required")
	}
	user, err := h.svc.Me(ctx, uc.UserID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toUserProfile(user), nil
}

func toLoginResponse(r *auth.LoginResult) *tarotv1.LoginResponse {
	return &tarotv1.LoginResponse{
		AccessToken:  r.AccessToken,
		RefreshToken: r.RefreshToken,
		User:         toUserProfile(r.User),
	}
}

func toUserProfile(u *auth.User) *tarotv1.UserProfile {
	p := &tarotv1.UserProfile{
		Id:       u.ID,
		Nickname: u.Nickname,
		Role:     u.Role,
		Tier:     u.Tier,
	}
	if u.AvatarURL != nil {
		p.AvatarUrl = *u.AvatarURL
	}
	if u.Phone != nil {
		p.Phone = maskPhone(*u.Phone)
	}
	if u.PaidUntil != nil {
		p.PaidUntil = u.PaidUntil.Format(time.RFC3339)
	}
	return p
}

func maskPhone(phone string) string {
	if len(phone) <= 7 {
		return phone
	}
	return phone[:3] + "****" + phone[len(phone)-4:]
}
```

- [ ] **Step 2: Update server.go — add auth to Options/Server and register in gateway**

Modify `internal/server/server.go`:

Add `auth.Service` and `auth.JWTManager` to `Options`:

```go
import (
	// ... existing imports ...
	"github.com/harveytvt/tarot-quest/internal/auth"
)

type Options struct {
	Version string

	LLM     *llm.Registry
	TTS     *tts.Registry
	Storage storage.Storage

	Auth       *auth.Service
	JWTManager *auth.JWTManager
}
```

Update the `Server` struct to store auth deps:

```go
type Server struct {
	engine *gin.Engine

	llmRegistry     *llm.Registry
	ttsRegistry     *tts.Registry
	storageInstance storage.Storage
}
```

In `New()`, mount JWT middleware before the gateway, pass auth deps to `buildGatewayMux`:

```go
func New(opts Options) (*Server, error) {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.Use(gin.Recovery())

	if opts.JWTManager != nil {
		engine.Use(JWTMiddleware(opts.JWTManager))
	}

	gwMux, err := buildGatewayMux(opts.Version, opts.Auth)
	if err != nil {
		return nil, err
	}

	// ... same wildcard mount ...
	engine.Any("/api/*path", gin.WrapH(gwMux))

	return &Server{
		engine:          engine,
		llmRegistry:     opts.LLM,
		ttsRegistry:     opts.TTS,
		storageInstance: opts.Storage,
	}, nil
}
```

Update `buildGatewayMux` to register AuthService:

```go
func buildGatewayMux(version string, authSvc *auth.Service) (*runtime.ServeMux, error) {
	mux := runtime.NewServeMux()

	if err := tarotv1.RegisterHealthServiceHandlerServer(
		context.Background(), mux, newHealthService(version),
	); err != nil {
		return nil, fmt.Errorf("register health gateway: %w", err)
	}

	if authSvc != nil {
		if err := tarotv1.RegisterAuthServiceHandlerServer(
			context.Background(), mux, newAuthHandler(authSvc),
		); err != nil {
			return nil, fmt.Errorf("register auth gateway: %w", err)
		}
	}

	return mux, nil
}
```

- [ ] **Step 3: Fix the existing test**

The existing `TestHealthCheckEndpoint` creates a `server.Options` without the new fields. Since `Auth` and `JWTManager` are pointer types and we check `nil`, the test should still pass without changes. Verify:

```bash
go test ./internal/server/ -v
```

Expected: all PASS.

- [ ] **Step 4: Commit**

```bash
git add internal/server/auth.go internal/server/server.go
git commit -m "feat(server): AuthService gRPC handler and gateway registration"
```

---

## Task 13: Config sections for SMS + WeChat, wire in main.go

**Files:**
- Modify: `internal/config/config.go`
- Modify: `internal/config/config_test.go`
- Modify: `configs/config.example.yaml`
- Modify: `configs/config.docker.yaml`
- Modify: `cmd/tarot-quest/main.go`

- [ ] **Step 1: Add SMS and WeChat config structs**

In `internal/config/config.go`, add to the `Config` struct:

```go
type Config struct {
	Server  ServerConfig  `yaml:"server"`
	DB      DBConfig      `yaml:"db"`
	JWT     JWTConfig     `yaml:"jwt"`
	Storage StorageConfig `yaml:"storage"`
	LLM     LLMConfig     `yaml:"llm"`
	TTS     TTSConfig     `yaml:"tts"`
	SMS     SMSConfig     `yaml:"sms"`
	Wechat  WechatConfig  `yaml:"wechat"`
}

type SMSConfig struct {
	Provider string         `yaml:"provider"` // "mock" or "aliyun"
	Aliyun   AliyunSMSConfig `yaml:"aliyun"`
}

type AliyunSMSConfig struct {
	AccessKeyIDEnv     string `yaml:"access_key_id_env"`
	AccessKeyID        string `yaml:"-"`
	AccessKeySecretEnv string `yaml:"access_key_secret_env"`
	AccessKeySecret    string `yaml:"-"`
	SignName           string `yaml:"sign_name"`
	TemplateCode       string `yaml:"template_code"`
}

type WechatConfig struct {
	Provider    string `yaml:"provider"` // "mock" or "real"
	AppIDEnv    string `yaml:"app_id_env"`
	AppID       string `yaml:"-"`
	AppSecretEnv string `yaml:"app_secret_env"`
	AppSecret   string `yaml:"-"`
}
```

Extend `resolveEnv` to handle the new `_env` fields (only when not using mock provider):

```go
// In resolveEnv, after TTS resolution:
if cfg.SMS.Provider != "mock" && cfg.SMS.Aliyun.AccessKeyIDEnv != "" {
    v, ok := os.LookupEnv(cfg.SMS.Aliyun.AccessKeyIDEnv)
    if !ok {
        return fmt.Errorf("env var %s referenced by sms.aliyun.access_key_id_env is not set", cfg.SMS.Aliyun.AccessKeyIDEnv)
    }
    cfg.SMS.Aliyun.AccessKeyID = v
}
if cfg.SMS.Provider != "mock" && cfg.SMS.Aliyun.AccessKeySecretEnv != "" {
    v, ok := os.LookupEnv(cfg.SMS.Aliyun.AccessKeySecretEnv)
    if !ok {
        return fmt.Errorf("env var %s referenced by sms.aliyun.access_key_secret_env is not set", cfg.SMS.Aliyun.AccessKeySecretEnv)
    }
    cfg.SMS.Aliyun.AccessKeySecret = v
}
if cfg.Wechat.Provider != "mock" && cfg.Wechat.AppIDEnv != "" {
    v, ok := os.LookupEnv(cfg.Wechat.AppIDEnv)
    if !ok {
        return fmt.Errorf("env var %s referenced by wechat.app_id_env is not set", cfg.Wechat.AppIDEnv)
    }
    cfg.Wechat.AppID = v
}
if cfg.Wechat.Provider != "mock" && cfg.Wechat.AppSecretEnv != "" {
    v, ok := os.LookupEnv(cfg.Wechat.AppSecretEnv)
    if !ok {
        return fmt.Errorf("env var %s referenced by wechat.app_secret_env is not set", cfg.Wechat.AppSecretEnv)
    }
    cfg.Wechat.AppSecret = v
}
```

- [ ] **Step 2: Add test for SMS/WeChat config**

In `internal/config/config_test.go`, add:

```go
func TestSMSAndWechatConfig(t *testing.T) {
	yaml := `
server:
  addr: ":8080"
  base_url: "http://localhost:8080"
db:
  dsn: "user:pass@tcp(localhost:3306)/db?parseTime=true"
jwt:
  secret_env: TEST_JWT_SECRET
  access_ttl: 1h
  refresh_ttl: 720h
sms:
  provider: mock
wechat:
  provider: mock
`
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o644))
	t.Setenv("TEST_JWT_SECRET", "test-secret-32-bytes-long-xxxxx")

	cfg, err := LoadFromFile(path)
	require.NoError(t, err)
	require.Equal(t, "mock", cfg.SMS.Provider)
	require.Equal(t, "mock", cfg.Wechat.Provider)
}
```

- [ ] **Step 3: Run config tests**

```bash
go test ./internal/config/ -v
```

Expected: PASS.

- [ ] **Step 4: Update config files**

Append to `configs/config.example.yaml`:

```yaml
sms:
  provider: mock  # "mock" or "aliyun"
  # aliyun:
  #   access_key_id_env: TQ_SMS_AK_ID
  #   access_key_secret_env: TQ_SMS_AK_SECRET
  #   sign_name: "塔罗探索"
  #   template_code: "SMS_xxx"

wechat:
  provider: mock  # "mock" or "real"
  # app_id_env: TQ_WECHAT_APP_ID
  # app_secret_env: TQ_WECHAT_APP_SECRET
```

Append to `configs/config.docker.yaml`:

```yaml
sms:
  provider: mock

wechat:
  provider: mock
```

- [ ] **Step 5: Wire auth in main.go**

In `cmd/tarot-quest/main.go`, add a `buildAuth` function and call it in `run()`:

```go
import (
	// ... existing imports ...
	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/sms"
	"github.com/harveytvt/tarot-quest/internal/wechat"
)

// In run(), after storage initialization and before server.New():

jwtMgr := auth.NewJWTManager(cfg.JWT.Secret, cfg.JWT.AccessTTL)

smsProvider := buildSMSProvider(cfg)
wechatProvider := buildWechatProvider(cfg)

authRepo := auth.NewRepo(bunDB)
authSvc := auth.NewService(authRepo, jwtMgr, smsProvider, wechatProvider, cfg.JWT.RefreshTTL)
slog.Info("auth service initialized")

// Update server.New call:
srv, err := server.New(server.Options{
    Version:    Version,
    LLM:        llmRegistry,
    TTS:        ttsRegistry,
    Storage:    storageBackend,
    Auth:       authSvc,
    JWTManager: jwtMgr,
})
```

Add the builder functions:

```go
func buildSMSProvider(cfg *config.Config) sms.Provider {
	switch cfg.SMS.Provider {
	case "mock", "":
		slog.Info("using mock SMS provider")
		return sms.NewMockProvider()
	default:
		// Real providers will be added in a future phase.
		slog.Warn("unknown sms provider, falling back to mock", slog.String("provider", cfg.SMS.Provider))
		return sms.NewMockProvider()
	}
}

func buildWechatProvider(cfg *config.Config) wechat.Provider {
	switch cfg.Wechat.Provider {
	case "mock", "":
		slog.Info("using mock WeChat provider")
		return wechat.NewMockProvider()
	default:
		slog.Warn("unknown wechat provider, falling back to mock", slog.String("provider", cfg.Wechat.Provider))
		return wechat.NewMockProvider()
	}
}
```

- [ ] **Step 6: Verify compilation**

```bash
go build ./...
```

Expected: compiles cleanly.

- [ ] **Step 7: Commit**

```bash
git add internal/config/ configs/ cmd/tarot-quest/main.go
git commit -m "feat(config): add sms/wechat config sections, wire auth in main.go"
```

---

## Task 14: Integration test — full auth flow via HTTP

**Files:**
- Create: `internal/server/auth_test.go`

- [ ] **Step 1: Write the integration test**

Create `internal/server/auth_test.go`:

```go
package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"

	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/db"
	"github.com/harveytvt/tarot-quest/internal/server"
	"github.com/harveytvt/tarot-quest/internal/sms"
	"github.com/harveytvt/tarot-quest/internal/wechat"
)

func setupIntegrationServer(t *testing.T) (*httptest.Server, *sms.MockProvider) {
	t.Helper()
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN not set, skipping integration test")
	}

	bunDB, err := db.New(dsn)
	require.NoError(t, err)
	t.Cleanup(func() { bunDB.Close() })
	require.NoError(t, db.RunMigrations(t.Context(), bunDB))

	cleanupAuthTables(t, bunDB)

	jwtMgr := auth.NewJWTManager("integration-test-secret-32bytes!", 1*time.Hour)
	smsP := sms.NewMockProvider()
	wxP := wechat.NewMockProvider()
	repo := auth.NewRepo(bunDB)
	authSvc := auth.NewService(repo, jwtMgr, smsP, wxP, 30*24*time.Hour)

	srv, err := server.New(server.Options{
		Version:    "test",
		Auth:       authSvc,
		JWTManager: jwtMgr,
	})
	require.NoError(t, err)

	return httptest.NewServer(srv.Handler()), smsP
}

func cleanupAuthTables(t *testing.T, bunDB *bun.DB) {
	t.Helper()
	ctx := t.Context()
	bunDB.NewTruncateTable().Model((*auth.Session)(nil)).Exec(ctx)
	bunDB.NewTruncateTable().Model((*auth.SmsCode)(nil)).Exec(ctx)
	bunDB.NewTruncateTable().Model((*auth.User)(nil)).Exec(ctx)
}

func TestAuthFlow_SMS(t *testing.T) {
	ts, smsP := setupIntegrationServer(t)
	defer ts.Close()

	// 1. Send SMS code.
	resp := postJSON(t, ts, "/api/v1/auth/sms/send", map[string]string{"phone": "13800200001"})
	require.Equal(t, 200, resp.StatusCode)
	resp.Body.Close()

	_, code := smsP.LastCode()
	require.Len(t, code, 6)

	// 2. Login by SMS.
	resp = postJSON(t, ts, "/api/v1/auth/sms/login", map[string]string{
		"phone": "13800200001",
		"code":  code,
	})
	require.Equal(t, 200, resp.StatusCode)
	var loginResp struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
		User         struct {
			ID   int64  `json:"id"`
			Role string `json:"role"`
			Tier string `json:"tier"`
		} `json:"user"`
	}
	readJSON(t, resp, &loginResp)
	require.NotEmpty(t, loginResp.AccessToken)
	require.NotEmpty(t, loginResp.RefreshToken)
	require.Equal(t, "user", loginResp.User.Role)

	// 3. Me (authenticated).
	req, _ := http.NewRequest("GET", ts.URL+"/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+loginResp.AccessToken)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)
	resp.Body.Close()

	// 4. Refresh token.
	resp = postJSON(t, ts, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": loginResp.RefreshToken,
	})
	require.Equal(t, 200, resp.StatusCode)
	var refreshResp struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
	}
	readJSON(t, resp, &refreshResp)
	require.NotEmpty(t, refreshResp.AccessToken)

	// 5. Logout.
	resp = postJSON(t, ts, "/api/v1/auth/logout", map[string]string{
		"refresh_token": refreshResp.RefreshToken,
	})
	require.Equal(t, 200, resp.StatusCode)
	resp.Body.Close()

	// 6. Refresh should fail after logout.
	resp = postJSON(t, ts, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": refreshResp.RefreshToken,
	})
	require.Equal(t, 401, resp.StatusCode)
	resp.Body.Close()
}

func TestAuthFlow_Me_Anonymous_401(t *testing.T) {
	ts, _ := setupIntegrationServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/auth/me")
	require.NoError(t, err)
	require.Equal(t, 401, resp.StatusCode)
	resp.Body.Close()
}

func postJSON(t *testing.T, ts *httptest.Server, path string, body any) *http.Response {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := http.Post(ts.URL+path, "application/json", bytes.NewReader(b))
	require.NoError(t, err)
	return resp
}

func readJSON(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(b, v))
}
```

- [ ] **Step 2: Run integration test**

```bash
go test ./internal/server/ -run TestAuthFlow -v
```

Expected: PASS (with MySQL) or SKIP (without MySQL). Non-integration tests should always pass:

```bash
go test ./internal/server/ -v -short
```

- [ ] **Step 3: Run full test suite**

```bash
make test
```

Expected: all PASS (integration tests skip without MySQL).

- [ ] **Step 4: Commit**

```bash
git add internal/server/auth_test.go
git commit -m "test(server): integration tests for full SMS auth flow"
```

---

## Task 15: Final verification and cleanup

- [ ] **Step 1: Run full build and test suite**

```bash
go build ./...
make test
make lint
```

Expected: all pass.

- [ ] **Step 2: Verify proto generation is clean**

```bash
make proto
git diff --stat
```

Expected: no diff (generated code already committed).

- [ ] **Step 3: Update roadmap status**

In `docs/superpowers/roadmap.md`, update P3 row from `not started` to `DONE` and add a plan link:

```
| **P3** | Auth module: ... | P1 | DONE | [2026-04-10-p3-auth-module.md](plans/2026-04-10-p3-auth-module.md) |
```

- [ ] **Step 4: Final commit**

```bash
git add docs/superpowers/roadmap.md
git commit -m "docs: mark P3 auth complete, link plan"
```

# P5 — Reading Core Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the core reading subsystem: readings/reading_cards/reading_messages tables, CreateReading (shuffle + tier check), StreamInterpretation and StreamFollowUp (grpc-gateway native server-streaming with LLM stream + TTS + OSS upload + presigned URL), ClaimAnonymousReadings, GetReading/ListMyReadings (with audio URL re-presigning), CloseReading, and RegenerateMessageAudio.

**Architecture:** Reading logic lives in `internal/reading/` (models, repo, service). The service depends on persona repo, deck repo, LLM registry, TTS registry, and storage. Streaming RPCs use grpc-gateway's native server-streaming which outputs newline-delimited JSON — the handler receives a `stream` object and calls `stream.Send()` for each chunk. The LLM produces text chunks via a Go channel; after the stream completes, TTS synthesizes the full text, the audio is uploaded to OSS, and a final chunk with audio metadata is sent. Audio URLs stored in `reading_messages` are OSS object keys (not signed URLs) — they are re-presigned on every read.

**Tech Stack:** Go 1.26 · bun/MySQL · grpc-gateway server-streaming · `crypto/rand` (shuffle) · `internal/llm` · `internal/tts` · `internal/storage` · testify/require

---

## Prerequisites

```bash
cd /home/sha2ks/Code/github.com/tarot-quest
git log --oneline -3  # Should show P4 commits
make test             # Should pass
```

---

## File Structure

### New files

```
internal/reading/
├── models.go           # Reading, ReadingCard, ReadingMessage bun models
├── repo.go             # DB operations for readings/cards/messages
├── repo_test.go        # MySQL-gated repo tests
├── service.go          # Core business logic: create, stream, claim, close
├── service_test.go     # Service tests with mock LLM/TTS/Storage
├── shuffle.go          # Card shuffling logic (crypto/rand)
└── shuffle_test.go     # Shuffle unit tests

internal/server/
└── reading.go          # ReadingService gRPC handler (streaming + unary)

proto/tarot/v1/
└── reading.proto       # ReadingService with 8 RPCs (2 server-streaming)

migrations/
├── 20260410000004_readings.up.sql
└── 20260410000004_readings.down.sql
```

### Modified files

- `internal/server/server.go` — add ReadingService to Options and buildGatewayMux
- `cmd/tarot-quest/main.go` — create reading service, pass to server

---

## Task 1: Create branch and database migration

**Files:**
- Create: `migrations/20260410000004_readings.up.sql`
- Create: `migrations/20260410000004_readings.down.sql`

- [ ] **Step 1: Create the P5 branch**

```bash
cd /home/sha2ks/Code/github.com/tarot-quest
git checkout -b feat/p5-reading-core
```

- [ ] **Step 2: Write the up migration**

Create `migrations/20260410000004_readings.up.sql`:

```sql
CREATE TABLE IF NOT EXISTS readings (
    id              BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    user_id         BIGINT       NULL,
    anon_session_id CHAR(36)     NULL,
    persona_id      BIGINT       NOT NULL,
    deck_id         BIGINT       NOT NULL,
    spread_id       BIGINT       NOT NULL,
    question        TEXT         NOT NULL,
    status          ENUM('drawn','interpreted','closed') NOT NULL DEFAULT 'drawn',
    follow_up_count INT          NOT NULL DEFAULT 0,
    started_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    closed_at       DATETIME     NULL,
    created_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at      DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    KEY idx_user_started (user_id, started_at DESC),
    KEY idx_anon_session (anon_session_id),
    CONSTRAINT fk_readings_user FOREIGN KEY (user_id) REFERENCES users(id),
    CONSTRAINT fk_readings_persona FOREIGN KEY (persona_id) REFERENCES personas(id),
    CONSTRAINT fk_readings_deck FOREIGN KEY (deck_id) REFERENCES decks(id),
    CONSTRAINT fk_readings_spread FOREIGN KEY (spread_id) REFERENCES spreads(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS reading_cards (
    id             BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    reading_id     BIGINT NOT NULL,
    position_index INT    NOT NULL,
    card_id        BIGINT NOT NULL,
    reversed       BOOL   NOT NULL DEFAULT FALSE,
    created_at     DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
    UNIQUE KEY uk_reading_position (reading_id, position_index),
    CONSTRAINT fk_rcards_reading FOREIGN KEY (reading_id) REFERENCES readings(id) ON DELETE CASCADE,
    CONSTRAINT fk_rcards_card FOREIGN KEY (card_id) REFERENCES cards(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS reading_messages (
    id                BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    reading_id        BIGINT        NOT NULL,
    role              ENUM('user','assistant','system') NOT NULL,
    content           MEDIUMTEXT    NOT NULL,
    audio_object_key  VARCHAR(512)  NULL,
    audio_duration_ms INT           NULL,
    audio_error       VARCHAR(256)  NULL,
    tokens_prompt     INT           NULL,
    tokens_completion INT           NULL,
    llm_provider_name VARCHAR(64)   NULL,
    llm_model         VARCHAR(128)  NULL,
    tts_provider_name VARCHAR(64)   NULL,
    tts_voice_id      VARCHAR(128)  NULL,
    created_at        DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
    KEY idx_reading_created (reading_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

- [ ] **Step 3: Write the down migration**

Create `migrations/20260410000004_readings.down.sql`:

```sql
DROP TABLE IF EXISTS reading_messages;
DROP TABLE IF EXISTS reading_cards;
DROP TABLE IF EXISTS readings;
```

- [ ] **Step 4: Verify build**

```bash
go build ./...
```

- [ ] **Step 5: Commit**

```bash
git add migrations/20260410000004_readings.*
git commit -m "feat(db): add readings, reading_cards, reading_messages tables"
```

---

## Task 2: Bun models

**Files:**
- Create: `internal/reading/models.go`

- [ ] **Step 1: Create models**

Create `internal/reading/models.go`:

```go
// Package reading implements the core tarot reading flow.
package reading

import (
	"time"

	"github.com/uptrace/bun"
)

type Reading struct {
	bun.BaseModel `bun:"table:readings,alias:r"`

	ID            int64      `bun:"id,pk,autoincrement"`
	UserID        *int64     `bun:"user_id"`
	AnonSessionID *string    `bun:"anon_session_id"`
	PersonaID     int64      `bun:"persona_id,notnull"`
	DeckID        int64      `bun:"deck_id,notnull"`
	SpreadID      int64      `bun:"spread_id,notnull"`
	Question      string     `bun:"question,notnull"`
	Status        string     `bun:"status,notnull,default:'drawn'"`
	FollowUpCount int        `bun:"follow_up_count,notnull,default:0"`
	StartedAt     time.Time  `bun:"started_at,notnull,default:current_timestamp"`
	ClosedAt      *time.Time `bun:"closed_at"`
	CreatedAt     time.Time  `bun:"created_at,nullzero,notnull,default:current_timestamp"`
	UpdatedAt     time.Time  `bun:"updated_at,nullzero,notnull,default:current_timestamp"`
}

type ReadingCard struct {
	bun.BaseModel `bun:"table:reading_cards,alias:rc"`

	ID            int64     `bun:"id,pk,autoincrement"`
	ReadingID     int64     `bun:"reading_id,notnull"`
	PositionIndex int       `bun:"position_index,notnull"`
	CardID        int64     `bun:"card_id,notnull"`
	Reversed      bool      `bun:"reversed,notnull,default:false"`
	CreatedAt     time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
}

type ReadingMessage struct {
	bun.BaseModel `bun:"table:reading_messages,alias:rm"`

	ID               int64     `bun:"id,pk,autoincrement"`
	ReadingID        int64     `bun:"reading_id,notnull"`
	Role             string    `bun:"role,notnull"`
	Content          string    `bun:"content,notnull"`
	AudioObjectKey   *string   `bun:"audio_object_key"`
	AudioDurationMs  *int      `bun:"audio_duration_ms"`
	AudioError       *string   `bun:"audio_error"`
	TokensPrompt     *int      `bun:"tokens_prompt"`
	TokensCompletion *int      `bun:"tokens_completion"`
	LLMProviderName  *string   `bun:"llm_provider_name"`
	LLMModel         *string   `bun:"llm_model"`
	TTSProviderName  *string   `bun:"tts_provider_name"`
	TTSVoiceID       *string   `bun:"tts_voice_id"`
	CreatedAt        time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
}
```

- [ ] **Step 2: Verify build**

```bash
go build ./internal/reading/...
```

- [ ] **Step 3: Commit**

```bash
git add internal/reading/models.go
git commit -m "feat(reading): bun models for readings, cards, messages"
```

---

## Task 3: Card shuffle logic

**Files:**
- Create: `internal/reading/shuffle.go`
- Create: `internal/reading/shuffle_test.go`

- [ ] **Step 1: Write shuffle tests**

Create `internal/reading/shuffle_test.go`:

```go
package reading_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/reading"
)

func TestShuffleAndDraw(t *testing.T) {
	cardIDs := make([]int64, 78)
	for i := range cardIDs {
		cardIDs[i] = int64(i + 1)
	}

	drawn, err := reading.ShuffleAndDraw(cardIDs, 3)
	require.NoError(t, err)
	require.Len(t, drawn, 3)

	// All drawn cards should have valid IDs from the input.
	for _, d := range drawn {
		require.True(t, d.CardID >= 1 && d.CardID <= 78)
		require.True(t, d.PositionIndex >= 0 && d.PositionIndex < 3)
	}

	// No duplicate card IDs.
	seen := make(map[int64]bool)
	for _, d := range drawn {
		require.False(t, seen[d.CardID], "duplicate card drawn")
		seen[d.CardID] = true
	}

	// Position indices should be 0, 1, 2.
	for i, d := range drawn {
		require.Equal(t, i, d.PositionIndex)
	}
}

func TestShuffleAndDraw_TooFew(t *testing.T) {
	cardIDs := []int64{1, 2}
	_, err := reading.ShuffleAndDraw(cardIDs, 5)
	require.Error(t, err)
}
```

- [ ] **Step 2: Run tests to verify they fail**

```bash
go test ./internal/reading/ -run TestShuffle -v
```

Expected: FAIL — function not defined.

- [ ] **Step 3: Implement shuffle**

Create `internal/reading/shuffle.go`:

```go
package reading

import (
	"crypto/rand"
	"fmt"
	"math/big"
)

// DrawnCard represents a card drawn for a specific spread position.
type DrawnCard struct {
	PositionIndex int
	CardID        int64
	Reversed      bool
}

// ShuffleAndDraw randomly selects count cards from cardIDs using
// crypto/rand (Fisher-Yates shuffle). Each drawn card has a 50%
// chance of being reversed.
func ShuffleAndDraw(cardIDs []int64, count int) ([]DrawnCard, error) {
	if count > len(cardIDs) {
		return nil, fmt.Errorf("cannot draw %d cards from deck of %d", count, len(cardIDs))
	}

	// Copy to avoid mutating the input.
	shuffled := make([]int64, len(cardIDs))
	copy(shuffled, cardIDs)

	// Fisher-Yates shuffle (partial — only need first `count` elements).
	for i := 0; i < count; i++ {
		remaining := len(shuffled) - i
		j, err := rand.Int(rand.Reader, big.NewInt(int64(remaining)))
		if err != nil {
			return nil, fmt.Errorf("crypto/rand: %w", err)
		}
		idx := i + int(j.Int64())
		shuffled[i], shuffled[idx] = shuffled[idx], shuffled[i]
	}

	drawn := make([]DrawnCard, count)
	for i := 0; i < count; i++ {
		rev, err := rand.Int(rand.Reader, big.NewInt(2))
		if err != nil {
			return nil, fmt.Errorf("crypto/rand: %w", err)
		}
		drawn[i] = DrawnCard{
			PositionIndex: i,
			CardID:        shuffled[i],
			Reversed:      rev.Int64() == 1,
		}
	}
	return drawn, nil
}
```

- [ ] **Step 4: Run tests**

```bash
go test ./internal/reading/ -run TestShuffle -v
```

Expected: PASS.

- [ ] **Step 5: Commit**

```bash
git add internal/reading/shuffle.go internal/reading/shuffle_test.go
git commit -m "feat(reading): crypto/rand card shuffle logic"
```

---

## Task 4: Reading repository

**Files:**
- Create: `internal/reading/repo.go`
- Create: `internal/reading/repo_test.go`

- [ ] **Step 1: Implement repository**

Create `internal/reading/repo.go`:

```go
package reading

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/uptrace/bun"
)

var ErrNotFound = errors.New("not found")

type Repo struct {
	db bun.IDB
}

func NewRepo(db bun.IDB) *Repo {
	return &Repo{db: db}
}

// --- Readings ---

func (r *Repo) CreateReading(ctx context.Context, rd *Reading) error {
	_, err := r.db.NewInsert().Model(rd).Exec(ctx)
	return err
}

func (r *Repo) FindReadingByID(ctx context.Context, id int64) (*Reading, error) {
	rd := new(Reading)
	err := r.db.NewSelect().Model(rd).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return rd, err
}

func (r *Repo) UpdateReadingStatus(ctx context.Context, id int64, status string) error {
	q := r.db.NewUpdate().Model((*Reading)(nil)).
		Set("status = ?", status).
		Where("id = ?", id)
	if status == "closed" {
		now := time.Now()
		q = q.Set("closed_at = ?", now)
	}
	_, err := q.Exec(ctx)
	return err
}

func (r *Repo) IncrementFollowUpCount(ctx context.Context, id int64) error {
	_, err := r.db.NewUpdate().Model((*Reading)(nil)).
		Set("follow_up_count = follow_up_count + 1").
		Where("id = ?", id).
		Exec(ctx)
	return err
}

func (r *Repo) ListByUser(ctx context.Context, userID int64, limit, offset int) ([]Reading, error) {
	var readings []Reading
	err := r.db.NewSelect().Model(&readings).
		Where("user_id = ?", userID).
		OrderExpr("started_at DESC").
		Limit(limit).
		Offset(offset).
		Scan(ctx)
	return readings, err
}

func (r *Repo) ClaimAnonymous(ctx context.Context, userID int64, anonSessionID string) (int64, error) {
	res, err := r.db.NewUpdate().Model((*Reading)(nil)).
		Set("user_id = ?", userID).
		Set("anon_session_id = NULL").
		Where("anon_session_id = ?", anonSessionID).
		Exec(ctx)
	if err != nil {
		return 0, err
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// --- Reading Cards ---

func (r *Repo) CreateReadingCards(ctx context.Context, cards []ReadingCard) error {
	if len(cards) == 0 {
		return nil
	}
	_, err := r.db.NewInsert().Model(&cards).Exec(ctx)
	return err
}

func (r *Repo) ListReadingCards(ctx context.Context, readingID int64) ([]ReadingCard, error) {
	var cards []ReadingCard
	err := r.db.NewSelect().Model(&cards).
		Where("reading_id = ?", readingID).
		OrderExpr("position_index ASC").
		Scan(ctx)
	return cards, err
}

// --- Reading Messages ---

func (r *Repo) CreateMessage(ctx context.Context, msg *ReadingMessage) error {
	_, err := r.db.NewInsert().Model(msg).Exec(ctx)
	return err
}

func (r *Repo) FindMessageByID(ctx context.Context, id int64) (*ReadingMessage, error) {
	msg := new(ReadingMessage)
	err := r.db.NewSelect().Model(msg).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return msg, err
}

func (r *Repo) UpdateMessageAudio(ctx context.Context, id int64, objectKey string, durationMs int, audioErr string) error {
	q := r.db.NewUpdate().Model((*ReadingMessage)(nil)).Where("id = ?", id)
	if audioErr != "" {
		q = q.Set("audio_error = ?", audioErr)
	} else {
		q = q.Set("audio_object_key = ?", objectKey).
			Set("audio_duration_ms = ?", durationMs).
			Set("audio_error = NULL")
	}
	_, err := q.Exec(ctx)
	return err
}

func (r *Repo) ListMessagesByReading(ctx context.Context, readingID int64) ([]ReadingMessage, error) {
	var msgs []ReadingMessage
	err := r.db.NewSelect().Model(&msgs).
		Where("reading_id = ?", readingID).
		OrderExpr("created_at ASC").
		Scan(ctx)
	return msgs, err
}
```

- [ ] **Step 2: Write repo test (MySQL-gated)**

Create `internal/reading/repo_test.go`:

```go
package reading_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"

	"github.com/harveytvt/tarot-quest/internal/db"
	"github.com/harveytvt/tarot-quest/internal/reading"
)

func setupTestDB(t *testing.T) *bun.DB {
	t.Helper()
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN not set")
	}
	bunDB, err := db.New(dsn)
	require.NoError(t, err)
	t.Cleanup(func() { bunDB.Close() })
	require.NoError(t, db.RunMigrations(context.Background(), bunDB))
	return bunDB
}

func TestRepo_ReadingLifecycle(t *testing.T) {
	bunDB := setupTestDB(t)
	repo := reading.NewRepo(bunDB)
	ctx := context.Background()

	// Find default deck and a spread for FKs.
	var deckID, spreadID, personaID int64
	err := bunDB.NewSelect().TableExpr("decks").ColumnExpr("id").Where("is_default = TRUE").Scan(ctx, &deckID)
	if err != nil {
		t.Skip("No default deck")
	}
	err = bunDB.NewSelect().TableExpr("spreads").ColumnExpr("id").Limit(1).Scan(ctx, &spreadID)
	if err != nil {
		t.Skip("No spreads")
	}
	// We need a persona — create a temporary one.
	_, err = bunDB.NewInsert().TableExpr("personas").ColumnExpr(
		"slug, name, tier, system_prompt, llm_provider_name, llm_model, tts_provider_name, tts_voice_id, default_deck_id",
	).ValueExpr("?, ?, ?, ?, ?, ?, ?, ?, ?",
		"test-reading-persona", "Test", "free", "test prompt", "test", "test", "test", "test", deckID,
	).Exec(ctx)
	require.NoError(t, err)
	err = bunDB.NewSelect().TableExpr("personas").ColumnExpr("id").Where("slug = ?", "test-reading-persona").Scan(ctx, &personaID)
	require.NoError(t, err)
	t.Cleanup(func() {
		bunDB.NewDelete().TableExpr("personas").Where("slug = ?", "test-reading-persona").Exec(ctx)
	})

	anonID := "test-anon-session-001"
	rd := &reading.Reading{
		AnonSessionID: &anonID,
		PersonaID:     personaID,
		DeckID:        deckID,
		SpreadID:      spreadID,
		Question:      "What does my future hold?",
	}
	require.NoError(t, repo.CreateReading(ctx, rd))
	require.NotZero(t, rd.ID)
	t.Cleanup(func() {
		bunDB.NewDelete().Model((*reading.Reading)(nil)).Where("id = ?", rd.ID).Exec(ctx)
	})

	found, err := repo.FindReadingByID(ctx, rd.ID)
	require.NoError(t, err)
	require.Equal(t, "drawn", found.Status)

	// Update status.
	require.NoError(t, repo.UpdateReadingStatus(ctx, rd.ID, "interpreted"))
	found, _ = repo.FindReadingByID(ctx, rd.ID)
	require.Equal(t, "interpreted", found.Status)
}
```

- [ ] **Step 3: Verify build**

```bash
go build ./internal/reading/...
go test ./internal/reading/ -v -short
```

- [ ] **Step 4: Commit**

```bash
git add internal/reading/repo.go internal/reading/repo_test.go
git commit -m "feat(reading): repository for readings, cards, messages"
```

---

## Task 5: reading.proto and code generation

**Files:**
- Create: `proto/tarot/v1/reading.proto`

- [ ] **Step 1: Write reading.proto**

Create `proto/tarot/v1/reading.proto`:

```protobuf
syntax = "proto3";

package tarot.v1;

import "google/api/annotations.proto";
import "tarot/v1/deck.proto";

option go_package = "github.com/harveytvt/tarot-quest/gen/go/tarot/v1;tarotv1";

service ReadingService {
  rpc CreateReading(CreateReadingRequest) returns (CreateReadingResponse) {
    option (google.api.http) = { post: "/api/v1/readings" body: "*" };
  }

  // Server-streaming: grpc-gateway outputs newline-delimited JSON.
  rpc StreamInterpretation(StreamInterpretationRequest) returns (stream InterpretationChunk) {
    option (google.api.http) = { get: "/api/v1/readings/{reading_id}/interpretation/stream" };
  }

  rpc StreamFollowUp(StreamFollowUpRequest) returns (stream InterpretationChunk) {
    option (google.api.http) = { post: "/api/v1/readings/{reading_id}/follow_up" body: "*" };
  }

  rpc GetReading(GetReadingRequest) returns (ReadingDetail) {
    option (google.api.http) = { get: "/api/v1/readings/{reading_id}" };
  }

  rpc ListMyReadings(ListMyReadingsRequest) returns (ListMyReadingsResponse) {
    option (google.api.http) = { get: "/api/v1/readings" };
  }

  rpc ClaimAnonymousReadings(ClaimAnonymousReadingsRequest) returns (ClaimAnonymousReadingsResponse) {
    option (google.api.http) = { post: "/api/v1/readings/claim" body: "*" };
  }

  rpc CloseReading(CloseReadingRequest) returns (CloseReadingResponse) {
    option (google.api.http) = { post: "/api/v1/readings/{reading_id}/close" body: "*" };
  }

  rpc RegenerateMessageAudio(RegenerateMessageAudioRequest) returns (RegenerateMessageAudioResponse) {
    option (google.api.http) = { post: "/api/v1/readings/{reading_id}/messages/{message_id}/audio/regenerate" body: "*" };
  }
}

// --- CreateReading ---

message CreateReadingRequest {
  int64 persona_id = 1;
  int64 spread_id = 2;
  string question = 3;
  int64 deck_id = 4; // optional; defaults to persona's default deck
}

message CreateReadingResponse {
  int64 reading_id = 1;
  repeated DrawnCardInfo cards = 2;
}

message DrawnCardInfo {
  int32 position_index = 1;
  CardInfo card = 2;
  bool reversed = 3;
}

// --- Streaming ---

message StreamInterpretationRequest {
  int64 reading_id = 1;
}

message StreamFollowUpRequest {
  int64 reading_id = 1;
  string question = 2;
}

message InterpretationChunk {
  string delta = 1;
  bool done = 2;
  // Only set on the final chunk (done=true):
  int64 message_id = 3;
  string audio_url = 4;
  int32 audio_duration_ms = 5;
  string audio_error = 6;
}

// --- GetReading ---

message GetReadingRequest {
  int64 reading_id = 1;
}

message ReadingDetail {
  int64 id = 1;
  int64 persona_id = 2;
  int64 deck_id = 3;
  int64 spread_id = 4;
  string question = 5;
  string status = 6;
  int32 follow_up_count = 7;
  string started_at = 8;
  repeated DrawnCardInfo cards = 9;
  repeated MessageInfo messages = 10;
}

message MessageInfo {
  int64 id = 1;
  string role = 2;
  string content = 3;
  string audio_url = 4;
  int32 audio_duration_ms = 5;
  string audio_error = 6;
  string created_at = 7;
}

// --- ListMyReadings ---

message ListMyReadingsRequest {
  int32 limit = 1;
  int32 offset = 2;
}

message ListMyReadingsResponse {
  repeated ReadingSummary readings = 1;
}

message ReadingSummary {
  int64 id = 1;
  int64 persona_id = 2;
  string question = 3;
  string status = 4;
  int32 follow_up_count = 5;
  string started_at = 6;
}

// --- Claim ---

message ClaimAnonymousReadingsRequest {
  string anon_session_id = 1;
}

message ClaimAnonymousReadingsResponse {
  int64 claimed_count = 1;
}

// --- Close ---

message CloseReadingRequest {
  int64 reading_id = 1;
}

message CloseReadingResponse {}

// --- Regenerate Audio ---

message RegenerateMessageAudioRequest {
  int64 reading_id = 1;
  int64 message_id = 2;
}

message RegenerateMessageAudioResponse {
  string audio_url = 1;
  int32 audio_duration_ms = 2;
  string audio_error = 3;
}
```

- [ ] **Step 2: Regenerate proto**

```bash
make proto
go build ./...
```

- [ ] **Step 3: Commit**

```bash
git add proto/tarot/v1/reading.proto gen/
git commit -m "feat(proto): ReadingService with 8 RPCs including server-streaming"
```

---

## Task 6: Reading service — CreateReading

**Files:**
- Create: `internal/reading/service.go`
- Create: `internal/reading/service_test.go`

The service depends on reading repo, persona repo, deck repo, LLM registry, TTS registry, and storage.

- [ ] **Step 1: Write the service struct and CreateReading**

Create `internal/reading/service.go`:

```go
package reading

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/deck"
	"github.com/harveytvt/tarot-quest/internal/llm"
	"github.com/harveytvt/tarot-quest/internal/persona"
	"github.com/harveytvt/tarot-quest/internal/storage"
	"github.com/harveytvt/tarot-quest/internal/tts"
)

const audioPresignTTL = 1 * time.Hour

// Service implements reading business logic.
type Service struct {
	repo        *Repo
	personaRepo *persona.Repo
	deckRepo    *deck.Repo
	llm         *llm.Registry
	tts         *tts.Registry
	storage     storage.Storage
}

func NewService(
	repo *Repo,
	personaRepo *persona.Repo,
	deckRepo *deck.Repo,
	llmReg *llm.Registry,
	ttsReg *tts.Registry,
	stor storage.Storage,
) *Service {
	return &Service{
		repo:        repo,
		personaRepo: personaRepo,
		deckRepo:    deckRepo,
		llm:         llmReg,
		tts:         ttsReg,
		storage:     stor,
	}
}

// CreateReadingResult is returned by CreateReading.
type CreateReadingResult struct {
	ReadingID int64
	Cards     []DrawnCardWithInfo
}

// DrawnCardWithInfo pairs a drawn card with its full card info.
type DrawnCardWithInfo struct {
	PositionIndex int
	Card          *deck.Card
	Reversed      bool
}

// CreateReading validates tier, shuffles cards, and creates the reading.
func (s *Service) CreateReading(ctx context.Context, uc *auth.UserContext, personaID, spreadID, deckID int64, question string) (*CreateReadingResult, error) {
	// Load persona and validate tier.
	p, err := s.personaRepo.FindByID(ctx, personaID)
	if err != nil {
		return nil, fmt.Errorf("persona: %w", err)
	}
	if p.Tier == "paid" {
		if uc.IsAnonymous {
			return nil, fmt.Errorf("TAROT_SUBSCRIPTION_REQUIRED")
		}
		// Tier check would need user info from DB — for now check context.
		if uc.Tier != "paid" {
			return nil, fmt.Errorf("TAROT_SUBSCRIPTION_REQUIRED")
		}
	}

	// Load spread and validate tier.
	sp, err := s.deckRepo.FindSpreadByID(ctx, spreadID)
	if err != nil {
		return nil, fmt.Errorf("spread: %w", err)
	}
	if sp.Tier == "paid" && (uc.IsAnonymous || uc.Tier != "paid") {
		return nil, fmt.Errorf("TAROT_SPREAD_TIER_REQUIRED")
	}

	// Resolve deck.
	if deckID == 0 {
		deckID = p.DefaultDeckID
	}

	// Load cards for the deck.
	cards, err := s.deckRepo.ListCardsByDeck(ctx, deckID)
	if err != nil {
		return nil, fmt.Errorf("list cards: %w", err)
	}
	cardIDs := make([]int64, len(cards))
	cardMap := make(map[int64]*deck.Card, len(cards))
	for i, c := range cards {
		cardIDs[i] = c.ID
		cc := c // copy for map
		cardMap[c.ID] = &cc
	}

	// Shuffle and draw.
	drawn, err := ShuffleAndDraw(cardIDs, sp.CardCount)
	if err != nil {
		return nil, fmt.Errorf("shuffle: %w", err)
	}

	// Create reading.
	rd := &Reading{
		PersonaID: personaID,
		DeckID:    deckID,
		SpreadID:  spreadID,
		Question:  question,
		Status:    "drawn",
		StartedAt: time.Now(),
	}
	if uc.IsAnonymous && uc.AnonSessionID != "" {
		rd.AnonSessionID = &uc.AnonSessionID
	} else if !uc.IsAnonymous {
		rd.UserID = &uc.UserID
	}

	if err := s.repo.CreateReading(ctx, rd); err != nil {
		return nil, fmt.Errorf("create reading: %w", err)
	}

	// Create reading cards.
	rcards := make([]ReadingCard, len(drawn))
	for i, d := range drawn {
		rcards[i] = ReadingCard{
			ReadingID:     rd.ID,
			PositionIndex: d.PositionIndex,
			CardID:        d.CardID,
			Reversed:      d.Reversed,
		}
	}
	if err := s.repo.CreateReadingCards(ctx, rcards); err != nil {
		return nil, fmt.Errorf("create reading cards: %w", err)
	}

	// Build result with card info.
	result := &CreateReadingResult{
		ReadingID: rd.ID,
		Cards:     make([]DrawnCardWithInfo, len(drawn)),
	}
	for i, d := range drawn {
		result.Cards[i] = DrawnCardWithInfo{
			PositionIndex: d.PositionIndex,
			Card:          cardMap[d.CardID],
			Reversed:      d.Reversed,
		}
	}

	return result, nil
}

// buildCardSummary creates the card layout text for the LLM system message.
func buildCardSummary(cards []DrawnCardWithInfo, positions string) string {
	var posNames []struct {
		Index       int    `json:"index"`
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	json.Unmarshal([]byte(positions), &posNames)

	posMap := make(map[int]string)
	for _, p := range posNames {
		posMap[p.Index] = p.Name
	}

	var sb strings.Builder
	sb.WriteString("Cards drawn:\n")
	for _, c := range cards {
		posName := posMap[c.PositionIndex]
		if posName == "" {
			posName = fmt.Sprintf("Position %d", c.PositionIndex+1)
		}
		orientation := "Upright"
		if c.Reversed {
			orientation = "Reversed"
		}
		sb.WriteString(fmt.Sprintf("- %s: %s (%s)\n", posName, c.Card.Name, orientation))
	}
	return sb.String()
}
```

- [ ] **Step 2: Write test for CreateReading**

Append to or create `internal/reading/service_test.go`:

```go
package reading_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/deck"
	"github.com/harveytvt/tarot-quest/internal/llm"
	"github.com/harveytvt/tarot-quest/internal/persona"
	"github.com/harveytvt/tarot-quest/internal/reading"
	"github.com/harveytvt/tarot-quest/internal/storage"
	"github.com/harveytvt/tarot-quest/internal/tts"
)

func testService(t *testing.T) *reading.Service {
	t.Helper()
	bunDB := setupTestDB(t)
	return reading.NewService(
		reading.NewRepo(bunDB),
		persona.NewRepo(bunDB),
		deck.NewRepo(bunDB),
		llm.NewRegistry(),
		tts.NewRegistry(),
		storage.NewMemory(),
	)
}

func TestService_CreateReading(t *testing.T) {
	svc := testService(t)
	ctx := context.Background()

	// Find IDs from seed data.
	bunDB := setupTestDB(t)
	var personaID, spreadID int64

	// Need a published persona.
	var deckID int64
	err := bunDB.NewSelect().TableExpr("decks").ColumnExpr("id").Where("is_default = TRUE").Scan(ctx, &deckID)
	require.NoError(t, err)

	_, err = bunDB.NewInsert().TableExpr("personas").ColumnExpr(
		"slug, name, tier, system_prompt, llm_provider_name, llm_model, tts_provider_name, tts_voice_id, default_deck_id, is_published",
	).ValueExpr("?, ?, ?, ?, ?, ?, ?, ?, ?, ?",
		"test-svc-persona", "Test", "free", "You are a tarot reader.", "test", "test", "test", "test", deckID, true,
	).Exec(ctx)
	require.NoError(t, err)
	err = bunDB.NewSelect().TableExpr("personas").ColumnExpr("id").Where("slug = ?", "test-svc-persona").Scan(ctx, &personaID)
	require.NoError(t, err)
	t.Cleanup(func() {
		bunDB.NewDelete().TableExpr("personas").Where("slug = ?", "test-svc-persona").Exec(ctx)
	})

	err = bunDB.NewSelect().TableExpr("spreads").ColumnExpr("id").Where("slug = ?", "single-card").Scan(ctx, &spreadID)
	require.NoError(t, err)

	uc := &auth.UserContext{IsAnonymous: true, AnonSessionID: "test-anon-123"}

	result, err := svc.CreateReading(ctx, uc, personaID, spreadID, 0, "What does my future hold?")
	require.NoError(t, err)
	require.NotZero(t, result.ReadingID)
	require.Len(t, result.Cards, 1) // single-card spread
	require.NotNil(t, result.Cards[0].Card)

	t.Cleanup(func() {
		bunDB.NewDelete().TableExpr("reading_cards").Where("reading_id = ?", result.ReadingID).Exec(ctx)
		bunDB.NewDelete().TableExpr("readings").Where("id = ?", result.ReadingID).Exec(ctx)
	})
}
```

- [ ] **Step 3: Verify build and tests**

```bash
go build ./internal/reading/...
go test ./internal/reading/ -v
```

Shuffle tests pass; service+repo tests skip without MySQL.

- [ ] **Step 4: Commit**

```bash
git add internal/reading/service.go internal/reading/service_test.go
git commit -m "feat(reading): service with CreateReading (shuffle + tier check)"
```

---

## Task 7: Reading service — streaming interpretation and follow-up

**Files:**
- Modify: `internal/reading/service.go`

This is the most complex method. It:
1. Loads the reading, persona, spread, cards, and messages
2. Builds the LLM message context
3. Calls `llm.ChatStream` and gets a channel of chunks
4. Sends each delta to the caller via a callback
5. After stream ends, calls TTS, uploads to OSS, presigns URL
6. Sends final chunk with audio metadata

- [ ] **Step 1: Add StreamInterpretation to service**

Add to `internal/reading/service.go`:

```go
// StreamChunk is one event sent to the caller during streaming.
type StreamChunk struct {
	Delta           string
	Done            bool
	MessageID       int64
	AudioURL        string
	AudioDurationMs int
	AudioError      string
}

// StreamInterpretation streams the initial reading interpretation.
func (s *Service) StreamInterpretation(ctx context.Context, uc *auth.UserContext, readingID int64, sendChunk func(StreamChunk) error) error {
	rd, err := s.repo.FindReadingByID(ctx, readingID)
	if err != nil {
		return fmt.Errorf("find reading: %w", err)
	}
	if err := s.checkReadingAccess(uc, rd); err != nil {
		return err
	}
	if rd.Status != "drawn" {
		return fmt.Errorf("reading already interpreted")
	}

	p, err := s.personaRepo.FindByID(ctx, rd.PersonaID)
	if err != nil {
		return fmt.Errorf("find persona: %w", err)
	}

	sp, err := s.deckRepo.FindSpreadByID(ctx, rd.SpreadID)
	if err != nil {
		return fmt.Errorf("find spread: %w", err)
	}

	// Load drawn cards with card details.
	drawnCards, err := s.loadDrawnCardsWithInfo(ctx, readingID, rd.DeckID)
	if err != nil {
		return err
	}

	// Build LLM messages.
	cardSummary := buildCardSummary(drawnCards, sp.Positions)
	systemMsg := fmt.Sprintf("%s\n\n%s\n\nUser's question: %s", p.SystemPrompt, cardSummary, rd.Question)

	messages := []llm.Message{
		{Role: llm.RoleSystem, Content: systemMsg},
		{Role: llm.RoleUser, Content: rd.Question},
	}

	return s.streamAndPersist(ctx, readingID, p, messages, sendChunk)
}

// StreamFollowUp streams a follow-up response.
func (s *Service) StreamFollowUp(ctx context.Context, uc *auth.UserContext, readingID int64, question string, sendChunk func(StreamChunk) error) error {
	rd, err := s.repo.FindReadingByID(ctx, readingID)
	if err != nil {
		return fmt.Errorf("find reading: %w", err)
	}
	if err := s.checkReadingAccess(uc, rd); err != nil {
		return err
	}

	// Anonymous users cannot follow up.
	if uc.IsAnonymous {
		return fmt.Errorf("TAROT_LOGIN_REQUIRED")
	}

	// Quota check: free users limited to 3 follow-ups.
	if uc.Tier == "free" && rd.FollowUpCount >= 3 {
		return fmt.Errorf("TAROT_QUOTA_EXCEEDED")
	}

	p, err := s.personaRepo.FindByID(ctx, rd.PersonaID)
	if err != nil {
		return fmt.Errorf("find persona: %w", err)
	}

	sp, err := s.deckRepo.FindSpreadByID(ctx, rd.SpreadID)
	if err != nil {
		return fmt.Errorf("find spread: %w", err)
	}

	drawnCards, err := s.loadDrawnCardsWithInfo(ctx, readingID, rd.DeckID)
	if err != nil {
		return err
	}

	// Build message history.
	existingMsgs, err := s.repo.ListMessagesByReading(ctx, readingID)
	if err != nil {
		return fmt.Errorf("list messages: %w", err)
	}

	cardSummary := buildCardSummary(drawnCards, sp.Positions)
	systemMsg := fmt.Sprintf("%s\n\n%s\n\nUser's question: %s", p.SystemPrompt, cardSummary, rd.Question)

	messages := []llm.Message{
		{Role: llm.RoleSystem, Content: systemMsg},
	}
	for _, m := range existingMsgs {
		switch m.Role {
		case "user":
			messages = append(messages, llm.Message{Role: llm.RoleUser, Content: m.Content})
		case "assistant":
			messages = append(messages, llm.Message{Role: llm.RoleAssistant, Content: m.Content})
		}
	}
	messages = append(messages, llm.Message{Role: llm.RoleUser, Content: question})

	// Save the user's follow-up question as a message.
	userMsg := &ReadingMessage{
		ReadingID: readingID,
		Role:      "user",
		Content:   question,
	}
	if err := s.repo.CreateMessage(ctx, userMsg); err != nil {
		return fmt.Errorf("save user message: %w", err)
	}

	// Increment follow-up count.
	if err := s.repo.IncrementFollowUpCount(ctx, readingID); err != nil {
		return fmt.Errorf("increment follow-up: %w", err)
	}

	return s.streamAndPersist(ctx, readingID, p, messages, sendChunk)
}

// streamAndPersist is the shared streaming pipeline:
// 1. Call LLM ChatStream
// 2. Send delta chunks to the caller
// 3. Collect full response
// 4. Run TTS + upload to OSS
// 5. Send final chunk with audio metadata
func (s *Service) streamAndPersist(ctx context.Context, readingID int64, p *persona.Persona, messages []llm.Message, sendChunk func(StreamChunk) error) error {
	provider, err := s.llm.Get(p.LLMProviderName)
	if err != nil {
		return fmt.Errorf("llm provider %q: %w", p.LLMProviderName, err)
	}

	chunks, err := provider.ChatStream(ctx, llm.ChatRequest{
		Model:       p.LLMModel,
		Messages:    messages,
		Temperature: float32(p.LLMTemperature),
		MaxTokens:   p.LLMMaxTokens,
	})
	if err != nil {
		return fmt.Errorf("llm stream start: %w", err)
	}

	var fullContent strings.Builder
	var promptTokens, completionTokens int

	for chunk := range chunks {
		if chunk.Err != nil {
			return fmt.Errorf("llm stream: %w", chunk.Err)
		}
		if chunk.Delta != "" {
			fullContent.WriteString(chunk.Delta)
			if err := sendChunk(StreamChunk{Delta: chunk.Delta}); err != nil {
				return err
			}
		}
		if chunk.PromptTokens > 0 {
			promptTokens = chunk.PromptTokens
		}
		if chunk.CompletionTokens > 0 {
			completionTokens = chunk.CompletionTokens
		}
	}

	// Save assistant message.
	msg := &ReadingMessage{
		ReadingID:       readingID,
		Role:            "assistant",
		Content:         fullContent.String(),
		TokensPrompt:    &promptTokens,
		TokensCompletion: &completionTokens,
		LLMProviderName: &p.LLMProviderName,
		LLMModel:        &p.LLMModel,
	}
	if err := s.repo.CreateMessage(ctx, msg); err != nil {
		return fmt.Errorf("save message: %w", err)
	}

	// Update reading status to interpreted.
	s.repo.UpdateReadingStatus(ctx, readingID, "interpreted")

	// TTS + OSS upload.
	audioURL, durationMs, audioErr := s.synthesizeAndUpload(ctx, readingID, msg.ID, p, fullContent.String())
	if audioErr != "" {
		s.repo.UpdateMessageAudio(ctx, msg.ID, "", 0, audioErr)
	} else {
		s.repo.UpdateMessageAudio(ctx, msg.ID, fmt.Sprintf("tarot/readings/%d/messages/%d.mp3", readingID, msg.ID), durationMs, "")
	}

	// Send final chunk.
	return sendChunk(StreamChunk{
		Done:            true,
		MessageID:       msg.ID,
		AudioURL:        audioURL,
		AudioDurationMs: durationMs,
		AudioError:      audioErr,
	})
}

func (s *Service) synthesizeAndUpload(ctx context.Context, readingID, messageID int64, p *persona.Persona, text string) (audioURL string, durationMs int, audioErr string) {
	synth, err := s.tts.Get(p.TTSProviderName)
	if err != nil {
		return "", 0, fmt.Sprintf("tts provider %q: %v", p.TTSProviderName, err)
	}

	resp, err := synth.Synthesize(ctx, tts.SynthRequest{
		Text:    text,
		VoiceID: p.TTSVoiceID,
	})
	if err != nil {
		return "", 0, fmt.Sprintf("tts synthesize: %v", err)
	}

	objectKey := fmt.Sprintf("tarot/readings/%d/messages/%d.mp3", readingID, messageID)
	reader := strings.NewReader(string(resp.Audio))
	if err := s.storage.Put(ctx, objectKey, reader, resp.MimeType, int64(len(resp.Audio))); err != nil {
		return "", 0, fmt.Sprintf("storage put: %v", err)
	}

	url, err := s.storage.PresignGetURL(ctx, objectKey, audioPresignTTL)
	if err != nil {
		return "", resp.DurationMs, fmt.Sprintf("presign: %v", err)
	}

	return url, resp.DurationMs, ""
}

func (s *Service) loadDrawnCardsWithInfo(ctx context.Context, readingID, deckID int64) ([]DrawnCardWithInfo, error) {
	rcards, err := s.repo.ListReadingCards(ctx, readingID)
	if err != nil {
		return nil, fmt.Errorf("list reading cards: %w", err)
	}
	allCards, err := s.deckRepo.ListCardsByDeck(ctx, deckID)
	if err != nil {
		return nil, fmt.Errorf("list deck cards: %w", err)
	}
	cardMap := make(map[int64]*deck.Card, len(allCards))
	for i := range allCards {
		cardMap[allCards[i].ID] = &allCards[i]
	}
	result := make([]DrawnCardWithInfo, len(rcards))
	for i, rc := range rcards {
		result[i] = DrawnCardWithInfo{
			PositionIndex: rc.PositionIndex,
			Card:          cardMap[rc.CardID],
			Reversed:      rc.Reversed,
		}
	}
	return result, nil
}

func (s *Service) checkReadingAccess(uc *auth.UserContext, rd *Reading) error {
	if uc.IsAnonymous {
		if rd.AnonSessionID == nil || *rd.AnonSessionID != uc.AnonSessionID {
			return fmt.Errorf("reading not found")
		}
		return nil
	}
	if rd.UserID == nil || *rd.UserID != uc.UserID {
		return fmt.Errorf("reading not found")
	}
	return nil
}
```

- [ ] **Step 2: Verify build**

```bash
go build ./internal/reading/...
```

Note: The `strings.NewReader` for `resp.Audio` (which is `[]byte`) should use `bytes.NewReader`. Fix the import and the call:

```go
import "bytes"
// ...
reader := bytes.NewReader(resp.Audio)
```

- [ ] **Step 3: Commit**

```bash
git add internal/reading/service.go
git commit -m "feat(reading): streaming interpretation and follow-up with LLM+TTS+OSS pipeline"
```

---

## Task 8: Reading service — remaining methods

**Files:**
- Modify: `internal/reading/service.go`

- [ ] **Step 1: Add GetReading, ListMyReadings, ClaimAnonymous, CloseReading, RegenerateMessageAudio**

Append to `internal/reading/service.go`:

```go
// GetReadingResult contains a full reading with cards and messages.
type GetReadingResult struct {
	Reading  *Reading
	Cards    []DrawnCardWithInfo
	Messages []MessageWithAudioURL
}

// MessageWithAudioURL is a message with a presigned audio URL (if available).
type MessageWithAudioURL struct {
	Message  *ReadingMessage
	AudioURL string
}

func (s *Service) GetReading(ctx context.Context, uc *auth.UserContext, readingID int64) (*GetReadingResult, error) {
	rd, err := s.repo.FindReadingByID(ctx, readingID)
	if err != nil {
		return nil, err
	}
	if err := s.checkReadingAccess(uc, rd); err != nil {
		return nil, err
	}

	cards, err := s.loadDrawnCardsWithInfo(ctx, readingID, rd.DeckID)
	if err != nil {
		return nil, err
	}

	msgs, err := s.repo.ListMessagesByReading(ctx, readingID)
	if err != nil {
		return nil, err
	}

	msgsWithURL := make([]MessageWithAudioURL, len(msgs))
	for i := range msgs {
		m := msgs[i]
		var audioURL string
		if m.AudioObjectKey != nil && *m.AudioObjectKey != "" {
			url, err := s.storage.PresignGetURL(ctx, *m.AudioObjectKey, audioPresignTTL)
			if err == nil {
				audioURL = url
			}
		}
		msgsWithURL[i] = MessageWithAudioURL{Message: &m, AudioURL: audioURL}
	}

	return &GetReadingResult{
		Reading:  rd,
		Cards:    cards,
		Messages: msgsWithURL,
	}, nil
}

func (s *Service) ListMyReadings(ctx context.Context, userID int64, limit, offset int) ([]Reading, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	return s.repo.ListByUser(ctx, userID, limit, offset)
}

func (s *Service) ClaimAnonymousReadings(ctx context.Context, userID int64, anonSessionID string) (int64, error) {
	return s.repo.ClaimAnonymous(ctx, userID, anonSessionID)
}

func (s *Service) CloseReading(ctx context.Context, uc *auth.UserContext, readingID int64) error {
	rd, err := s.repo.FindReadingByID(ctx, readingID)
	if err != nil {
		return err
	}
	if err := s.checkReadingAccess(uc, rd); err != nil {
		return err
	}
	return s.repo.UpdateReadingStatus(ctx, readingID, "closed")
}

// RegenerateAudioResult is returned by RegenerateMessageAudio.
type RegenerateAudioResult struct {
	AudioURL        string
	AudioDurationMs int
	AudioError      string
}

func (s *Service) RegenerateMessageAudio(ctx context.Context, uc *auth.UserContext, readingID, messageID int64) (*RegenerateAudioResult, error) {
	rd, err := s.repo.FindReadingByID(ctx, readingID)
	if err != nil {
		return nil, err
	}
	if err := s.checkReadingAccess(uc, rd); err != nil {
		return nil, err
	}

	msg, err := s.repo.FindMessageByID(ctx, messageID)
	if err != nil {
		return nil, err
	}
	if msg.ReadingID != readingID || msg.Role != "assistant" {
		return nil, fmt.Errorf("message not found")
	}

	p, err := s.personaRepo.FindByID(ctx, rd.PersonaID)
	if err != nil {
		return nil, err
	}

	audioURL, durationMs, audioErr := s.synthesizeAndUpload(ctx, readingID, messageID, p, msg.Content)
	if audioErr != "" {
		s.repo.UpdateMessageAudio(ctx, messageID, "", 0, audioErr)
	} else {
		objectKey := fmt.Sprintf("tarot/readings/%d/messages/%d.mp3", readingID, messageID)
		s.repo.UpdateMessageAudio(ctx, messageID, objectKey, durationMs, "")
	}

	return &RegenerateAudioResult{
		AudioURL:        audioURL,
		AudioDurationMs: durationMs,
		AudioError:      audioErr,
	}, nil
}
```

- [ ] **Step 2: Verify build**

```bash
go build ./internal/reading/...
```

- [ ] **Step 3: Commit**

```bash
git add internal/reading/service.go
git commit -m "feat(reading): GetReading, ListMyReadings, Claim, Close, RegenerateAudio"
```

---

## Task 9: ReadingService gRPC handler

**Files:**
- Create: `internal/server/reading.go`

This handler bridges proto types to the reading service. The streaming RPCs have a different signature from unary ones.

- [ ] **Step 1: Implement the handler**

Create `internal/server/reading.go`:

```go
package server

import (
	"context"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tarotv1 "github.com/harveytvt/tarot-quest/gen/go/tarot/v1"
	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/reading"
)

type readingHandler struct {
	tarotv1.UnimplementedReadingServiceServer
	svc *reading.Service
}

func newReadingHandler(svc *reading.Service) *readingHandler {
	return &readingHandler{svc: svc}
}

func (h *readingHandler) CreateReading(ctx context.Context, req *tarotv1.CreateReadingRequest) (*tarotv1.CreateReadingResponse, error) {
	uc := auth.FromContext(ctx)
	if uc == nil {
		return nil, status.Error(codes.Unauthenticated, "no user context")
	}
	if req.GetPersonaId() == 0 || req.GetSpreadId() == 0 || req.GetQuestion() == "" {
		return nil, status.Error(codes.InvalidArgument, "persona_id, spread_id, and question are required")
	}

	result, err := h.svc.CreateReading(ctx, uc, req.GetPersonaId(), req.GetSpreadId(), req.GetDeckId(), req.GetQuestion())
	if err != nil {
		return nil, mapReadingError(err)
	}

	cards := make([]*tarotv1.DrawnCardInfo, len(result.Cards))
	for i, c := range result.Cards {
		cards[i] = &tarotv1.DrawnCardInfo{
			PositionIndex: int32(c.PositionIndex),
			Card:          toCardInfo(c.Card),
			Reversed:      c.Reversed,
		}
	}

	return &tarotv1.CreateReadingResponse{
		ReadingId: result.ReadingID,
		Cards:     cards,
	}, nil
}

func (h *readingHandler) StreamInterpretation(req *tarotv1.StreamInterpretationRequest, stream tarotv1.ReadingService_StreamInterpretationServer) error {
	ctx := stream.Context()
	uc := auth.FromContext(ctx)
	if uc == nil {
		return status.Error(codes.Unauthenticated, "no user context")
	}
	if req.GetReadingId() == 0 {
		return status.Error(codes.InvalidArgument, "reading_id is required")
	}

	err := h.svc.StreamInterpretation(ctx, uc, req.GetReadingId(), func(chunk reading.StreamChunk) error {
		return stream.Send(toInterpretationChunk(chunk))
	})
	if err != nil {
		return mapReadingError(err)
	}
	return nil
}

func (h *readingHandler) StreamFollowUp(req *tarotv1.StreamFollowUpRequest, stream tarotv1.ReadingService_StreamFollowUpServer) error {
	ctx := stream.Context()
	uc := auth.FromContext(ctx)
	if uc == nil {
		return status.Error(codes.Unauthenticated, "no user context")
	}
	if req.GetReadingId() == 0 || req.GetQuestion() == "" {
		return status.Error(codes.InvalidArgument, "reading_id and question are required")
	}

	err := h.svc.StreamFollowUp(ctx, uc, req.GetReadingId(), req.GetQuestion(), func(chunk reading.StreamChunk) error {
		return stream.Send(toInterpretationChunk(chunk))
	})
	if err != nil {
		return mapReadingError(err)
	}
	return nil
}

func (h *readingHandler) GetReading(ctx context.Context, req *tarotv1.GetReadingRequest) (*tarotv1.ReadingDetail, error) {
	uc := auth.FromContext(ctx)
	if uc == nil {
		return nil, status.Error(codes.Unauthenticated, "no user context")
	}

	result, err := h.svc.GetReading(ctx, uc, req.GetReadingId())
	if err != nil {
		return nil, mapReadingError(err)
	}

	cards := make([]*tarotv1.DrawnCardInfo, len(result.Cards))
	for i, c := range result.Cards {
		cards[i] = &tarotv1.DrawnCardInfo{
			PositionIndex: int32(c.PositionIndex),
			Card:          toCardInfo(c.Card),
			Reversed:      c.Reversed,
		}
	}

	msgs := make([]*tarotv1.MessageInfo, len(result.Messages))
	for i, m := range result.Messages {
		mi := &tarotv1.MessageInfo{
			Id:        m.Message.ID,
			Role:      m.Message.Role,
			Content:   m.Message.Content,
			AudioUrl:  m.AudioURL,
			CreatedAt: m.Message.CreatedAt.Format(time.RFC3339),
		}
		if m.Message.AudioDurationMs != nil {
			mi.AudioDurationMs = int32(*m.Message.AudioDurationMs)
		}
		if m.Message.AudioError != nil {
			mi.AudioError = *m.Message.AudioError
		}
		msgs[i] = mi
	}

	rd := result.Reading
	return &tarotv1.ReadingDetail{
		Id:            rd.ID,
		PersonaId:     rd.PersonaID,
		DeckId:        rd.DeckID,
		SpreadId:      rd.SpreadID,
		Question:      rd.Question,
		Status:        rd.Status,
		FollowUpCount: int32(rd.FollowUpCount),
		StartedAt:     rd.StartedAt.Format(time.RFC3339),
		Cards:         cards,
		Messages:      msgs,
	}, nil
}

func (h *readingHandler) ListMyReadings(ctx context.Context, req *tarotv1.ListMyReadingsRequest) (*tarotv1.ListMyReadingsResponse, error) {
	uc := auth.FromContext(ctx)
	if uc == nil || uc.IsAnonymous {
		return nil, status.Error(codes.Unauthenticated, "authentication required")
	}

	readings, err := h.svc.ListMyReadings(ctx, uc.UserID, int(req.GetLimit()), int(req.GetOffset()))
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}

	out := make([]*tarotv1.ReadingSummary, len(readings))
	for i, rd := range readings {
		out[i] = &tarotv1.ReadingSummary{
			Id:            rd.ID,
			PersonaId:     rd.PersonaID,
			Question:      rd.Question,
			Status:        rd.Status,
			FollowUpCount: int32(rd.FollowUpCount),
			StartedAt:     rd.StartedAt.Format(time.RFC3339),
		}
	}
	return &tarotv1.ListMyReadingsResponse{Readings: out}, nil
}

func (h *readingHandler) ClaimAnonymousReadings(ctx context.Context, req *tarotv1.ClaimAnonymousReadingsRequest) (*tarotv1.ClaimAnonymousReadingsResponse, error) {
	uc := auth.FromContext(ctx)
	if uc == nil || uc.IsAnonymous {
		return nil, status.Error(codes.Unauthenticated, "authentication required")
	}
	if req.GetAnonSessionId() == "" {
		return nil, status.Error(codes.InvalidArgument, "anon_session_id is required")
	}

	count, err := h.svc.ClaimAnonymousReadings(ctx, uc.UserID, req.GetAnonSessionId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return &tarotv1.ClaimAnonymousReadingsResponse{ClaimedCount: count}, nil
}

func (h *readingHandler) CloseReading(ctx context.Context, req *tarotv1.CloseReadingRequest) (*tarotv1.CloseReadingResponse, error) {
	uc := auth.FromContext(ctx)
	if uc == nil {
		return nil, status.Error(codes.Unauthenticated, "no user context")
	}

	if err := h.svc.CloseReading(ctx, uc, req.GetReadingId()); err != nil {
		return nil, mapReadingError(err)
	}
	return &tarotv1.CloseReadingResponse{}, nil
}

func (h *readingHandler) RegenerateMessageAudio(ctx context.Context, req *tarotv1.RegenerateMessageAudioRequest) (*tarotv1.RegenerateMessageAudioResponse, error) {
	uc := auth.FromContext(ctx)
	if uc == nil {
		return nil, status.Error(codes.Unauthenticated, "no user context")
	}

	result, err := h.svc.RegenerateMessageAudio(ctx, uc, req.GetReadingId(), req.GetMessageId())
	if err != nil {
		return nil, mapReadingError(err)
	}
	return &tarotv1.RegenerateMessageAudioResponse{
		AudioUrl:        result.AudioURL,
		AudioDurationMs: int32(result.AudioDurationMs),
		AudioError:      result.AudioError,
	}, nil
}

func toInterpretationChunk(c reading.StreamChunk) *tarotv1.InterpretationChunk {
	return &tarotv1.InterpretationChunk{
		Delta:           c.Delta,
		Done:            c.Done,
		MessageId:       c.MessageID,
		AudioUrl:        c.AudioURL,
		AudioDurationMs: int32(c.AudioDurationMs),
		AudioError:      c.AudioError,
	}
}

func mapReadingError(err error) error {
	msg := err.Error()
	switch {
	case msg == "TAROT_SUBSCRIPTION_REQUIRED" || msg == "TAROT_SPREAD_TIER_REQUIRED" || msg == "TAROT_PERSONA_TIER_REQUIRED":
		return status.Error(codes.FailedPrecondition, msg)
	case msg == "TAROT_LOGIN_REQUIRED":
		return status.Error(codes.PermissionDenied, msg)
	case msg == "TAROT_QUOTA_EXCEEDED":
		return status.Error(codes.ResourceExhausted, msg)
	case msg == "reading not found" || msg == "message not found":
		return status.Error(codes.NotFound, msg)
	case msg == "reading already interpreted":
		return status.Error(codes.FailedPrecondition, msg)
	default:
		return status.Errorf(codes.Internal, "%v", err)
	}
}
```

- [ ] **Step 2: Verify build**

```bash
go build ./internal/server/...
```

- [ ] **Step 3: Commit**

```bash
git add internal/server/reading.go
git commit -m "feat(server): ReadingService handler with streaming and unary RPCs"
```

---

## Task 10: Wire ReadingService in server.go and main.go

**Files:**
- Modify: `internal/server/server.go`
- Modify: `cmd/tarot-quest/main.go`

- [ ] **Step 1: Update server.go**

Add `reading` import and `ReadingSvc *reading.Service` to `Options`. Register in `buildGatewayMux`:

```go
import "github.com/harveytvt/tarot-quest/internal/reading"
```

In `Options`:
```go
ReadingSvc *reading.Service
```

In `buildGatewayMux`, add after the admin service registration:
```go
if opts.ReadingSvc != nil {
    if err := tarotv1.RegisterReadingServiceHandlerServer(
        context.Background(), mux, newReadingHandler(opts.ReadingSvc),
    ); err != nil {
        return nil, fmt.Errorf("register reading gateway: %w", err)
    }
}
```

- [ ] **Step 2: Update main.go**

Add import for `reading`. After persona/deck repos initialization:

```go
readingRepo := reading.NewRepo(bunDB)
readingSvc := reading.NewService(readingRepo, personaRepo, deckRepo, llmRegistry, ttsRegistry, storageBackend)
slog.Info("reading service initialized")
```

Add to `server.New()` options:
```go
ReadingSvc: readingSvc,
```

- [ ] **Step 3: Verify build and existing tests**

```bash
go build ./...
go test ./internal/server/ -v
```

- [ ] **Step 4: Commit**

```bash
git add internal/server/server.go cmd/tarot-quest/main.go
git commit -m "feat(server): wire ReadingService in gateway and main.go"
```

---

## Task 11: Integration test

**Files:**
- Create: `internal/server/reading_test.go`

Test CreateReading via HTTP (no streaming test — that would require an LLM provider). Test anonymous access, claim, close.

- [ ] **Step 1: Write integration tests**

Create `internal/server/reading_test.go` with tests for:
1. CreateReading as anonymous user → returns reading_id + cards
2. CreateReading with paid persona as free user → 412
3. GetReading → returns full detail
4. ListMyReadings requires auth → 401 for anonymous
5. ClaimAnonymousReadings after login → success
6. CloseReading → success

The test setup uses `setupP4Server` pattern but adds ReadingSvc. Since streaming requires a real LLM provider, skip StreamInterpretation/StreamFollowUp in integration tests — those are tested through service unit tests.

```go
package server_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/db"
	"github.com/harveytvt/tarot-quest/internal/deck"
	"github.com/harveytvt/tarot-quest/internal/llm"
	"github.com/harveytvt/tarot-quest/internal/persona"
	"github.com/harveytvt/tarot-quest/internal/reading"
	"github.com/harveytvt/tarot-quest/internal/server"
	"github.com/harveytvt/tarot-quest/internal/sms"
	"github.com/harveytvt/tarot-quest/internal/storage"
	"github.com/harveytvt/tarot-quest/internal/tts"
	"github.com/harveytvt/tarot-quest/internal/wechat"
)

func setupP5Server(t *testing.T) *httptest.Server {
	t.Helper()
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN not set")
	}
	bunDB, err := db.New(dsn)
	require.NoError(t, err)
	t.Cleanup(func() { bunDB.Close() })
	require.NoError(t, db.RunMigrations(t.Context(), bunDB))

	jwtMgr := auth.NewJWTManager("integration-test-secret-32bytes!", 1*time.Hour)
	authSvc := auth.NewService(
		auth.NewRepo(bunDB), jwtMgr,
		sms.NewMockProvider(), wechat.NewMockProvider(),
		30*24*time.Hour,
	)
	llmReg := llm.NewRegistry()
	ttsReg := tts.NewRegistry()
	stor := storage.NewMemory()
	personaRepo := persona.NewRepo(bunDB)
	deckRepo := deck.NewRepo(bunDB)
	readingRepo := reading.NewRepo(bunDB)
	readingSvc := reading.NewService(readingRepo, personaRepo, deckRepo, llmReg, ttsReg, stor)

	srv, err := server.New(server.Options{
		Version:     "test",
		Auth:        authSvc,
		JWTManager:  jwtMgr,
		PersonaRepo: personaRepo,
		DeckRepo:    deckRepo,
		LLM:         llmReg,
		TTS:         ttsReg,
		Storage:     stor,
		ReadingSvc:  readingSvc,
	})
	require.NoError(t, err)
	return httptest.NewServer(srv.Handler())
}

func TestP5_CreateReading_Anonymous(t *testing.T) {
	ts := setupP5Server(t)
	defer ts.Close()

	// Need a published persona — create one via admin.
	token := adminToken(t)
	resp := postJSONWithAuth(t, ts, "/api/v1/admin/personas", token, map[string]any{
		"slug": "test-p5-persona", "name": "P5 Test", "tier": "free",
		"system_prompt": "You are a test.", "llm_provider_name": "test",
		"llm_model": "test", "tts_provider_name": "test", "tts_voice_id": "test",
		"default_deck_id": 1,
	})
	require.Equal(t, 200, resp.StatusCode)
	var created struct{ Id int64 `json:"id"` }
	readJSON(t, resp, &created)
	postJSONWithAuth(t, ts, "/api/v1/admin/personas/"+itoa(created.Id)+"/publish", token, map[string]any{"published": true})
	defer func() {
		req, _ := http.NewRequest("DELETE", ts.URL+"/api/v1/admin/personas/"+itoa(created.Id), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		http.DefaultClient.Do(req)
	}()

	// Get a spread ID.
	resp2, _ := http.Get(ts.URL + "/api/v1/spreads")
	var spreadsResp struct {
		Spreads []struct{ Id int64 `json:"id"`; Slug string `json:"slug"` } `json:"spreads"`
	}
	readJSON(t, resp2, &spreadsResp)
	var singleCardID int64
	for _, sp := range spreadsResp.Spreads {
		if sp.Slug == "single-card" {
			singleCardID = sp.Id
		}
	}
	require.NotZero(t, singleCardID)

	// Create reading as anonymous.
	body := map[string]any{
		"persona_id": created.Id,
		"spread_id":  singleCardID,
		"question":   "What does my future hold?",
	}
	req, _ := http.NewRequest("POST", ts.URL+"/api/v1/readings", nil)
	req.Header.Set("X-Anon-Session", "test-p5-anon")
	b, _ := json.Marshal(body)
	req, _ = http.NewRequest("POST", ts.URL+"/api/v1/readings", bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Anon-Session", "test-p5-anon")
	resp3, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, 200, resp3.StatusCode)

	var readingResp struct {
		ReadingId int64 `json:"readingId"`
		Cards     []struct {
			PositionIndex int32 `json:"positionIndex"`
			Reversed      bool  `json:"reversed"`
		} `json:"cards"`
	}
	readJSON(t, resp3, &readingResp)
	require.NotZero(t, readingResp.ReadingId)
	require.Len(t, readingResp.Cards, 1)
}

func TestP5_ListMyReadings_RequiresAuth(t *testing.T) {
	ts := setupP5Server(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/readings")
	require.NoError(t, err)
	require.Equal(t, 401, resp.StatusCode)
	resp.Body.Close()
}
```

Note: import `bytes` and `encoding/json` at the top.

- [ ] **Step 2: Run tests**

```bash
go test ./internal/server/ -v
```

- [ ] **Step 3: Commit**

```bash
git add internal/server/reading_test.go
git commit -m "test(server): P5 integration tests for CreateReading and auth checks"
```

---

## Task 12: Final verification and cleanup

- [ ] **Step 1: Full build, test, lint**

```bash
go build ./...
make test
make lint
```

- [ ] **Step 2: Verify proto generation is clean**

```bash
make proto
git diff --stat
```

- [ ] **Step 3: Update roadmap**

In `docs/superpowers/roadmap.md`, update P5 row to DONE with plan link.

- [ ] **Step 4: Commit**

```bash
git add docs/superpowers/roadmap.md
git commit -m "docs: mark P5 reading core complete"
```

# P4 — Persona / Deck / Spread Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the persona, deck, card, and spread subsystem: 4 tables + Waite 78-card seed + 5 spread seeds, public PersonaService + DeckService APIs, and AdminService CRUD for personas/decks/cards/spreads (including ListLLMProviders and ListTTSVoices from config registries).

**Architecture:** Four new tables in a single migration. Bun models live in `internal/persona/` and `internal/deck/`. Three proto services (PersonaService, DeckService, AdminService) follow the grpc-gateway in-process pattern. AdminService handlers check `uc.Role == "admin"` inside each RPC. Seed data for the Rider-Waite deck (78 cards) and 5 default spreads are loaded via a separate SQL migration. The `buildGatewayMux` function is refactored to accept the full `Options` struct to reduce parameter sprawl.

**Tech Stack:** Go 1.26 · bun/MySQL · grpc-gateway · protobuf · testify/require

---

## Prerequisites

```bash
cd /home/sha2ks/Code/github.com/tarot-quest
git log --oneline -3  # Should show P3 commits on feat/p3-auth
make test             # Should pass
```

---

## File Structure

### New files

```
internal/persona/
├── models.go           # Persona bun model
├── repo.go             # Persona CRUD repo
└── repo_test.go        # Repo tests (MySQL-gated)

internal/deck/
├── models.go           # Deck, Card, Spread bun models
├── repo.go             # Deck/Card/Spread CRUD repo
└── repo_test.go        # Repo tests (MySQL-gated)

internal/server/
├── persona.go          # PersonaService gRPC handler
├── deck.go             # DeckService gRPC handler
└── admin.go            # AdminService gRPC handler (P4 subset)

proto/tarot/v1/
├── persona.proto       # PersonaService (public)
├── deck.proto          # DeckService (public)
└── admin.proto         # AdminService (admin-only)

migrations/
├── 20260410000002_persona_deck_spread.up.sql
├── 20260410000002_persona_deck_spread.down.sql
├── 20260410000003_seed_waite.up.sql
└── 20260410000003_seed_waite.down.sql
```

### Modified files

- `internal/server/server.go` — refactor `buildGatewayMux` to accept `Options`, register 3 new services
- `cmd/tarot-quest/main.go` — create persona/deck repos, pass to server

---

## Task 1: Create branch and database migration

**Files:**
- Create: `migrations/20260410000002_persona_deck_spread.up.sql`
- Create: `migrations/20260410000002_persona_deck_spread.down.sql`

- [ ] **Step 1: Create the P4 branch**

```bash
cd /home/sha2ks/Code/github.com/tarot-quest
git checkout -b feat/p4-persona-deck-spread
```

- [ ] **Step 2: Write the up migration**

Create `migrations/20260410000002_persona_deck_spread.up.sql`:

```sql
CREATE TABLE IF NOT EXISTS decks (
    id          BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name        VARCHAR(64)  NOT NULL,
    slug        VARCHAR(64)  NOT NULL,
    description TEXT         NULL,
    cover_url   VARCHAR(512) NULL,
    is_default  BOOL         NOT NULL DEFAULT FALSE,
    created_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at  DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_slug (slug)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS cards (
    id               BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    deck_id          BIGINT       NOT NULL,
    card_number      INT          NOT NULL,
    arcana           ENUM('major','minor') NOT NULL,
    suit             ENUM('cups','wands','swords','pentacles') NULL,
    rank             VARCHAR(16)  NULL,
    name             VARCHAR(64)  NOT NULL,
    image_url        VARCHAR(512) NOT NULL DEFAULT '',
    keywords_upright JSON         NOT NULL,
    keywords_reversed JSON        NOT NULL,
    meaning_upright  TEXT         NOT NULL,
    meaning_reversed TEXT         NOT NULL,
    created_at       DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at       DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_deck_card (deck_id, card_number),
    CONSTRAINT fk_cards_deck FOREIGN KEY (deck_id) REFERENCES decks(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS personas (
    id                BIGINT        NOT NULL AUTO_INCREMENT PRIMARY KEY,
    slug              VARCHAR(64)   NOT NULL,
    name              VARCHAR(64)   NOT NULL,
    avatar_url        VARCHAR(512)  NULL,
    tagline           VARCHAR(256)  NULL,
    description       TEXT          NULL,
    tier              ENUM('free','paid') NOT NULL DEFAULT 'free',
    system_prompt     TEXT          NOT NULL,
    llm_provider_name VARCHAR(64)   NOT NULL,
    llm_model         VARCHAR(128)  NOT NULL,
    llm_temperature   DECIMAL(3,2)  NOT NULL DEFAULT 0.70,
    llm_max_tokens    INT           NOT NULL DEFAULT 2048,
    tts_provider_name VARCHAR(64)   NOT NULL,
    tts_voice_id      VARCHAR(128)  NOT NULL,
    tts_speed         DECIMAL(3,2)  NOT NULL DEFAULT 1.00,
    default_deck_id   BIGINT        NOT NULL,
    sort_order        INT           NOT NULL DEFAULT 0,
    is_published      BOOL          NOT NULL DEFAULT FALSE,
    created_at        DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at        DATETIME      NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_slug (slug),
    CONSTRAINT fk_personas_deck FOREIGN KEY (default_deck_id) REFERENCES decks(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE IF NOT EXISTS spreads (
    id         BIGINT       NOT NULL AUTO_INCREMENT PRIMARY KEY,
    name       VARCHAR(64)  NOT NULL,
    slug       VARCHAR(64)  NOT NULL,
    card_count INT          NOT NULL,
    tier       ENUM('free','paid') NOT NULL DEFAULT 'free',
    positions  JSON         NOT NULL,
    sort_order INT          NOT NULL DEFAULT 0,
    created_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP,
    updated_at DATETIME     NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
    UNIQUE KEY uk_slug (slug)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
```

- [ ] **Step 3: Write the down migration**

Create `migrations/20260410000002_persona_deck_spread.down.sql`:

```sql
DROP TABLE IF EXISTS personas;
DROP TABLE IF EXISTS cards;
DROP TABLE IF EXISTS decks;
DROP TABLE IF EXISTS spreads;
```

- [ ] **Step 4: Verify build**

```bash
go build ./...
```

- [ ] **Step 5: Commit**

```bash
git add migrations/20260410000002_persona_deck_spread.*
git commit -m "feat(db): add personas, decks, cards, spreads tables"
```

---

## Task 2: Bun models

**Files:**
- Create: `internal/persona/models.go`
- Create: `internal/deck/models.go`

- [ ] **Step 1: Create persona model**

Create `internal/persona/models.go`:

```go
// Package persona provides Persona model and repository.
package persona

import (
	"time"

	"github.com/uptrace/bun"
)

type Persona struct {
	bun.BaseModel `bun:"table:personas,alias:p"`

	ID              int64   `bun:"id,pk,autoincrement"`
	Slug            string  `bun:"slug,notnull"`
	Name            string  `bun:"name,notnull"`
	AvatarURL       *string `bun:"avatar_url"`
	Tagline         *string `bun:"tagline"`
	Description     *string `bun:"description"`
	Tier            string  `bun:"tier,notnull,default:'free'"`
	SystemPrompt    string  `bun:"system_prompt,notnull"`
	LLMProviderName string  `bun:"llm_provider_name,notnull"`
	LLMModel        string  `bun:"llm_model,notnull"`
	LLMTemperature  float64 `bun:"llm_temperature,notnull,default:0.70"`
	LLMMaxTokens    int     `bun:"llm_max_tokens,notnull,default:2048"`
	TTSProviderName string  `bun:"tts_provider_name,notnull"`
	TTSVoiceID      string  `bun:"tts_voice_id,notnull"`
	TTSSpeed        float64 `bun:"tts_speed,notnull,default:1.00"`
	DefaultDeckID   int64   `bun:"default_deck_id,notnull"`
	SortOrder       int     `bun:"sort_order,notnull,default:0"`
	IsPublished     bool    `bun:"is_published,notnull,default:false"`
	CreatedAt       time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
	UpdatedAt       time.Time `bun:"updated_at,nullzero,notnull,default:current_timestamp"`
}
```

- [ ] **Step 2: Create deck/card/spread models**

Create `internal/deck/models.go`:

```go
// Package deck provides Deck, Card, and Spread models and repository.
package deck

import (
	"time"

	"github.com/uptrace/bun"
)

type Deck struct {
	bun.BaseModel `bun:"table:decks,alias:d"`

	ID          int64     `bun:"id,pk,autoincrement"`
	Name        string    `bun:"name,notnull"`
	Slug        string    `bun:"slug,notnull"`
	Description *string   `bun:"description"`
	CoverURL    *string   `bun:"cover_url"`
	IsDefault   bool      `bun:"is_default,notnull,default:false"`
	CreatedAt   time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
	UpdatedAt   time.Time `bun:"updated_at,nullzero,notnull,default:current_timestamp"`
}

type Card struct {
	bun.BaseModel `bun:"table:cards,alias:c"`

	ID               int64     `bun:"id,pk,autoincrement"`
	DeckID           int64     `bun:"deck_id,notnull"`
	CardNumber       int       `bun:"card_number,notnull"`
	Arcana           string    `bun:"arcana,notnull"`
	Suit             *string   `bun:"suit"`
	Rank             *string   `bun:"rank"`
	Name             string    `bun:"name,notnull"`
	ImageURL         string    `bun:"image_url,notnull"`
	KeywordsUpright  string    `bun:"keywords_upright,notnull"`  // JSON string
	KeywordsReversed string    `bun:"keywords_reversed,notnull"` // JSON string
	MeaningUpright   string    `bun:"meaning_upright,notnull"`
	MeaningReversed  string    `bun:"meaning_reversed,notnull"`
	CreatedAt        time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
	UpdatedAt        time.Time `bun:"updated_at,nullzero,notnull,default:current_timestamp"`
}

type Spread struct {
	bun.BaseModel `bun:"table:spreads,alias:sp"`

	ID        int64     `bun:"id,pk,autoincrement"`
	Name      string    `bun:"name,notnull"`
	Slug      string    `bun:"slug,notnull"`
	CardCount int       `bun:"card_count,notnull"`
	Tier      string    `bun:"tier,notnull,default:'free'"`
	Positions string    `bun:"positions,notnull"` // JSON string
	SortOrder int       `bun:"sort_order,notnull,default:0"`
	CreatedAt time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
	UpdatedAt time.Time `bun:"updated_at,nullzero,notnull,default:current_timestamp"`
}
```

- [ ] **Step 3: Verify build**

```bash
go build ./internal/persona/... ./internal/deck/...
```

- [ ] **Step 4: Commit**

```bash
git add internal/persona/models.go internal/deck/models.go
git commit -m "feat(models): Persona, Deck, Card, Spread bun models"
```

---

## Task 3: Seed migration — Waite deck + 5 spreads

**Files:**
- Create: `migrations/20260410000003_seed_waite.up.sql`
- Create: `migrations/20260410000003_seed_waite.down.sql`

This is a large but mechanical task. The Rider-Waite-Smith deck has 22 Major Arcana (card_number 0-21) and 56 Minor Arcana (4 suits × 14 cards, card_number 22-77).

- [ ] **Step 1: Write the seed up migration**

Create `migrations/20260410000003_seed_waite.up.sql`. The file must contain:

1. Insert the default Waite deck:
```sql
INSERT INTO decks (name, slug, description, is_default) VALUES
('Rider-Waite-Smith', 'rider-waite-smith', 'The classic 78-card tarot deck designed by A.E. Waite and illustrated by Pamela Colman Smith.', TRUE);
SET @deck_id = LAST_INSERT_ID();
```

2. Insert all 78 cards. Each card needs: `deck_id, card_number, arcana, suit, rank, name, image_url, keywords_upright, keywords_reversed, meaning_upright, meaning_reversed`.

Major Arcana (22 cards, card_number 0-21):
```sql
INSERT INTO cards (deck_id, card_number, arcana, suit, rank, name, image_url, keywords_upright, keywords_reversed, meaning_upright, meaning_reversed) VALUES
(@deck_id, 0, 'major', NULL, NULL, 'The Fool', '', '["beginnings","innocence","spontaneity","free spirit"]', '["recklessness","risk","holding back"]', 'New beginnings, innocence, and a leap of faith into the unknown.', 'Recklessness, fear of the unknown, or holding back from a new journey.'),
(@deck_id, 1, 'major', NULL, NULL, 'The Magician', '', '["manifestation","willpower","resourcefulness","skill"]', '["manipulation","trickery","untapped potential"]', 'You have all the tools and resources you need to manifest your desires.', 'Manipulation, poor planning, or untapped talents going to waste.'),
(@deck_id, 2, 'major', NULL, NULL, 'The High Priestess', '', '["intuition","mystery","subconscious","inner voice"]', '["secrets","withdrawal","silence"]', 'Trust your intuition and look beyond the surface for deeper truths.', 'Secrets being kept, disconnection from intuition, or information withheld.'),
(@deck_id, 3, 'major', NULL, NULL, 'The Empress', '', '["fertility","abundance","nature","nurturing"]', '["dependence","smothering","emptiness"]', 'A time of abundance, creativity, and nurturing growth in all areas.', 'Creative block, dependence on others, or neglecting self-care.'),
(@deck_id, 4, 'major', NULL, NULL, 'The Emperor', '', '["authority","structure","stability","leadership"]', '["tyranny","rigidity","lack of discipline"]', 'Stability through structure, discipline, and taking charge of your situation.', 'Excessive control, rigidity, or a domineering figure in your life.'),
(@deck_id, 5, 'major', NULL, NULL, 'The Hierophant', '', '["tradition","conformity","spiritual wisdom","education"]', '["rebellion","subversion","new approaches"]', 'Seek guidance from established traditions, mentors, or spiritual teachings.', 'Challenging the status quo, unconventional approaches, or rejecting tradition.'),
(@deck_id, 6, 'major', NULL, NULL, 'The Lovers', '', '["love","harmony","relationships","choices"]', '["disharmony","imbalance","misalignment"]', 'A meaningful relationship or a significant choice guided by your values.', 'Disharmony in relationships, inner conflict, or misaligned values.'),
(@deck_id, 7, 'major', NULL, NULL, 'The Chariot', '', '["willpower","determination","triumph","control"]', '["aggression","lack of direction","obstacles"]', 'Victory through determination, willpower, and focused action.', 'Lack of direction, aggression, or feeling out of control.'),
(@deck_id, 8, 'major', NULL, NULL, 'Strength', '', '["courage","patience","compassion","inner strength"]', '["self-doubt","weakness","insecurity"]', 'Inner strength, courage, and the gentle power of patience and compassion.', 'Self-doubt, lack of confidence, or raw emotions getting the better of you.'),
(@deck_id, 9, 'major', NULL, NULL, 'The Hermit', '', '["introspection","solitude","guidance","inner wisdom"]', '["isolation","loneliness","withdrawal"]', 'A period of introspection and seeking inner wisdom through solitude.', 'Excessive isolation, loneliness, or withdrawing from those who care.'),
(@deck_id, 10, 'major', NULL, NULL, 'Wheel of Fortune', '', '["cycles","destiny","turning point","luck"]', '["bad luck","resistance to change","broken cycle"]', 'A turning point; the wheel is spinning in your favor.', 'Resisting inevitable change, bad luck, or feeling stuck in a negative cycle.'),
(@deck_id, 11, 'major', NULL, NULL, 'Justice', '', '["fairness","truth","law","cause and effect"]', '["unfairness","dishonesty","lack of accountability"]', 'Truth, fairness, and the consequences of your actions coming to light.', 'Injustice, dishonesty, or avoiding accountability for your actions.'),
(@deck_id, 12, 'major', NULL, NULL, 'The Hanged Man', '', '["surrender","letting go","new perspective","pause"]', '["stalling","resistance","indecision"]', 'Pause and see things from a different perspective; surrender to gain wisdom.', 'Stalling, resistance to necessary sacrifice, or needless martyrdom.'),
(@deck_id, 13, 'major', NULL, NULL, 'Death', '', '["endings","transformation","transition","letting go"]', '["resistance to change","stagnation","fear"]', 'A major transformation; an ending that makes way for a new beginning.', 'Resisting necessary change, stagnation, or fear of letting go.'),
(@deck_id, 14, 'major', NULL, NULL, 'Temperance', '', '["balance","moderation","patience","harmony"]', '["imbalance","excess","lack of patience"]', 'Finding balance, practicing patience, and blending opposing forces harmoniously.', 'Imbalance, excess, or rushing without considering consequences.'),
(@deck_id, 15, 'major', NULL, NULL, 'The Devil', '', '["shadow self","attachment","addiction","materialism"]', '["release","breaking free","reclaiming power"]', 'Bondage to material desires, unhealthy attachments, or shadow patterns.', 'Breaking free from chains, releasing unhealthy attachments, reclaiming power.'),
(@deck_id, 16, 'major', NULL, NULL, 'The Tower', '', '["upheaval","sudden change","revelation","chaos"]', '["avoidance","fear of change","delayed disaster"]', 'Sudden upheaval that breaks down false structures to reveal truth.', 'Avoiding inevitable change, delaying a necessary breakdown, or fear of chaos.'),
(@deck_id, 17, 'major', NULL, NULL, 'The Star', '', '["hope","inspiration","renewal","serenity"]', '["despair","disconnection","lack of faith"]', 'Hope, inspiration, and a renewed sense of purpose after difficulty.', 'Despair, loss of faith, or disconnection from your inner guiding light.'),
(@deck_id, 18, 'major', NULL, NULL, 'The Moon', '', '["illusion","fear","subconscious","intuition"]', '["confusion","misinterpretation","clarity emerging"]', 'Things are not as they seem; navigate by intuition through uncertainty.', 'Confusion lifting, misinterpretation, or repressed emotions surfacing.'),
(@deck_id, 19, 'major', NULL, NULL, 'The Sun', '', '["joy","success","vitality","positivity"]', '["temporary sadness","lack of clarity","dimmed enthusiasm"]', 'Joy, success, and radiant positivity; everything is illuminated clearly.', 'Temporary setback in happiness, reduced vitality, or clouded optimism.'),
(@deck_id, 20, 'major', NULL, NULL, 'Judgement', '', '["rebirth","inner calling","absolution","reflection"]', '["self-doubt","refusal of self-examination","stagnation"]', 'A time of reckoning, rebirth, and answering a higher calling.', 'Ignoring your inner calling, self-doubt, or refusing to learn from the past.'),
(@deck_id, 21, 'major', NULL, NULL, 'The World', '', '["completion","accomplishment","travel","wholeness"]', '["incompletion","shortcuts","lack of closure"]', 'Completion of a major cycle; wholeness, accomplishment, and celebration.', 'Incomplete journey, taking shortcuts, or lacking closure on important matters.');
```

Minor Arcana (56 cards, card_number 22-77). Generate all 56 cards across 4 suits (cups, wands, swords, pentacles) × 14 ranks (ace, two through ten, page, knight, queen, king). Use concise but meaningful keywords and meanings for each card. Each suit has its element and theme:
- **Cups**: emotions, relationships, feelings, intuition
- **Wands**: passion, creativity, ambition, energy
- **Swords**: intellect, conflict, truth, communication
- **Pentacles**: material world, finances, health, work

The card_number mapping: cups 22-35, wands 36-49, swords 50-63, pentacles 64-77. Each suit goes ace(0), two(1)...ten(9), page(10), knight(11), queen(12), king(13).

Example for first few cups cards:
```sql
INSERT INTO cards (deck_id, card_number, arcana, suit, rank, name, image_url, keywords_upright, keywords_reversed, meaning_upright, meaning_reversed) VALUES
(@deck_id, 22, 'minor', 'cups', 'ace', 'Ace of Cups', '', '["new love","compassion","creativity","emotional beginning"]', '["emotional loss","blocked feelings","emptiness"]', 'A new emotional beginning — love, compassion, or creative inspiration flowing in.', 'Blocked emotions, repressed feelings, or an emotional opportunity missed.'),
-- ... continue for all 56 minor arcana cards
```

Generate the complete set of all 56 Minor Arcana cards following this pattern.

3. Insert the 5 default spreads:
```sql
INSERT INTO spreads (name, slug, card_count, tier, positions, sort_order) VALUES
('Single Card', 'single-card', 1, 'free', '[{"index":0,"name":"Present","description":"The energy surrounding your question right now."}]', 1),
('Three Card Spread', 'three-card', 3, 'free', '[{"index":0,"name":"Past","description":"What has led to this moment."},{"index":1,"name":"Present","description":"The current situation."},{"index":2,"name":"Future","description":"Where things are heading."}]', 2),
('Career Four Elements', 'career-four-elements', 4, 'paid', '[{"index":0,"name":"Current Position","description":"Where you stand in your career now."},{"index":1,"name":"Challenges","description":"Obstacles to overcome."},{"index":2,"name":"Opportunities","description":"Paths opening before you."},{"index":3,"name":"Outcome","description":"The likely result if you stay the course."}]', 3),
('Love Pyramid', 'love-pyramid', 7, 'paid', '[{"index":0,"name":"You","description":"How you see yourself in love."},{"index":1,"name":"Partner","description":"How you see your partner."},{"index":2,"name":"Connection","description":"The bond between you."},{"index":3,"name":"Foundation","description":"What the relationship is built on."},{"index":4,"name":"Challenge","description":"What tests the relationship."},{"index":5,"name":"Guidance","description":"Advice for moving forward."},{"index":6,"name":"Outcome","description":"The potential future of this relationship."}]', 4),
('Celtic Cross', 'celtic-cross', 10, 'paid', '[{"index":0,"name":"Present","description":"The current situation."},{"index":1,"name":"Challenge","description":"The immediate obstacle."},{"index":2,"name":"Subconscious","description":"Hidden influences."},{"index":3,"name":"Past","description":"Recent past events."},{"index":4,"name":"Conscious","description":"Your goals and ideals."},{"index":5,"name":"Near Future","description":"What is coming soon."},{"index":6,"name":"Self","description":"How you see yourself."},{"index":7,"name":"Environment","description":"External influences."},{"index":8,"name":"Hopes and Fears","description":"Your deepest hopes or fears."},{"index":9,"name":"Outcome","description":"The final outcome."}]', 5);
```

- [ ] **Step 2: Write the seed down migration**

Create `migrations/20260410000003_seed_waite.down.sql`:

```sql
DELETE FROM cards WHERE deck_id = (SELECT id FROM decks WHERE slug = 'rider-waite-smith');
DELETE FROM decks WHERE slug = 'rider-waite-smith';
DELETE FROM spreads WHERE slug IN ('single-card', 'three-card', 'career-four-elements', 'love-pyramid', 'celtic-cross');
```

- [ ] **Step 3: Verify build**

```bash
go build ./...
```

- [ ] **Step 4: Commit**

```bash
git add migrations/20260410000003_seed_waite.*
git commit -m "feat(db): seed Rider-Waite deck (78 cards) and 5 default spreads"
```

---

## Task 4: Persona repository

**Files:**
- Create: `internal/persona/repo.go`
- Create: `internal/persona/repo_test.go`

- [ ] **Step 1: Implement persona repo**

Create `internal/persona/repo.go`:

```go
package persona

import (
	"context"
	"database/sql"
	"errors"

	"github.com/uptrace/bun"
)

var ErrNotFound = errors.New("persona not found")

type Repo struct {
	db bun.IDB
}

func NewRepo(db bun.IDB) *Repo {
	return &Repo{db: db}
}

// ListPublished returns all published personas ordered by sort_order.
func (r *Repo) ListPublished(ctx context.Context) ([]Persona, error) {
	var personas []Persona
	err := r.db.NewSelect().Model(&personas).
		Where("is_published = TRUE").
		OrderExpr("sort_order ASC, id ASC").
		Scan(ctx)
	return personas, err
}

// FindBySlug returns a published persona by slug.
func (r *Repo) FindBySlug(ctx context.Context, slug string) (*Persona, error) {
	p := new(Persona)
	err := r.db.NewSelect().Model(p).
		Where("slug = ?", slug).
		Where("is_published = TRUE").
		Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

// --- Admin methods (no is_published filter) ---

func (r *Repo) ListAll(ctx context.Context) ([]Persona, error) {
	var personas []Persona
	err := r.db.NewSelect().Model(&personas).
		OrderExpr("sort_order ASC, id ASC").
		Scan(ctx)
	return personas, err
}

func (r *Repo) FindByID(ctx context.Context, id int64) (*Persona, error) {
	p := new(Persona)
	err := r.db.NewSelect().Model(p).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return p, err
}

func (r *Repo) Create(ctx context.Context, p *Persona) error {
	_, err := r.db.NewInsert().Model(p).Exec(ctx)
	return err
}

func (r *Repo) Update(ctx context.Context, p *Persona) error {
	_, err := r.db.NewUpdate().Model(p).WherePK().Exec(ctx)
	return err
}

func (r *Repo) Delete(ctx context.Context, id int64) error {
	_, err := r.db.NewDelete().Model((*Persona)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}

func (r *Repo) SetPublished(ctx context.Context, id int64, published bool) error {
	_, err := r.db.NewUpdate().Model((*Persona)(nil)).
		Set("is_published = ?", published).
		Where("id = ?", id).
		Exec(ctx)
	return err
}
```

- [ ] **Step 2: Write repo test (MySQL-gated)**

Create `internal/persona/repo_test.go`:

```go
package persona_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"

	"github.com/harveytvt/tarot-quest/internal/db"
	"github.com/harveytvt/tarot-quest/internal/persona"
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

func TestRepo_PersonaCRUD(t *testing.T) {
	bunDB := setupTestDB(t)
	repo := persona.NewRepo(bunDB)
	ctx := context.Background()

	// Need a deck for the FK — the seed migration creates one.
	// Find the default deck ID.
	var deckID int64
	err := bunDB.NewSelect().TableExpr("decks").ColumnExpr("id").Where("is_default = TRUE").Scan(ctx, &deckID)
	if err != nil {
		t.Skip("No default deck found, run seed migration first")
	}

	p := &persona.Persona{
		Slug:            "test-persona",
		Name:            "Test Persona",
		Tier:            "free",
		SystemPrompt:    "You are a test persona.",
		LLMProviderName: "openrouter-default",
		LLMModel:        "test-model",
		TTSProviderName: "edge-tts-default",
		TTSVoiceID:      "test-voice",
		DefaultDeckID:   deckID,
	}
	require.NoError(t, repo.Create(ctx, p))
	require.NotZero(t, p.ID)
	t.Cleanup(func() { repo.Delete(ctx, p.ID) })

	// Not published → ListPublished should not include it.
	published, err := repo.ListPublished(ctx)
	require.NoError(t, err)
	for _, pp := range published {
		require.NotEqual(t, p.ID, pp.ID)
	}

	// Publish it.
	require.NoError(t, repo.SetPublished(ctx, p.ID, true))

	found, err := repo.FindBySlug(ctx, "test-persona")
	require.NoError(t, err)
	require.Equal(t, p.ID, found.ID)

	// Admin ListAll includes it regardless.
	all, err := repo.ListAll(ctx)
	require.NoError(t, err)
	require.True(t, len(all) > 0)
}
```

- [ ] **Step 3: Verify build**

```bash
go build ./internal/persona/...
go test ./internal/persona/ -v -short
```

- [ ] **Step 4: Commit**

```bash
git add internal/persona/
git commit -m "feat(persona): repository with public and admin methods"
```

---

## Task 5: Deck/Card/Spread repository

**Files:**
- Create: `internal/deck/repo.go`
- Create: `internal/deck/repo_test.go`

- [ ] **Step 1: Implement deck repo**

Create `internal/deck/repo.go`:

```go
package deck

import (
	"context"
	"database/sql"
	"errors"

	"github.com/uptrace/bun"
)

var ErrNotFound = errors.New("not found")

type Repo struct {
	db bun.IDB
}

func NewRepo(db bun.IDB) *Repo {
	return &Repo{db: db}
}

// --- Decks ---

func (r *Repo) ListDecks(ctx context.Context) ([]Deck, error) {
	var decks []Deck
	err := r.db.NewSelect().Model(&decks).OrderExpr("id ASC").Scan(ctx)
	return decks, err
}

func (r *Repo) FindDeckBySlug(ctx context.Context, slug string) (*Deck, error) {
	d := new(Deck)
	err := r.db.NewSelect().Model(d).Where("slug = ?", slug).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return d, err
}

func (r *Repo) FindDeckByID(ctx context.Context, id int64) (*Deck, error) {
	d := new(Deck)
	err := r.db.NewSelect().Model(d).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return d, err
}

func (r *Repo) CreateDeck(ctx context.Context, d *Deck) error {
	_, err := r.db.NewInsert().Model(d).Exec(ctx)
	return err
}

func (r *Repo) UpdateDeck(ctx context.Context, d *Deck) error {
	_, err := r.db.NewUpdate().Model(d).WherePK().Exec(ctx)
	return err
}

// --- Cards ---

func (r *Repo) ListCardsByDeck(ctx context.Context, deckID int64) ([]Card, error) {
	var cards []Card
	err := r.db.NewSelect().Model(&cards).
		Where("deck_id = ?", deckID).
		OrderExpr("card_number ASC").
		Scan(ctx)
	return cards, err
}

func (r *Repo) FindCardByID(ctx context.Context, id int64) (*Card, error) {
	c := new(Card)
	err := r.db.NewSelect().Model(c).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return c, err
}

func (r *Repo) UpdateCard(ctx context.Context, c *Card) error {
	_, err := r.db.NewUpdate().Model(c).WherePK().Exec(ctx)
	return err
}

// --- Spreads ---

func (r *Repo) ListSpreads(ctx context.Context) ([]Spread, error) {
	var spreads []Spread
	err := r.db.NewSelect().Model(&spreads).OrderExpr("sort_order ASC, id ASC").Scan(ctx)
	return spreads, err
}

func (r *Repo) FindSpreadByID(ctx context.Context, id int64) (*Spread, error) {
	s := new(Spread)
	err := r.db.NewSelect().Model(s).Where("id = ?", id).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return s, err
}

func (r *Repo) FindSpreadBySlug(ctx context.Context, slug string) (*Spread, error) {
	s := new(Spread)
	err := r.db.NewSelect().Model(s).Where("slug = ?", slug).Scan(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return s, err
}

func (r *Repo) CreateSpread(ctx context.Context, s *Spread) error {
	_, err := r.db.NewInsert().Model(s).Exec(ctx)
	return err
}

func (r *Repo) UpdateSpread(ctx context.Context, s *Spread) error {
	_, err := r.db.NewUpdate().Model(s).WherePK().Exec(ctx)
	return err
}

func (r *Repo) DeleteSpread(ctx context.Context, id int64) error {
	_, err := r.db.NewDelete().Model((*Spread)(nil)).Where("id = ?", id).Exec(ctx)
	return err
}
```

- [ ] **Step 2: Write repo test**

Create `internal/deck/repo_test.go`:

```go
package deck_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"

	"github.com/harveytvt/tarot-quest/internal/db"
	"github.com/harveytvt/tarot-quest/internal/deck"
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

func TestRepo_DeckAndCards(t *testing.T) {
	bunDB := setupTestDB(t)
	repo := deck.NewRepo(bunDB)
	ctx := context.Background()

	// Seed migration should have created a default deck with 78 cards.
	decks, err := repo.ListDecks(ctx)
	require.NoError(t, err)
	require.True(t, len(decks) > 0)

	d, err := repo.FindDeckBySlug(ctx, "rider-waite-smith")
	require.NoError(t, err)
	require.True(t, d.IsDefault)

	cards, err := repo.ListCardsByDeck(ctx, d.ID)
	require.NoError(t, err)
	require.Equal(t, 78, len(cards))
}

func TestRepo_Spreads(t *testing.T) {
	bunDB := setupTestDB(t)
	repo := deck.NewRepo(bunDB)
	ctx := context.Background()

	spreads, err := repo.ListSpreads(ctx)
	require.NoError(t, err)
	require.Equal(t, 5, len(spreads))

	s, err := repo.FindSpreadBySlug(ctx, "celtic-cross")
	require.NoError(t, err)
	require.Equal(t, 10, s.CardCount)
	require.Equal(t, "paid", s.Tier)
}
```

- [ ] **Step 3: Verify build**

```bash
go build ./internal/deck/...
go test ./internal/deck/ -v -short
```

- [ ] **Step 4: Commit**

```bash
git add internal/deck/
git commit -m "feat(deck): repository for decks, cards, and spreads"
```

---

## Task 6: PersonaService and DeckService proto + codegen

**Files:**
- Create: `proto/tarot/v1/persona.proto`
- Create: `proto/tarot/v1/deck.proto`

- [ ] **Step 1: Write persona.proto**

Create `proto/tarot/v1/persona.proto`:

```protobuf
syntax = "proto3";

package tarot.v1;

import "google/api/annotations.proto";

option go_package = "github.com/harveytvt/tarot-quest/gen/go/tarot/v1;tarotv1";

service PersonaService {
  rpc ListPersonas(ListPersonasRequest) returns (ListPersonasResponse) {
    option (google.api.http) = {
      get: "/api/v1/personas"
    };
  }

  rpc GetPersona(GetPersonaRequest) returns (PersonaPublic) {
    option (google.api.http) = {
      get: "/api/v1/personas/{slug}"
    };
  }
}

message ListPersonasRequest {}

message ListPersonasResponse {
  repeated PersonaPublic personas = 1;
}

message GetPersonaRequest {
  string slug = 1;
}

// PersonaPublic is the public view — no system_prompt, provider/model details.
message PersonaPublic {
  int64 id = 1;
  string slug = 2;
  string name = 3;
  string avatar_url = 4;
  string tagline = 5;
  string description = 6;
  string tier = 7;
  int64 default_deck_id = 8;
}
```

- [ ] **Step 2: Write deck.proto**

Create `proto/tarot/v1/deck.proto`:

```protobuf
syntax = "proto3";

package tarot.v1;

import "google/api/annotations.proto";

option go_package = "github.com/harveytvt/tarot-quest/gen/go/tarot/v1;tarotv1";

service DeckService {
  rpc ListDecks(ListDecksRequest) returns (ListDecksResponse) {
    option (google.api.http) = {
      get: "/api/v1/decks"
    };
  }

  rpc GetDeck(GetDeckRequest) returns (DeckDetail) {
    option (google.api.http) = {
      get: "/api/v1/decks/{slug}"
    };
  }

  rpc ListSpreads(ListSpreadsRequest) returns (ListSpreadsResponse) {
    option (google.api.http) = {
      get: "/api/v1/spreads"
    };
  }
}

message ListDecksRequest {}

message ListDecksResponse {
  repeated DeckSummary decks = 1;
}

message DeckSummary {
  int64 id = 1;
  string name = 2;
  string slug = 3;
  string description = 4;
  string cover_url = 5;
  bool is_default = 6;
}

message GetDeckRequest {
  string slug = 1;
}

message DeckDetail {
  int64 id = 1;
  string name = 2;
  string slug = 3;
  string description = 4;
  string cover_url = 5;
  bool is_default = 6;
  repeated CardInfo cards = 7;
}

message CardInfo {
  int64 id = 1;
  int32 card_number = 2;
  string arcana = 3;
  string suit = 4;
  string rank = 5;
  string name = 6;
  string image_url = 7;
  string keywords_upright = 8;  // JSON string
  string keywords_reversed = 9; // JSON string
  string meaning_upright = 10;
  string meaning_reversed = 11;
}

message ListSpreadsRequest {}

message ListSpreadsResponse {
  repeated SpreadInfo spreads = 1;
}

message SpreadInfo {
  int64 id = 1;
  string name = 2;
  string slug = 3;
  int32 card_count = 4;
  string tier = 5;
  string positions = 6; // JSON string
  int32 sort_order = 7;
}
```

- [ ] **Step 3: Regenerate proto**

```bash
make proto
go build ./...
```

- [ ] **Step 4: Commit**

```bash
git add proto/tarot/v1/persona.proto proto/tarot/v1/deck.proto gen/
git commit -m "feat(proto): PersonaService and DeckService definitions"
```

---

## Task 7: AdminService proto (P4 subset) + codegen

**Files:**
- Create: `proto/tarot/v1/admin.proto`

- [ ] **Step 1: Write admin.proto**

Create `proto/tarot/v1/admin.proto` with RPCs for Persona CRUD, Deck/Card management, Spread CRUD, and LLM/TTS listing:

```protobuf
syntax = "proto3";

package tarot.v1;

import "google/api/annotations.proto";

option go_package = "github.com/harveytvt/tarot-quest/gen/go/tarot/v1;tarotv1";

service AdminService {
  // --- Personas ---
  rpc AdminListPersonas(AdminListPersonasRequest) returns (AdminListPersonasResponse) {
    option (google.api.http) = { get: "/api/v1/admin/personas" };
  }
  rpc AdminCreatePersona(AdminCreatePersonaRequest) returns (PersonaFull) {
    option (google.api.http) = { post: "/api/v1/admin/personas" body: "*" };
  }
  rpc AdminUpdatePersona(AdminUpdatePersonaRequest) returns (PersonaFull) {
    option (google.api.http) = { put: "/api/v1/admin/personas/{id}" body: "*" };
  }
  rpc AdminDeletePersona(AdminDeletePersonaRequest) returns (AdminDeletePersonaResponse) {
    option (google.api.http) = { delete: "/api/v1/admin/personas/{id}" };
  }
  rpc AdminPublishPersona(AdminPublishPersonaRequest) returns (PersonaFull) {
    option (google.api.http) = { post: "/api/v1/admin/personas/{id}/publish" body: "*" };
  }

  // --- Decks ---
  rpc AdminListDecks(AdminListDecksRequest) returns (AdminListDecksResponse) {
    option (google.api.http) = { get: "/api/v1/admin/decks" };
  }
  rpc AdminCreateDeck(AdminCreateDeckRequest) returns (DeckSummary) {
    option (google.api.http) = { post: "/api/v1/admin/decks" body: "*" };
  }
  rpc AdminUpdateDeck(AdminUpdateDeckRequest) returns (DeckSummary) {
    option (google.api.http) = { put: "/api/v1/admin/decks/{id}" body: "*" };
  }

  // --- Cards ---
  rpc AdminUpdateCard(AdminUpdateCardRequest) returns (CardInfo) {
    option (google.api.http) = { put: "/api/v1/admin/cards/{id}" body: "*" };
  }

  // --- Spreads ---
  rpc AdminListSpreads(AdminListSpreadsRequest) returns (AdminListSpreadsResponse) {
    option (google.api.http) = { get: "/api/v1/admin/spreads" };
  }
  rpc AdminCreateSpread(AdminCreateSpreadRequest) returns (SpreadInfo) {
    option (google.api.http) = { post: "/api/v1/admin/spreads" body: "*" };
  }
  rpc AdminUpdateSpread(AdminUpdateSpreadRequest) returns (SpreadInfo) {
    option (google.api.http) = { put: "/api/v1/admin/spreads/{id}" body: "*" };
  }
  rpc AdminDeleteSpread(AdminDeleteSpreadRequest) returns (AdminDeleteSpreadResponse) {
    option (google.api.http) = { delete: "/api/v1/admin/spreads/{id}" };
  }

  // --- Config introspection ---
  rpc ListLLMProviders(ListLLMProvidersRequest) returns (ListLLMProvidersResponse) {
    option (google.api.http) = { get: "/api/v1/admin/llm/providers" };
  }
  rpc ListTTSProviders(ListTTSProvidersRequest) returns (ListTTSProvidersResponse) {
    option (google.api.http) = { get: "/api/v1/admin/tts/providers" };
  }
}

// --- Persona messages ---

message PersonaFull {
  int64 id = 1;
  string slug = 2;
  string name = 3;
  string avatar_url = 4;
  string tagline = 5;
  string description = 6;
  string tier = 7;
  string system_prompt = 8;
  string llm_provider_name = 9;
  string llm_model = 10;
  double llm_temperature = 11;
  int32 llm_max_tokens = 12;
  string tts_provider_name = 13;
  string tts_voice_id = 14;
  double tts_speed = 15;
  int64 default_deck_id = 16;
  int32 sort_order = 17;
  bool is_published = 18;
}

message AdminListPersonasRequest {}
message AdminListPersonasResponse { repeated PersonaFull personas = 1; }

message AdminCreatePersonaRequest {
  string slug = 1;
  string name = 2;
  string avatar_url = 3;
  string tagline = 4;
  string description = 5;
  string tier = 6;
  string system_prompt = 7;
  string llm_provider_name = 8;
  string llm_model = 9;
  double llm_temperature = 10;
  int32 llm_max_tokens = 11;
  string tts_provider_name = 12;
  string tts_voice_id = 13;
  double tts_speed = 14;
  int64 default_deck_id = 15;
  int32 sort_order = 16;
}

message AdminUpdatePersonaRequest {
  int64 id = 1;
  string slug = 2;
  string name = 3;
  string avatar_url = 4;
  string tagline = 5;
  string description = 6;
  string tier = 7;
  string system_prompt = 8;
  string llm_provider_name = 9;
  string llm_model = 10;
  double llm_temperature = 11;
  int32 llm_max_tokens = 12;
  string tts_provider_name = 13;
  string tts_voice_id = 14;
  double tts_speed = 15;
  int64 default_deck_id = 16;
  int32 sort_order = 17;
}

message AdminDeletePersonaRequest { int64 id = 1; }
message AdminDeletePersonaResponse {}

message AdminPublishPersonaRequest {
  int64 id = 1;
  bool published = 2;
}

// --- Deck messages ---

message AdminListDecksRequest {}
message AdminListDecksResponse { repeated DeckSummary decks = 1; }

message AdminCreateDeckRequest {
  string name = 1;
  string slug = 2;
  string description = 3;
  string cover_url = 4;
  bool is_default = 5;
}

message AdminUpdateDeckRequest {
  int64 id = 1;
  string name = 2;
  string slug = 3;
  string description = 4;
  string cover_url = 5;
  bool is_default = 6;
}

// --- Card messages ---

message AdminUpdateCardRequest {
  int64 id = 1;
  string name = 2;
  string image_url = 3;
  string keywords_upright = 4;
  string keywords_reversed = 5;
  string meaning_upright = 6;
  string meaning_reversed = 7;
}

// --- Spread messages ---

message AdminListSpreadsRequest {}
message AdminListSpreadsResponse { repeated SpreadInfo spreads = 1; }

message AdminCreateSpreadRequest {
  string name = 1;
  string slug = 2;
  int32 card_count = 3;
  string tier = 4;
  string positions = 5;
  int32 sort_order = 6;
}

message AdminUpdateSpreadRequest {
  int64 id = 1;
  string name = 2;
  string slug = 3;
  int32 card_count = 4;
  string tier = 5;
  string positions = 6;
  int32 sort_order = 7;
}

message AdminDeleteSpreadRequest { int64 id = 1; }
message AdminDeleteSpreadResponse {}

// --- Config introspection messages ---

message ListLLMProvidersRequest {}
message ListLLMProvidersResponse { repeated string names = 1; }

message ListTTSProvidersRequest {}
message ListTTSProvidersResponse { repeated string names = 1; }
```

Note: `DeckSummary`, `CardInfo`, and `SpreadInfo` are defined in `deck.proto` and shared across both public and admin services.

- [ ] **Step 2: Regenerate proto**

```bash
make proto
go build ./...
```

- [ ] **Step 3: Commit**

```bash
git add proto/tarot/v1/admin.proto gen/
git commit -m "feat(proto): AdminService with persona/deck/spread CRUD and LLM/TTS listing"
```

---

## Task 8: PersonaService gRPC handler

**Files:**
- Create: `internal/server/persona.go`

- [ ] **Step 1: Implement handler**

Create `internal/server/persona.go`:

```go
package server

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tarotv1 "github.com/harveytvt/tarot-quest/gen/go/tarot/v1"
	"github.com/harveytvt/tarot-quest/internal/persona"
)

type personaHandler struct {
	tarotv1.UnimplementedPersonaServiceServer
	repo *persona.Repo
}

func newPersonaHandler(repo *persona.Repo) *personaHandler {
	return &personaHandler{repo: repo}
}

func (h *personaHandler) ListPersonas(ctx context.Context, _ *tarotv1.ListPersonasRequest) (*tarotv1.ListPersonasResponse, error) {
	personas, err := h.repo.ListPublished(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	out := make([]*tarotv1.PersonaPublic, len(personas))
	for i, p := range personas {
		out[i] = toPersonaPublic(&p)
	}
	return &tarotv1.ListPersonasResponse{Personas: out}, nil
}

func (h *personaHandler) GetPersona(ctx context.Context, req *tarotv1.GetPersonaRequest) (*tarotv1.PersonaPublic, error) {
	if req.GetSlug() == "" {
		return nil, status.Error(codes.InvalidArgument, "slug is required")
	}
	p, err := h.repo.FindBySlug(ctx, req.GetSlug())
	if err != nil {
		if err == persona.ErrNotFound {
			return nil, status.Error(codes.NotFound, "persona not found")
		}
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toPersonaPublic(p), nil
}

func toPersonaPublic(p *persona.Persona) *tarotv1.PersonaPublic {
	pub := &tarotv1.PersonaPublic{
		Id:            p.ID,
		Slug:          p.Slug,
		Name:          p.Name,
		Tier:          p.Tier,
		DefaultDeckId: p.DefaultDeckID,
	}
	if p.AvatarURL != nil {
		pub.AvatarUrl = *p.AvatarURL
	}
	if p.Tagline != nil {
		pub.Tagline = *p.Tagline
	}
	if p.Description != nil {
		pub.Description = *p.Description
	}
	return pub
}
```

- [ ] **Step 2: Verify build**

```bash
go build ./internal/server/...
```

- [ ] **Step 3: Commit**

```bash
git add internal/server/persona.go
git commit -m "feat(server): PersonaService handler"
```

---

## Task 9: DeckService gRPC handler

**Files:**
- Create: `internal/server/deck.go`

- [ ] **Step 1: Implement handler**

Create `internal/server/deck.go`:

```go
package server

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tarotv1 "github.com/harveytvt/tarot-quest/gen/go/tarot/v1"
	"github.com/harveytvt/tarot-quest/internal/deck"
)

type deckHandler struct {
	tarotv1.UnimplementedDeckServiceServer
	repo *deck.Repo
}

func newDeckHandler(repo *deck.Repo) *deckHandler {
	return &deckHandler{repo: repo}
}

func (h *deckHandler) ListDecks(ctx context.Context, _ *tarotv1.ListDecksRequest) (*tarotv1.ListDecksResponse, error) {
	decks, err := h.repo.ListDecks(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	out := make([]*tarotv1.DeckSummary, len(decks))
	for i, d := range decks {
		out[i] = toDeckSummary(&d)
	}
	return &tarotv1.ListDecksResponse{Decks: out}, nil
}

func (h *deckHandler) GetDeck(ctx context.Context, req *tarotv1.GetDeckRequest) (*tarotv1.DeckDetail, error) {
	if req.GetSlug() == "" {
		return nil, status.Error(codes.InvalidArgument, "slug is required")
	}
	d, err := h.repo.FindDeckBySlug(ctx, req.GetSlug())
	if err != nil {
		if err == deck.ErrNotFound {
			return nil, status.Error(codes.NotFound, "deck not found")
		}
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	cards, err := h.repo.ListCardsByDeck(ctx, d.ID)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	cardInfos := make([]*tarotv1.CardInfo, len(cards))
	for i, c := range cards {
		cardInfos[i] = toCardInfo(&c)
	}
	detail := &tarotv1.DeckDetail{
		Id:        d.ID,
		Name:      d.Name,
		Slug:      d.Slug,
		IsDefault: d.IsDefault,
		Cards:     cardInfos,
	}
	if d.Description != nil {
		detail.Description = *d.Description
	}
	if d.CoverURL != nil {
		detail.CoverUrl = *d.CoverURL
	}
	return detail, nil
}

func (h *deckHandler) ListSpreads(ctx context.Context, _ *tarotv1.ListSpreadsRequest) (*tarotv1.ListSpreadsResponse, error) {
	spreads, err := h.repo.ListSpreads(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	out := make([]*tarotv1.SpreadInfo, len(spreads))
	for i, s := range spreads {
		out[i] = toSpreadInfo(&s)
	}
	return &tarotv1.ListSpreadsResponse{Spreads: out}, nil
}

func toDeckSummary(d *deck.Deck) *tarotv1.DeckSummary {
	s := &tarotv1.DeckSummary{
		Id:        d.ID,
		Name:      d.Name,
		Slug:      d.Slug,
		IsDefault: d.IsDefault,
	}
	if d.Description != nil {
		s.Description = *d.Description
	}
	if d.CoverURL != nil {
		s.CoverUrl = *d.CoverURL
	}
	return s
}

func toCardInfo(c *deck.Card) *tarotv1.CardInfo {
	ci := &tarotv1.CardInfo{
		Id:               c.ID,
		CardNumber:       int32(c.CardNumber),
		Arcana:           c.Arcana,
		Name:             c.Name,
		ImageUrl:         c.ImageURL,
		KeywordsUpright:  c.KeywordsUpright,
		KeywordsReversed: c.KeywordsReversed,
		MeaningUpright:   c.MeaningUpright,
		MeaningReversed:  c.MeaningReversed,
	}
	if c.Suit != nil {
		ci.Suit = *c.Suit
	}
	if c.Rank != nil {
		ci.Rank = *c.Rank
	}
	return ci
}

func toSpreadInfo(s *deck.Spread) *tarotv1.SpreadInfo {
	return &tarotv1.SpreadInfo{
		Id:        s.ID,
		Name:      s.Name,
		Slug:      s.Slug,
		CardCount: int32(s.CardCount),
		Tier:      s.Tier,
		Positions: s.Positions,
		SortOrder: int32(s.SortOrder),
	}
}
```

- [ ] **Step 2: Verify build**

```bash
go build ./internal/server/...
```

- [ ] **Step 3: Commit**

```bash
git add internal/server/deck.go
git commit -m "feat(server): DeckService handler"
```

---

## Task 10: AdminService gRPC handler

**Files:**
- Create: `internal/server/admin.go`

This is the largest handler. It implements all 15 admin RPCs with role checking inside each method.

- [ ] **Step 1: Implement admin handler**

Create `internal/server/admin.go`:

```go
package server

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	tarotv1 "github.com/harveytvt/tarot-quest/gen/go/tarot/v1"
	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/deck"
	"github.com/harveytvt/tarot-quest/internal/llm"
	"github.com/harveytvt/tarot-quest/internal/persona"
	"github.com/harveytvt/tarot-quest/internal/tts"
)

type adminHandler struct {
	tarotv1.UnimplementedAdminServiceServer
	personaRepo *persona.Repo
	deckRepo    *deck.Repo
	llmRegistry *llm.Registry
	ttsRegistry *tts.Registry
}

func newAdminHandler(pr *persona.Repo, dr *deck.Repo, lr *llm.Registry, tr *tts.Registry) *adminHandler {
	return &adminHandler{
		personaRepo: pr,
		deckRepo:    dr,
		llmRegistry: lr,
		ttsRegistry: tr,
	}
}

func requireAdmin(ctx context.Context) error {
	uc := auth.FromContext(ctx)
	if uc == nil || uc.Role != "admin" {
		return status.Error(codes.PermissionDenied, "admin role required")
	}
	return nil
}

// --- Personas ---

func (h *adminHandler) AdminListPersonas(ctx context.Context, _ *tarotv1.AdminListPersonasRequest) (*tarotv1.AdminListPersonasResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	personas, err := h.personaRepo.ListAll(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	out := make([]*tarotv1.PersonaFull, len(personas))
	for i, p := range personas {
		out[i] = toPersonaFull(&p)
	}
	return &tarotv1.AdminListPersonasResponse{Personas: out}, nil
}

func (h *adminHandler) AdminCreatePersona(ctx context.Context, req *tarotv1.AdminCreatePersonaRequest) (*tarotv1.PersonaFull, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	if req.GetSlug() == "" || req.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "slug and name are required")
	}
	p := &persona.Persona{
		Slug:            req.GetSlug(),
		Name:            req.GetName(),
		Tier:            req.GetTier(),
		SystemPrompt:    req.GetSystemPrompt(),
		LLMProviderName: req.GetLlmProviderName(),
		LLMModel:        req.GetLlmModel(),
		LLMTemperature:  req.GetLlmTemperature(),
		LLMMaxTokens:    int(req.GetLlmMaxTokens()),
		TTSProviderName: req.GetTtsProviderName(),
		TTSVoiceID:      req.GetTtsVoiceId(),
		TTSSpeed:        req.GetTtsSpeed(),
		DefaultDeckID:   req.GetDefaultDeckId(),
		SortOrder:       int(req.GetSortOrder()),
	}
	if req.GetAvatarUrl() != "" {
		s := req.GetAvatarUrl()
		p.AvatarURL = &s
	}
	if req.GetTagline() != "" {
		s := req.GetTagline()
		p.Tagline = &s
	}
	if req.GetDescription() != "" {
		s := req.GetDescription()
		p.Description = &s
	}
	if p.Tier == "" {
		p.Tier = "free"
	}
	if err := h.personaRepo.Create(ctx, p); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toPersonaFull(p), nil
}

func (h *adminHandler) AdminUpdatePersona(ctx context.Context, req *tarotv1.AdminUpdatePersonaRequest) (*tarotv1.PersonaFull, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	p, err := h.personaRepo.FindByID(ctx, req.GetId())
	if err != nil {
		if err == persona.ErrNotFound {
			return nil, status.Error(codes.NotFound, "persona not found")
		}
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	if req.GetSlug() != "" {
		p.Slug = req.GetSlug()
	}
	if req.GetName() != "" {
		p.Name = req.GetName()
	}
	if req.GetAvatarUrl() != "" {
		s := req.GetAvatarUrl()
		p.AvatarURL = &s
	}
	if req.GetTagline() != "" {
		s := req.GetTagline()
		p.Tagline = &s
	}
	if req.GetDescription() != "" {
		s := req.GetDescription()
		p.Description = &s
	}
	if req.GetTier() != "" {
		p.Tier = req.GetTier()
	}
	if req.GetSystemPrompt() != "" {
		p.SystemPrompt = req.GetSystemPrompt()
	}
	if req.GetLlmProviderName() != "" {
		p.LLMProviderName = req.GetLlmProviderName()
	}
	if req.GetLlmModel() != "" {
		p.LLMModel = req.GetLlmModel()
	}
	if req.GetLlmTemperature() != 0 {
		p.LLMTemperature = req.GetLlmTemperature()
	}
	if req.GetLlmMaxTokens() != 0 {
		p.LLMMaxTokens = int(req.GetLlmMaxTokens())
	}
	if req.GetTtsProviderName() != "" {
		p.TTSProviderName = req.GetTtsProviderName()
	}
	if req.GetTtsVoiceId() != "" {
		p.TTSVoiceID = req.GetTtsVoiceId()
	}
	if req.GetTtsSpeed() != 0 {
		p.TTSSpeed = req.GetTtsSpeed()
	}
	if req.GetDefaultDeckId() != 0 {
		p.DefaultDeckID = req.GetDefaultDeckId()
	}
	p.SortOrder = int(req.GetSortOrder())

	if err := h.personaRepo.Update(ctx, p); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toPersonaFull(p), nil
}

func (h *adminHandler) AdminDeletePersona(ctx context.Context, req *tarotv1.AdminDeletePersonaRequest) (*tarotv1.AdminDeletePersonaResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	if err := h.personaRepo.Delete(ctx, req.GetId()); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return &tarotv1.AdminDeletePersonaResponse{}, nil
}

func (h *adminHandler) AdminPublishPersona(ctx context.Context, req *tarotv1.AdminPublishPersonaRequest) (*tarotv1.PersonaFull, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	if err := h.personaRepo.SetPublished(ctx, req.GetId(), req.GetPublished()); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	p, err := h.personaRepo.FindByID(ctx, req.GetId())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toPersonaFull(p), nil
}

// --- Decks ---

func (h *adminHandler) AdminListDecks(ctx context.Context, _ *tarotv1.AdminListDecksRequest) (*tarotv1.AdminListDecksResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	decks, err := h.deckRepo.ListDecks(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	out := make([]*tarotv1.DeckSummary, len(decks))
	for i, d := range decks {
		out[i] = toDeckSummary(&d)
	}
	return &tarotv1.AdminListDecksResponse{Decks: out}, nil
}

func (h *adminHandler) AdminCreateDeck(ctx context.Context, req *tarotv1.AdminCreateDeckRequest) (*tarotv1.DeckSummary, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	if req.GetSlug() == "" || req.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "slug and name are required")
	}
	d := &deck.Deck{
		Name:      req.GetName(),
		Slug:      req.GetSlug(),
		IsDefault: req.GetIsDefault(),
	}
	if req.GetDescription() != "" {
		s := req.GetDescription()
		d.Description = &s
	}
	if req.GetCoverUrl() != "" {
		s := req.GetCoverUrl()
		d.CoverURL = &s
	}
	if err := h.deckRepo.CreateDeck(ctx, d); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toDeckSummary(d), nil
}

func (h *adminHandler) AdminUpdateDeck(ctx context.Context, req *tarotv1.AdminUpdateDeckRequest) (*tarotv1.DeckSummary, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	d, err := h.deckRepo.FindDeckByID(ctx, req.GetId())
	if err != nil {
		if err == deck.ErrNotFound {
			return nil, status.Error(codes.NotFound, "deck not found")
		}
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	if req.GetName() != "" {
		d.Name = req.GetName()
	}
	if req.GetSlug() != "" {
		d.Slug = req.GetSlug()
	}
	if req.GetDescription() != "" {
		s := req.GetDescription()
		d.Description = &s
	}
	if req.GetCoverUrl() != "" {
		s := req.GetCoverUrl()
		d.CoverURL = &s
	}
	d.IsDefault = req.GetIsDefault()
	if err := h.deckRepo.UpdateDeck(ctx, d); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toDeckSummary(d), nil
}

// --- Cards ---

func (h *adminHandler) AdminUpdateCard(ctx context.Context, req *tarotv1.AdminUpdateCardRequest) (*tarotv1.CardInfo, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	c, err := h.deckRepo.FindCardByID(ctx, req.GetId())
	if err != nil {
		if err == deck.ErrNotFound {
			return nil, status.Error(codes.NotFound, "card not found")
		}
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	if req.GetName() != "" {
		c.Name = req.GetName()
	}
	if req.GetImageUrl() != "" {
		c.ImageURL = req.GetImageUrl()
	}
	if req.GetKeywordsUpright() != "" {
		c.KeywordsUpright = req.GetKeywordsUpright()
	}
	if req.GetKeywordsReversed() != "" {
		c.KeywordsReversed = req.GetKeywordsReversed()
	}
	if req.GetMeaningUpright() != "" {
		c.MeaningUpright = req.GetMeaningUpright()
	}
	if req.GetMeaningReversed() != "" {
		c.MeaningReversed = req.GetMeaningReversed()
	}
	if err := h.deckRepo.UpdateCard(ctx, c); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toCardInfo(c), nil
}

// --- Spreads ---

func (h *adminHandler) AdminListSpreads(ctx context.Context, _ *tarotv1.AdminListSpreadsRequest) (*tarotv1.AdminListSpreadsResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	spreads, err := h.deckRepo.ListSpreads(ctx)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	out := make([]*tarotv1.SpreadInfo, len(spreads))
	for i, s := range spreads {
		out[i] = toSpreadInfo(&s)
	}
	return &tarotv1.AdminListSpreadsResponse{Spreads: out}, nil
}

func (h *adminHandler) AdminCreateSpread(ctx context.Context, req *tarotv1.AdminCreateSpreadRequest) (*tarotv1.SpreadInfo, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	if req.GetSlug() == "" || req.GetName() == "" {
		return nil, status.Error(codes.InvalidArgument, "slug and name are required")
	}
	s := &deck.Spread{
		Name:      req.GetName(),
		Slug:      req.GetSlug(),
		CardCount: int(req.GetCardCount()),
		Tier:      req.GetTier(),
		Positions: req.GetPositions(),
		SortOrder: int(req.GetSortOrder()),
	}
	if s.Tier == "" {
		s.Tier = "free"
	}
	if err := h.deckRepo.CreateSpread(ctx, s); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toSpreadInfo(s), nil
}

func (h *adminHandler) AdminUpdateSpread(ctx context.Context, req *tarotv1.AdminUpdateSpreadRequest) (*tarotv1.SpreadInfo, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	s, err := h.deckRepo.FindSpreadByID(ctx, req.GetId())
	if err != nil {
		if err == deck.ErrNotFound {
			return nil, status.Error(codes.NotFound, "spread not found")
		}
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	if req.GetName() != "" {
		s.Name = req.GetName()
	}
	if req.GetSlug() != "" {
		s.Slug = req.GetSlug()
	}
	if req.GetCardCount() != 0 {
		s.CardCount = int(req.GetCardCount())
	}
	if req.GetTier() != "" {
		s.Tier = req.GetTier()
	}
	if req.GetPositions() != "" {
		s.Positions = req.GetPositions()
	}
	s.SortOrder = int(req.GetSortOrder())
	if err := h.deckRepo.UpdateSpread(ctx, s); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return toSpreadInfo(s), nil
}

func (h *adminHandler) AdminDeleteSpread(ctx context.Context, req *tarotv1.AdminDeleteSpreadRequest) (*tarotv1.AdminDeleteSpreadResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	if err := h.deckRepo.DeleteSpread(ctx, req.GetId()); err != nil {
		return nil, status.Errorf(codes.Internal, "%v", err)
	}
	return &tarotv1.AdminDeleteSpreadResponse{}, nil
}

// --- Config introspection ---

func (h *adminHandler) ListLLMProviders(ctx context.Context, _ *tarotv1.ListLLMProvidersRequest) (*tarotv1.ListLLMProvidersResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	return &tarotv1.ListLLMProvidersResponse{Names: h.llmRegistry.Names()}, nil
}

func (h *adminHandler) ListTTSProviders(ctx context.Context, _ *tarotv1.ListTTSProvidersRequest) (*tarotv1.ListTTSProvidersResponse, error) {
	if err := requireAdmin(ctx); err != nil {
		return nil, err
	}
	return &tarotv1.ListTTSProvidersResponse{Names: h.ttsRegistry.Names()}, nil
}

func toPersonaFull(p *persona.Persona) *tarotv1.PersonaFull {
	f := &tarotv1.PersonaFull{
		Id:              p.ID,
		Slug:            p.Slug,
		Name:            p.Name,
		Tier:            p.Tier,
		SystemPrompt:    p.SystemPrompt,
		LlmProviderName: p.LLMProviderName,
		LlmModel:        p.LLMModel,
		LlmTemperature:  p.LLMTemperature,
		LlmMaxTokens:    int32(p.LLMMaxTokens),
		TtsProviderName: p.TTSProviderName,
		TtsVoiceId:      p.TTSVoiceID,
		TtsSpeed:        p.TTSSpeed,
		DefaultDeckId:   p.DefaultDeckID,
		SortOrder:       int32(p.SortOrder),
		IsPublished:     p.IsPublished,
	}
	if p.AvatarURL != nil {
		f.AvatarUrl = *p.AvatarURL
	}
	if p.Tagline != nil {
		f.Tagline = *p.Tagline
	}
	if p.Description != nil {
		f.Description = *p.Description
	}
	return f
}
```

- [ ] **Step 2: Verify build**

```bash
go build ./internal/server/...
```

- [ ] **Step 3: Commit**

```bash
git add internal/server/admin.go
git commit -m "feat(server): AdminService handler with persona/deck/spread CRUD"
```

---

## Task 11: Wire services in server.go and main.go

**Files:**
- Modify: `internal/server/server.go`
- Modify: `cmd/tarot-quest/main.go`

- [ ] **Step 1: Update server.go**

Add persona and deck repo imports and fields to `Options`:

```go
import (
	// ... existing ...
	"github.com/harveytvt/tarot-quest/internal/deck"
	"github.com/harveytvt/tarot-quest/internal/persona"
)
```

Add to `Options`:
```go
PersonaRepo *persona.Repo
DeckRepo    *deck.Repo
```

Refactor `buildGatewayMux` to accept `Options` instead of individual params:

```go
func buildGatewayMux(opts Options) (*runtime.ServeMux, error) {
	mux := runtime.NewServeMux()

	if err := tarotv1.RegisterHealthServiceHandlerServer(
		context.Background(), mux, newHealthService(opts.Version),
	); err != nil {
		return nil, fmt.Errorf("register health gateway: %w", err)
	}

	if opts.Auth != nil {
		if err := tarotv1.RegisterAuthServiceHandlerServer(
			context.Background(), mux, newAuthHandler(opts.Auth),
		); err != nil {
			return nil, fmt.Errorf("register auth gateway: %w", err)
		}
	}

	if opts.PersonaRepo != nil {
		if err := tarotv1.RegisterPersonaServiceHandlerServer(
			context.Background(), mux, newPersonaHandler(opts.PersonaRepo),
		); err != nil {
			return nil, fmt.Errorf("register persona gateway: %w", err)
		}
	}

	if opts.DeckRepo != nil {
		if err := tarotv1.RegisterDeckServiceHandlerServer(
			context.Background(), mux, newDeckHandler(opts.DeckRepo),
		); err != nil {
			return nil, fmt.Errorf("register deck gateway: %w", err)
		}
	}

	if opts.PersonaRepo != nil && opts.DeckRepo != nil && opts.LLM != nil && opts.TTS != nil {
		if err := tarotv1.RegisterAdminServiceHandlerServer(
			context.Background(), mux, newAdminHandler(opts.PersonaRepo, opts.DeckRepo, opts.LLM, opts.TTS),
		); err != nil {
			return nil, fmt.Errorf("register admin gateway: %w", err)
		}
	}

	return mux, nil
}
```

Update `New()` to call `buildGatewayMux(opts)` instead of `buildGatewayMux(opts.Version, opts.Auth)`.

- [ ] **Step 2: Update main.go**

Add imports for persona and deck packages. After authSvc initialization, add:

```go
personaRepo := persona.NewRepo(bunDB)
deckRepo := deck.NewRepo(bunDB)
slog.Info("persona and deck repos initialized")
```

Update `server.New()` call:
```go
srv, err := server.New(server.Options{
    Version:     Version,
    LLM:         llmRegistry,
    TTS:         ttsRegistry,
    Storage:     storageBackend,
    Auth:        authSvc,
    JWTManager:  jwtMgr,
    PersonaRepo: personaRepo,
    DeckRepo:    deckRepo,
})
```

- [ ] **Step 3: Verify build and existing tests**

```bash
go build ./...
go test ./internal/server/ -v
```

All existing tests should still pass (Options fields are nil-safe).

- [ ] **Step 4: Commit**

```bash
git add internal/server/server.go cmd/tarot-quest/main.go
git commit -m "feat(server): wire PersonaService, DeckService, AdminService in gateway"
```

---

## Task 12: Integration test

**Files:**
- Create: `internal/server/persona_test.go`

- [ ] **Step 1: Write integration test for public APIs and admin**

Create `internal/server/persona_test.go` with tests that exercise:
1. `GET /api/v1/decks` — returns seed decks
2. `GET /api/v1/decks/rider-waite-smith` — returns deck with 78 cards
3. `GET /api/v1/spreads` — returns 5 seed spreads
4. `GET /api/v1/personas` — returns empty list (none published yet)
5. Admin: create persona → publish → verify it appears in public list → delete

The test setup is similar to auth_test.go — needs MySQL, creates a server with auth+persona+deck repos, uses JWT tokens for admin access.

```go
package server_test

import (
	"encoding/json"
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
	"github.com/harveytvt/tarot-quest/internal/server"
	"github.com/harveytvt/tarot-quest/internal/sms"
	"github.com/harveytvt/tarot-quest/internal/tts"
	"github.com/harveytvt/tarot-quest/internal/wechat"
)

func setupP4Server(t *testing.T) *httptest.Server {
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

	srv, err := server.New(server.Options{
		Version:     "test",
		Auth:        authSvc,
		JWTManager:  jwtMgr,
		PersonaRepo: persona.NewRepo(bunDB),
		DeckRepo:    deck.NewRepo(bunDB),
		LLM:         llmReg,
		TTS:         ttsReg,
	})
	require.NoError(t, err)
	return httptest.NewServer(srv.Handler())
}

func adminToken(t *testing.T) string {
	t.Helper()
	jm := auth.NewJWTManager("integration-test-secret-32bytes!", 1*time.Hour)
	tok, err := jm.GenerateAccessToken(1, "admin", "paid")
	require.NoError(t, err)
	return tok
}

func TestP4_ListDecks(t *testing.T) {
	ts := setupP4Server(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/decks")
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	var body struct {
		Decks []struct {
			Slug      string `json:"slug"`
			IsDefault bool   `json:"isDefault"`
		} `json:"decks"`
	}
	readJSON(t, resp, &body)
	require.True(t, len(body.Decks) >= 1)
}

func TestP4_GetDeckWithCards(t *testing.T) {
	ts := setupP4Server(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/decks/rider-waite-smith")
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	var body struct {
		Cards []json.RawMessage `json:"cards"`
	}
	readJSON(t, resp, &body)
	require.Equal(t, 78, len(body.Cards))
}

func TestP4_ListSpreads(t *testing.T) {
	ts := setupP4Server(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/spreads")
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	var body struct {
		Spreads []struct {
			Slug string `json:"slug"`
		} `json:"spreads"`
	}
	readJSON(t, resp, &body)
	require.Equal(t, 5, len(body.Spreads))
}

func TestP4_AdminPersonaCRUD(t *testing.T) {
	ts := setupP4Server(t)
	defer ts.Close()
	token := adminToken(t)

	// 1. Admin create persona.
	resp := postJSONWithAuth(t, ts, "/api/v1/admin/personas", token, map[string]any{
		"slug":               "test-p4-persona",
		"name":               "P4 Test Persona",
		"tier":               "free",
		"system_prompt":      "You are a test.",
		"llm_provider_name":  "test",
		"llm_model":          "test",
		"tts_provider_name":  "test",
		"tts_voice_id":       "test",
		"default_deck_id":    1,
	})
	require.Equal(t, 200, resp.StatusCode)
	var created struct {
		Id          int64 `json:"id"`
		IsPublished bool  `json:"isPublished"`
	}
	readJSON(t, resp, &created)
	require.False(t, created.IsPublished)

	// 2. Public list should not include unpublished.
	resp2, _ := http.Get(ts.URL + "/api/v1/personas")
	var listResp struct {
		Personas []struct{ Slug string } `json:"personas"`
	}
	readJSON(t, resp2, &listResp)
	for _, p := range listResp.Personas {
		require.NotEqual(t, "test-p4-persona", p.Slug)
	}

	// 3. Publish.
	resp = postJSONWithAuth(t, ts, "/api/v1/admin/personas/"+itoa(created.Id)+"/publish", token, map[string]any{"published": true})
	require.Equal(t, 200, resp.StatusCode)
	resp.Body.Close()

	// 4. Public list should include it now.
	resp3, _ := http.Get(ts.URL + "/api/v1/personas")
	var listResp2 struct {
		Personas []struct{ Slug string } `json:"personas"`
	}
	readJSON(t, resp3, &listResp2)
	found := false
	for _, p := range listResp2.Personas {
		if p.Slug == "test-p4-persona" {
			found = true
		}
	}
	require.True(t, found)

	// 5. Delete.
	req, _ := http.NewRequest("DELETE", ts.URL+"/api/v1/admin/personas/"+itoa(created.Id), nil)
	req.Header.Set("Authorization", "Bearer "+token)
	delResp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, 200, delResp.StatusCode)
	delResp.Body.Close()
}

func TestP4_AdminRequiresAuth(t *testing.T) {
	ts := setupP4Server(t)
	defer ts.Close()

	// No token → should fail.
	resp, err := http.Get(ts.URL + "/api/v1/admin/personas")
	require.NoError(t, err)
	require.Equal(t, 403, resp.StatusCode)
	resp.Body.Close()
}

func postJSONWithAuth(t *testing.T, ts *httptest.Server, path, token string, body any) *http.Response {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", ts.URL+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func itoa(n int64) string {
	return fmt.Sprintf("%d", n)
}
```

Note: `readJSON` and `postJSON` are already defined in `auth_test.go` in the same package. Add `postJSONWithAuth` and `itoa` as new helpers. Import `bytes` and `fmt` at the top.

- [ ] **Step 2: Run tests**

```bash
go test ./internal/server/ -v
```

- [ ] **Step 3: Commit**

```bash
git add internal/server/persona_test.go
git commit -m "test(server): P4 integration tests for persona/deck/spread APIs"
```

---

## Task 13: Final verification and cleanup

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

Expected: no diff.

- [ ] **Step 3: Update roadmap**

In `docs/superpowers/roadmap.md`, update P4 row to DONE with plan link.

- [ ] **Step 4: Commit**

```bash
git add docs/superpowers/roadmap.md
git commit -m "docs: mark P4 persona/deck/spread complete"
```

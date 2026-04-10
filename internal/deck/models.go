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
	KeywordsUpright  string    `bun:"keywords_upright,notnull"`
	KeywordsReversed string    `bun:"keywords_reversed,notnull"`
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
	Positions string    `bun:"positions,notnull"`
	SortOrder int       `bun:"sort_order,notnull,default:0"`
	CreatedAt time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
	UpdatedAt time.Time `bun:"updated_at,nullzero,notnull,default:current_timestamp"`
}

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

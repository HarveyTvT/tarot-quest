// Package persona provides Persona model and repository.
package persona

import (
	"time"

	"github.com/uptrace/bun"
)

type Persona struct {
	bun.BaseModel `bun:"table:personas,alias:p"`

	ID              int64     `bun:"id,pk,autoincrement"`
	Slug            string    `bun:"slug,notnull"`
	Name            string    `bun:"name,notnull"`
	AvatarURL       *string   `bun:"avatar_url"`
	Tagline         *string   `bun:"tagline"`
	Description     *string   `bun:"description"`
	Tier            string    `bun:"tier,notnull,default:'free'"`
	SystemPrompt    string    `bun:"system_prompt,notnull"`
	LLMProviderName string    `bun:"llm_provider_name,notnull"`
	LLMModel        string    `bun:"llm_model,notnull"`
	LLMTemperature  float64   `bun:"llm_temperature,notnull,default:0.70"`
	LLMMaxTokens    int       `bun:"llm_max_tokens,notnull,default:2048"`
	TTSProviderName string    `bun:"tts_provider_name,notnull"`
	TTSVoiceID      string    `bun:"tts_voice_id,notnull"`
	TTSSpeed        float64   `bun:"tts_speed,notnull,default:1.00"`
	DefaultDeckID   int64     `bun:"default_deck_id,notnull"`
	SortOrder       int       `bun:"sort_order,notnull,default:0"`
	IsPublished     bool      `bun:"is_published,notnull,default:false"`
	CreatedAt       time.Time `bun:"created_at,nullzero,notnull,default:current_timestamp"`
	UpdatedAt       time.Time `bun:"updated_at,nullzero,notnull,default:current_timestamp"`
}

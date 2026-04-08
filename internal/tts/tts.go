// Package tts defines the provider-agnostic interface for text-to-
// speech used by Tarot Quest. The Registry holds named Synthesizer
// instances built from configuration.
//
// Currently supported kinds:
//   - elevenlabs: official ElevenLabs HTTP API
//   - edge_tts: third-party realdubbing.com proxy that wraps
//     Microsoft Edge TTS; voice IDs use the canonical Microsoft
//     naming (e.g. zh-CN-XiaoxiaoNeural)
package tts

import (
	"context"
	"errors"
)

// ErrProviderNotFound is returned by Registry.Get when no provider
// with the given name is registered.
var ErrProviderNotFound = errors.New("tts provider not found")

// SynthRequest is the input to Synthesize.
//
// TODO(P5): add Speed/Rate field once a provider is added that
// supports it (ElevenLabs voice_settings does not expose speed
// directly; Microsoft Edge TTS via realdubbing exposes a "rate"
// parameter that we don't yet pass through).
type SynthRequest struct {
	Text    string
	VoiceID string
}

// SynthResponse is the output of a successful Synthesize call.
type SynthResponse struct {
	Audio      []byte
	MimeType   string // typically "audio/mpeg"
	DurationMs int    // 0 if the provider doesn't return duration metadata
}

// Voice describes one voice option exposed by ListVoices.
type Voice struct {
	ID          string
	Name        string
	Language    string
	Gender      string
	Description string
}

// Synthesizer is the interface every TTS backend implements.
type Synthesizer interface {
	Name() string
	Synthesize(ctx context.Context, req SynthRequest) (SynthResponse, error)
	ListVoices(ctx context.Context) ([]Voice, error)
}

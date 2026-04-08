// Package llm defines the provider-agnostic interface for chat-style
// language model calls used by Tarot Quest. The Registry holds named
// Provider instances built from configuration; consumers look up a
// Provider by name and call Chat or ChatStream.
//
// The current implementation supports the openai_compatible kind,
// which covers any OpenAI-compatible HTTP endpoint (OpenRouter,
// SiliconFlow, vanilla OpenAI, etc.). Future kinds (e.g. anthropic
// native) can be added by implementing the Provider interface.
package llm

import (
	"context"
	"errors"
)

// ErrProviderNotFound is returned by Registry.Get when no provider with
// the given name is registered.
var ErrProviderNotFound = errors.New("llm provider not found")

// Role of a chat message.
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
)

// Message is one entry in a chat conversation history.
type Message struct {
	Role    Role
	Content string
}

// ChatRequest is the input to Chat / ChatStream. Model is required.
//
// Temperature and MaxTokens use a "zero means default" convention:
// passing 0 (the Go zero value) is interpreted as "use the provider
// default" (currently Temperature=0.7, MaxTokens=2048). This means
// callers cannot literally request Temperature=0 — pass a tiny value
// like 0.0001 if you need near-deterministic output. P5+ persona
// configs always pass explicit non-zero values, so this affects only
// ad-hoc callers and reproducibility tests.
//
// TODO(post-MVP): consider switching to *float32 / *int pointer
// fields if literal-zero support is needed.
type ChatRequest struct {
	Model       string
	Messages    []Message
	Temperature float32
	MaxTokens   int
}

// ChatResponse is the result of a non-streaming Chat call.
type ChatResponse struct {
	Content          string
	FinishReason     string
	PromptTokens     int
	CompletionTokens int
}

// ChatChunk is one streamed delta from ChatStream. The producer
// goroutine sends Delta-bearing chunks as text arrives. The final
// chunk has FinishReason set and may include token counts. If the
// stream errors mid-flight, the producer sends a chunk with Err set
// and then closes the channel.
type ChatChunk struct {
	Delta            string
	FinishReason     string
	PromptTokens     int
	CompletionTokens int
	Err              error
}

// Provider is the interface every LLM backend implements.
type Provider interface {
	// Name returns the registered name of this provider instance.
	Name() string

	// Chat issues a non-streaming completion request and returns the
	// full response. The context governs the request lifetime.
	Chat(ctx context.Context, req ChatRequest) (ChatResponse, error)

	// ChatStream issues a streaming completion request and returns a
	// channel that the caller must drain. The channel is closed by
	// the producer when the stream ends (normally or via error).
	// Setup errors are returned synchronously; mid-stream errors
	// arrive on the channel as ChatChunk{Err: ...}.
	ChatStream(ctx context.Context, req ChatRequest) (<-chan ChatChunk, error)
}

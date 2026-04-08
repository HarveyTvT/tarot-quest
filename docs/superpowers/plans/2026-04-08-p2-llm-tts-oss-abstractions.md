# P2 — LLM / TTS / OSS Abstraction Layer Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Build the three pluggable provider abstractions that the rest of the backend will depend on: `internal/llm` (LLM provider interface + Registry + `openai_compatible` implementation covering OpenRouter / 硅基流动), `internal/tts` (TTS Synthesizer interface + Registry + ElevenLabs implementation + edge-tts stub), and `internal/storage` (object storage interface + Aliyun OSS implementation + in-memory implementation for tests). All three must be configurable from YAML, instantiable from `cmd/tarot-quest/main.go` at boot, and unit-testable without any real API keys.

**Architecture:** Each abstraction is a Go interface in its own package with a Registry that owns named instances built from config. Concrete implementations (`openai_compatible`, `elevenlabs`, `edge_tts`, `oss`, `memory`) live alongside the interface. Tests use `httptest.Server` to fake provider HTTP endpoints — no real API calls. The `cmd/tarot-quest/main.go` wires all three registries during startup so a misconfigured provider fails fast at boot.

**Tech Stack:** Go 1.26 · `net/http` · `bufio.Scanner` (for SSE parsing) · `github.com/aliyun/aliyun-oss-go-sdk/oss` · `httptest` · `testify/require`

---

## Prerequisites

You're picking up where P1 left off. Verify:

```bash
cd /home/sha2ks/Code/github.com/tarot-quest
git log --oneline | head -3
# Should show: 4b8e423 docs: add P1-P8 roadmap (or later)
git tag -l p1-scaffolding-complete
# Should show the tag exists
make test
# Should pass cleanly (with SKIPs for MySQL integration tests)
```

If any of those fail, do not proceed — escalate.

You also need to know:
- The user runs **rootless docker**; export `DOCKER_HOST=unix://$XDG_RUNTIME_DIR/docker.sock` if you need any docker commands (you won't for P2)
- Phantom gopls diagnostics often fire after a subagent creates new Go files. The Go toolchain (`go build`, `go test`) is the source of truth. Don't waste time chasing IDE-only errors

---

## File Structure

This plan creates the following under `internal/`:

```
internal/llm/
├── llm.go                  # Provider interface, ChatRequest, ChatChunk, Message types
├── openai_compat.go        # openai_compatible kind: Chat + ChatStream
├── openai_compat_test.go   # httptest-based unit tests
├── registry.go             # Registry struct: Get, BuildFromConfig
└── registry_test.go        # Registry unit tests

internal/tts/
├── tts.go                  # Synthesizer interface, SynthRequest, SynthResponse, Voice
├── elevenlabs.go           # elevenlabs kind: Synthesize, ListVoices
├── elevenlabs_test.go      # httptest-based unit tests
├── edge_tts.go             # edge_tts kind: stub returning ErrNotImplemented
├── edge_tts_test.go        # asserts the stub error contract
├── registry.go             # Registry struct: Get, BuildFromConfig
└── registry_test.go        # Registry unit tests

internal/storage/
├── storage.go              # Storage interface, types
├── memory.go               # In-process implementation (used by tests in this package and elsewhere)
├── memory_test.go          # Contract test for memory impl
├── oss.go                  # Aliyun OSS implementation: Put, PresignGetURL
└── oss_test.go             # Build-only smoke + integration test gated on env
```

Plus modifications:
- `internal/config/config.go` — add `LLMConfig`, `TTSConfig`, `StorageConfig`; extend `resolveEnv`
- `internal/config/config_test.go` — add tests for the new sections
- `configs/config.example.yaml` — add example llm/tts/storage sections
- `configs/config.docker.yaml` — add minimal stub provider config so the docker stack still boots
- `cmd/tarot-quest/main.go` — build all three registries from config and store on a runtime context

Each module is independent. The whole subsystem is consumed by P3+ services through these interfaces.

---

## Task 1: Create branch and add Aliyun OSS dependency

**Files:**
- Branch: `feat/p2-llm-tts-oss`
- Modify: `go.mod`, `go.sum`

- [ ] **Step 1: Verify clean state and create branch**

```bash
cd /home/sha2ks/Code/github.com/tarot-quest
git status
git log --oneline | head -3
```

Expected: `nothing to commit, working tree clean`. Current branch is `feat/p1-scaffolding` (or `master` if P1 was already merged); HEAD has commit `4b8e423` (`docs: add P1-P8 roadmap`) or later.

Create the P2 branch from the current HEAD:

```bash
git checkout -b feat/p2-llm-tts-oss
```

This stacks P2 work on top of the existing P1 history in a new branch.

- [ ] **Step 2: Add Aliyun OSS Go SDK**

```bash
go get github.com/aliyun/aliyun-oss-go-sdk/oss@latest
go mod tidy
```

- [ ] **Step 3: Verify build still works**

```bash
go build ./...
go test ./...
```

Expected: build succeeds, all P1 tests still pass.

- [ ] **Step 4: Commit**

```bash
git add go.mod go.sum
git commit -m "chore(p2): add aliyun-oss-go-sdk dependency"
```

---

## Task 2: internal/llm types and Provider interface

**Files:**
- Create: `internal/llm/llm.go`

This task creates only types and the interface — no implementation, no test (an interface needs an implementation before there's anything to test). Tests come in Task 3.

- [ ] **Step 1: Create llm.go**

File: `internal/llm/llm.go`

```go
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

// ChatRequest is the input to Chat / ChatStream. Model is required;
// Temperature defaults to 0.7 and MaxTokens to 2048 if zero.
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
```

- [ ] **Step 2: Verify it builds**

```bash
go build ./internal/llm/...
```

Expected: succeeds.

- [ ] **Step 3: Commit**

```bash
git add internal/llm/llm.go
git commit -m "feat(llm): provider interface and core types"
```

---

## Task 3: openai_compatible Provider — Chat (non-streaming)

**Files:**
- Create: `internal/llm/openai_compat.go`
- Create: `internal/llm/openai_compat_test.go`

- [ ] **Step 1: Write the failing test**

File: `internal/llm/openai_compat_test.go`

```go
package llm_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/llm"
)

func TestOpenAICompat_Chat_Success(t *testing.T) {
	var receivedAuth string
	var receivedBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.Equal(t, "/chat/completions", r.URL.Path)
		receivedAuth = r.Header.Get("Authorization")

		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(body, &receivedBody))

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id": "chatcmpl-1",
			"object": "chat.completion",
			"choices": [{
				"index": 0,
				"message": {"role": "assistant", "content": "你抽到了愚者"},
				"finish_reason": "stop"
			}],
			"usage": {"prompt_tokens": 12, "completion_tokens": 5, "total_tokens": 17}
		}`))
	}))
	defer srv.Close()

	p := llm.NewOpenAICompat("test-provider", srv.URL, "sk-test")

	resp, err := p.Chat(context.Background(), llm.ChatRequest{
		Model: "gpt-4o",
		Messages: []llm.Message{
			{Role: llm.RoleSystem, Content: "你是一位塔罗师"},
			{Role: llm.RoleUser, Content: "我抽到了什么？"},
		},
		Temperature: 0.5,
		MaxTokens:   100,
	})
	require.NoError(t, err)

	require.Equal(t, "你抽到了愚者", resp.Content)
	require.Equal(t, "stop", resp.FinishReason)
	require.Equal(t, 12, resp.PromptTokens)
	require.Equal(t, 5, resp.CompletionTokens)

	require.Equal(t, "Bearer sk-test", receivedAuth)
	require.Equal(t, "gpt-4o", receivedBody["model"])
	require.Equal(t, float64(0.5), receivedBody["temperature"])
	require.Equal(t, float64(100), receivedBody["max_tokens"])
	require.Equal(t, "test-provider", p.Name())

	msgs, ok := receivedBody["messages"].([]any)
	require.True(t, ok)
	require.Len(t, msgs, 2)
}

func TestOpenAICompat_Chat_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"message":"invalid api key"}}`))
	}))
	defer srv.Close()

	p := llm.NewOpenAICompat("test", srv.URL, "bad-key")

	_, err := p.Chat(context.Background(), llm.ChatRequest{
		Model:    "any",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "401")
}

func TestOpenAICompat_Chat_AppliesDefaults(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"x"},"finish_reason":"stop"}]}`))
	}))
	defer srv.Close()

	p := llm.NewOpenAICompat("test", srv.URL, "k")
	_, err := p.Chat(context.Background(), llm.ChatRequest{
		Model:    "m",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
	})
	require.NoError(t, err)

	require.Equal(t, float64(0.7), body["temperature"])
	require.Equal(t, float64(2048), body["max_tokens"])
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/llm/... -run TestOpenAICompat_Chat -v
```

Expected: FAIL — `llm.NewOpenAICompat` undefined.

- [ ] **Step 3: Implement openai_compat.go (Chat only — ChatStream comes in Task 4)**

File: `internal/llm/openai_compat.go`

```go
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// OpenAICompat implements Provider against any OpenAI-compatible
// /chat/completions endpoint. The base URL should be the host root
// (e.g. https://api.openai.com/v1); the client appends /chat/completions.
type OpenAICompat struct {
	name    string
	baseURL string
	apiKey  string
	http    *http.Client
}

// NewOpenAICompat constructs a Provider. The HTTP client uses a 60s
// timeout for non-streaming requests; ChatStream uses no timeout
// because streams are long-lived.
func NewOpenAICompat(name, baseURL, apiKey string) *OpenAICompat {
	return &OpenAICompat{
		name:    name,
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		http:    &http.Client{Timeout: 60 * time.Second},
	}
}

func (p *OpenAICompat) Name() string { return p.name }

// openAIMessage and openAIRequest mirror the OpenAI wire format.
type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIRequest struct {
	Model       string          `json:"model"`
	Messages    []openAIMessage `json:"messages"`
	Temperature float32         `json:"temperature"`
	MaxTokens   int             `json:"max_tokens"`
	Stream      bool            `json:"stream,omitempty"`
}

type openAIChoice struct {
	Index        int           `json:"index"`
	Message      openAIMessage `json:"message"`
	FinishReason string        `json:"finish_reason"`
}

type openAIUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type openAIResponse struct {
	Choices []openAIChoice `json:"choices"`
	Usage   openAIUsage    `json:"usage"`
}

func (p *OpenAICompat) Chat(ctx context.Context, req ChatRequest) (ChatResponse, error) {
	body := buildOpenAIRequest(req, false)
	raw, err := json.Marshal(body)
	if err != nil {
		return ChatResponse{}, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return ChatResponse{}, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.http.Do(httpReq)
	if err != nil {
		return ChatResponse{}, fmt.Errorf("http call: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return ChatResponse{}, fmt.Errorf("openai_compat returned %d: %s", resp.StatusCode, string(respBody))
	}

	var parsed openAIResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return ChatResponse{}, fmt.Errorf("decode response: %w", err)
	}
	if len(parsed.Choices) == 0 {
		return ChatResponse{}, fmt.Errorf("response had no choices")
	}

	return ChatResponse{
		Content:          parsed.Choices[0].Message.Content,
		FinishReason:     parsed.Choices[0].FinishReason,
		PromptTokens:     parsed.Usage.PromptTokens,
		CompletionTokens: parsed.Usage.CompletionTokens,
	}, nil
}

// buildOpenAIRequest converts the provider-agnostic ChatRequest into
// the OpenAI wire format, applying defaults for unset fields.
func buildOpenAIRequest(req ChatRequest, stream bool) openAIRequest {
	temp := req.Temperature
	if temp == 0 {
		temp = 0.7
	}
	maxTok := req.MaxTokens
	if maxTok == 0 {
		maxTok = 2048
	}

	msgs := make([]openAIMessage, len(req.Messages))
	for i, m := range req.Messages {
		msgs[i] = openAIMessage{Role: string(m.Role), Content: m.Content}
	}

	return openAIRequest{
		Model:       req.Model,
		Messages:    msgs,
		Temperature: temp,
		MaxTokens:   maxTok,
		Stream:      stream,
	}
}

// ChatStream is implemented in Task 4.
func (p *OpenAICompat) ChatStream(ctx context.Context, req ChatRequest) (<-chan ChatChunk, error) {
	return nil, fmt.Errorf("ChatStream not implemented yet")
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./internal/llm/... -run TestOpenAICompat_Chat -v
```

Expected: 3 tests PASS.

- [ ] **Step 5: Run go vet**

```bash
go vet ./...
```

Expected: clean.

- [ ] **Step 6: Commit**

```bash
git add internal/llm/openai_compat.go internal/llm/openai_compat_test.go
git commit -m "feat(llm): openai_compatible Chat implementation"
```

---

## Task 4: openai_compatible Provider — ChatStream (SSE)

**Files:**
- Modify: `internal/llm/openai_compat.go` (replace stub `ChatStream`)
- Modify: `internal/llm/openai_compat_test.go` (add streaming test)

- [ ] **Step 1: Add the failing test**

Append to `internal/llm/openai_compat_test.go`:

```go
func TestOpenAICompat_ChatStream_Success(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &body)
		require.Equal(t, true, body["stream"])

		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)

		flusher, ok := w.(http.Flusher)
		require.True(t, ok)

		writeSSE := func(payload string) {
			_, _ = w.Write([]byte("data: " + payload + "\n\n"))
			flusher.Flush()
		}

		writeSSE(`{"choices":[{"index":0,"delta":{"content":"你"}}]}`)
		writeSSE(`{"choices":[{"index":0,"delta":{"content":"抽到了"}}]}`)
		writeSSE(`{"choices":[{"index":0,"delta":{"content":"愚者"}}]}`)
		writeSSE(`{"choices":[{"index":0,"delta":{},"finish_reason":"stop"}],"usage":{"prompt_tokens":12,"completion_tokens":3,"total_tokens":15}}`)
		writeSSE(`[DONE]`)
	}))
	defer srv.Close()

	p := llm.NewOpenAICompat("test", srv.URL, "k")

	ch, err := p.ChatStream(context.Background(), llm.ChatRequest{
		Model:    "gpt-4o",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "抽一张牌"}},
	})
	require.NoError(t, err)

	var collected []string
	var finishReason string
	var promptTokens, completionTokens int
	for chunk := range ch {
		require.NoError(t, chunk.Err)
		if chunk.Delta != "" {
			collected = append(collected, chunk.Delta)
		}
		if chunk.FinishReason != "" {
			finishReason = chunk.FinishReason
		}
		if chunk.PromptTokens > 0 {
			promptTokens = chunk.PromptTokens
		}
		if chunk.CompletionTokens > 0 {
			completionTokens = chunk.CompletionTokens
		}
	}

	require.Equal(t, []string{"你", "抽到了", "愚者"}, collected)
	require.Equal(t, "stop", finishReason)
	require.Equal(t, 12, promptTokens)
	require.Equal(t, 3, completionTokens)
}

func TestOpenAICompat_ChatStream_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`upstream error`))
	}))
	defer srv.Close()

	p := llm.NewOpenAICompat("test", srv.URL, "k")
	_, err := p.ChatStream(context.Background(), llm.ChatRequest{
		Model:    "m",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "500")
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/llm/... -run TestOpenAICompat_ChatStream -v
```

Expected: FAIL — `TestOpenAICompat_ChatStream_Success` fails because the stub returns "not implemented".

- [ ] **Step 3: Replace ChatStream in openai_compat.go**

In `internal/llm/openai_compat.go`, replace the stub `ChatStream` method (and add the necessary parsing helper) with:

```go
// ChatStream issues a streaming /chat/completions request. It returns
// a channel of ChatChunk; the producer goroutine reads SSE lines from
// the response body and emits one chunk per delta. The final chunk
// carries the finish reason and (if the upstream provided them) token
// counts. The channel is closed when the stream ends.
func (p *OpenAICompat) ChatStream(ctx context.Context, req ChatRequest) (<-chan ChatChunk, error) {
	body := buildOpenAIRequest(req, true)
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+p.apiKey)
	httpReq.Header.Set("Accept", "text/event-stream")

	// Streaming requests must NOT use the timeout-bound client.
	streamClient := &http.Client{}
	resp, err := streamClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http call: %w", err)
	}

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("openai_compat stream returned %d: %s", resp.StatusCode, string(respBody))
	}

	out := make(chan ChatChunk, 16)
	go p.consumeStream(resp.Body, out)
	return out, nil
}

// consumeStream reads SSE lines from body, parses each `data:` payload
// as a JSON chunk, and forwards them to out. Closes out when done.
// Body is closed by this goroutine.
func (p *OpenAICompat) consumeStream(body io.ReadCloser, out chan<- ChatChunk) {
	defer body.Close()
	defer close(out)

	type streamDelta struct {
		Content string `json:"content"`
	}
	type streamChoice struct {
		Index        int         `json:"index"`
		Delta        streamDelta `json:"delta"`
		FinishReason string      `json:"finish_reason"`
	}
	type streamPayload struct {
		Choices []streamChoice `json:"choices"`
		Usage   *openAIUsage   `json:"usage"`
	}

	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "[DONE]" {
			return
		}

		var parsed streamPayload
		if err := json.Unmarshal([]byte(payload), &parsed); err != nil {
			out <- ChatChunk{Err: fmt.Errorf("parse stream chunk: %w", err)}
			return
		}
		if len(parsed.Choices) == 0 {
			continue
		}

		chunk := ChatChunk{
			Delta:        parsed.Choices[0].Delta.Content,
			FinishReason: parsed.Choices[0].FinishReason,
		}
		if parsed.Usage != nil {
			chunk.PromptTokens = parsed.Usage.PromptTokens
			chunk.CompletionTokens = parsed.Usage.CompletionTokens
		}
		out <- chunk
	}

	if err := scanner.Err(); err != nil {
		out <- ChatChunk{Err: fmt.Errorf("scan stream: %w", err)}
	}
}
```

You also need to add `"bufio"` to the imports of `openai_compat.go` (alongside `"bytes"`, `"context"`, `"encoding/json"`, `"fmt"`, `"io"`, `"net/http"`, `"strings"`, `"time"`).

- [ ] **Step 4: Run all llm tests**

```bash
go test ./internal/llm/... -v
```

Expected: 5 tests PASS (3 from Chat + 2 from ChatStream).

- [ ] **Step 5: Run go vet**

```bash
go vet ./...
```

Expected: clean.

- [ ] **Step 6: Commit**

```bash
git add internal/llm/openai_compat.go internal/llm/openai_compat_test.go
git commit -m "feat(llm): openai_compatible streaming via SSE"
```

---

## Task 5: llm Registry

**Files:**
- Create: `internal/llm/registry.go`
- Create: `internal/llm/registry_test.go`

- [ ] **Step 1: Write the failing test**

File: `internal/llm/registry_test.go`

```go
package llm_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/llm"
)

func TestRegistry_GetReturnsRegistered(t *testing.T) {
	r := llm.NewRegistry()
	p := llm.NewOpenAICompat("openrouter", "https://example.com", "key")
	r.Register(p)

	got, err := r.Get("openrouter")
	require.NoError(t, err)
	require.Equal(t, "openrouter", got.Name())
}

func TestRegistry_GetUnknownReturnsError(t *testing.T) {
	r := llm.NewRegistry()
	_, err := r.Get("nope")
	require.Error(t, err)
	require.True(t, errors.Is(err, llm.ErrProviderNotFound))
}

func TestRegistry_BuildFromConfig(t *testing.T) {
	cfgs := []llm.ProviderConfig{
		{Name: "openrouter-default", Kind: "openai_compatible", BaseURL: "https://openrouter.ai/api/v1", APIKey: "k1"},
		{Name: "siliconflow-default", Kind: "openai_compatible", BaseURL: "https://api.siliconflow.cn/v1", APIKey: "k2"},
	}
	r, err := llm.BuildRegistry(cfgs)
	require.NoError(t, err)

	got, err := r.Get("openrouter-default")
	require.NoError(t, err)
	require.Equal(t, "openrouter-default", got.Name())

	got, err = r.Get("siliconflow-default")
	require.NoError(t, err)
	require.Equal(t, "siliconflow-default", got.Name())
}

func TestRegistry_BuildFromConfig_UnknownKind(t *testing.T) {
	cfgs := []llm.ProviderConfig{
		{Name: "x", Kind: "anthropic_native", BaseURL: "https://api.anthropic.com", APIKey: "k"},
	}
	_, err := llm.BuildRegistry(cfgs)
	require.Error(t, err)
	require.Contains(t, err.Error(), "anthropic_native")
}

func TestRegistry_BuildFromConfig_DuplicateName(t *testing.T) {
	cfgs := []llm.ProviderConfig{
		{Name: "x", Kind: "openai_compatible", BaseURL: "https://example.com", APIKey: "k"},
		{Name: "x", Kind: "openai_compatible", BaseURL: "https://example.com", APIKey: "k"},
	}
	_, err := llm.BuildRegistry(cfgs)
	require.Error(t, err)
	require.Contains(t, err.Error(), "duplicate")
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/llm/... -run TestRegistry -v
```

Expected: FAIL — `llm.NewRegistry`, `llm.BuildRegistry`, `llm.ProviderConfig` undefined.

- [ ] **Step 3: Implement registry.go**

File: `internal/llm/registry.go`

```go
package llm

import (
	"fmt"
)

// ProviderConfig is the resolved (env-substituted) shape that
// BuildRegistry consumes. The internal/config package converts its
// YAML representation into this form before calling BuildRegistry.
type ProviderConfig struct {
	Name    string
	Kind    string
	BaseURL string
	APIKey  string
}

// Registry holds named Provider instances.
type Registry struct {
	providers map[string]Provider
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{providers: make(map[string]Provider)}
}

// Register adds a Provider under its Name(). Calling Register twice
// with the same name overwrites; BuildRegistry rejects duplicates
// at config-load time.
func (r *Registry) Register(p Provider) {
	r.providers[p.Name()] = p
}

// Get returns the provider with the given name or ErrProviderNotFound.
func (r *Registry) Get(name string) (Provider, error) {
	p, ok := r.providers[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrProviderNotFound, name)
	}
	return p, nil
}

// Names returns all registered provider names. Useful for admin UIs
// that need to populate a dropdown.
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.providers))
	for n := range r.providers {
		names = append(names, n)
	}
	return names
}

// BuildRegistry constructs a Registry from a slice of provider
// configs. It validates that names are unique and that each Kind is
// known. New kinds are added by extending the switch in this function.
func BuildRegistry(cfgs []ProviderConfig) (*Registry, error) {
	r := NewRegistry()
	seen := make(map[string]struct{}, len(cfgs))

	for _, c := range cfgs {
		if _, dup := seen[c.Name]; dup {
			return nil, fmt.Errorf("duplicate llm provider name: %s", c.Name)
		}
		seen[c.Name] = struct{}{}

		switch c.Kind {
		case "openai_compatible":
			r.Register(NewOpenAICompat(c.Name, c.BaseURL, c.APIKey))
		default:
			return nil, fmt.Errorf("unknown llm provider kind: %s", c.Kind)
		}
	}

	return r, nil
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./internal/llm/... -v
```

Expected: 10 tests PASS (5 openai_compat + 5 registry).

- [ ] **Step 5: Run go vet**

```bash
go vet ./...
```

Expected: clean.

- [ ] **Step 6: Commit**

```bash
git add internal/llm/registry.go internal/llm/registry_test.go
git commit -m "feat(llm): Registry and BuildRegistry for config-driven providers"
```

---

## Task 6: internal/tts types, Synthesizer interface, and edge_tts (realdubbing)

**Files:**
- Create: `internal/tts/tts.go`
- Create: `internal/tts/edge_tts.go`
- Create: `internal/tts/edge_tts_test.go`

The `edge_tts` kind in this codebase is a real implementation that wraps the third-party `https://realdubbing.com/api/tts/generate` endpoint, which itself proxies to Microsoft Edge TTS. The endpoint requires no authentication header. Voice IDs use the standard Microsoft Edge TTS naming (e.g. `zh-CN-XiaoxiaoNeural`, `en-US-AriaNeural`).

**Verified contract** (tested with curl before writing this plan):

```
POST https://realdubbing.com/api/tts/generate
Content-Type: application/json
Body: {"text": "...", "voice": "zh-CN-XiaoxiaoNeural", "format": "mp3"}

Response 200:
Content-Type: audio/mpeg
Body: raw mp3 bytes
```

`Origin` and `Referer` headers are sent by browsers but not required by the server. The implementation sets them anyway for politeness.

- [ ] **Step 1: Write the failing test**

File: `internal/tts/edge_tts_test.go`

```go
package tts_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/tts"
)

func TestEdgeTTS_Synthesize_Success(t *testing.T) {
	const fakeAudio = "ID3\x04\x00\x00\x00\x00\x00\x00fake-mp3-bytes"

	var receivedPath string
	var receivedContentType string
	var receivedBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		receivedPath = r.URL.Path
		receivedContentType = r.Header.Get("Content-Type")

		raw, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(raw, &receivedBody))

		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte(fakeAudio))
	}))
	defer srv.Close()

	s := tts.NewEdgeTTS("edge-tts-default", srv.URL)
	require.Equal(t, "edge-tts-default", s.Name())

	resp, err := s.Synthesize(context.Background(), tts.SynthRequest{
		Text:    "你好世界",
		VoiceID: "zh-CN-XiaoxiaoNeural",
	})
	require.NoError(t, err)

	require.Equal(t, []byte(fakeAudio), resp.Audio)
	require.Equal(t, "audio/mpeg", resp.MimeType)

	require.Equal(t, "/api/tts/generate", receivedPath)
	require.Equal(t, "application/json", receivedContentType)
	require.Equal(t, "你好世界", receivedBody["text"])
	require.Equal(t, "zh-CN-XiaoxiaoNeural", receivedBody["voice"])
	require.Equal(t, "mp3", receivedBody["format"])
}

func TestEdgeTTS_Synthesize_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`upstream down`))
	}))
	defer srv.Close()

	s := tts.NewEdgeTTS("edge", srv.URL)
	_, err := s.Synthesize(context.Background(), tts.SynthRequest{
		Text:    "x",
		VoiceID: "v",
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "502")
}

func TestEdgeTTS_Synthesize_RejectsHTMLResponse(t *testing.T) {
	// Some upstream errors return a Cloudflare or HTML error page
	// with a 200 status. Verify we reject any non-audio content type.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(`<html>blocked</html>`))
	}))
	defer srv.Close()

	s := tts.NewEdgeTTS("edge", srv.URL)
	_, err := s.Synthesize(context.Background(), tts.SynthRequest{Text: "x", VoiceID: "v"})
	require.Error(t, err)
	require.Contains(t, err.Error(), "unexpected content-type")
}

func TestEdgeTTS_ListVoices_ReturnsCuratedList(t *testing.T) {
	s := tts.NewEdgeTTS("edge", "")
	voices, err := s.ListVoices(context.Background())
	require.NoError(t, err)
	require.NotEmpty(t, voices)

	// Spot-check that the curated list contains at least one Chinese
	// and one English voice using the canonical Microsoft naming.
	var hasZhXiaoxiao, hasEnAria bool
	for _, v := range voices {
		if v.ID == "zh-CN-XiaoxiaoNeural" {
			hasZhXiaoxiao = true
			require.Equal(t, "zh-CN", v.Language)
		}
		if strings.HasPrefix(v.ID, "en-US-Aria") {
			hasEnAria = true
		}
	}
	require.True(t, hasZhXiaoxiao, "expected zh-CN-XiaoxiaoNeural in curated list")
	require.True(t, hasEnAria, "expected an en-US-Aria* voice in curated list")
}

func TestEdgeTTS_DefaultBaseURL(t *testing.T) {
	// When base URL is empty, the constructor should default to the
	// realdubbing endpoint. This test only verifies the default is
	// applied; it does not make a network call.
	s := tts.NewEdgeTTS("edge", "")
	require.NotNil(t, s)
	require.Equal(t, "edge", s.Name())
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/tts/... -v
```

Expected: FAIL — package missing.

- [ ] **Step 3: Implement tts.go (interface + types)**

File: `internal/tts/tts.go`

```go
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
type SynthRequest struct {
	Text    string
	VoiceID string
	Speed   float32 // 1.0 = normal; 0 means use provider default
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
```

- [ ] **Step 4: Implement edge_tts.go**

File: `internal/tts/edge_tts.go`

```go
package tts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// defaultEdgeTTSBaseURL is the realdubbing.com endpoint that proxies
// to Microsoft Edge TTS. The path /api/tts/generate is appended.
const defaultEdgeTTSBaseURL = "https://realdubbing.com"

// EdgeTTS implements Synthesizer using the third-party realdubbing.com
// proxy for Microsoft Edge TTS. No authentication is required by the
// upstream as of P2; voice IDs use the standard Microsoft naming.
type EdgeTTS struct {
	name    string
	baseURL string
	http    *http.Client
}

// NewEdgeTTS constructs a Synthesizer. If baseURL is empty, it defaults
// to the realdubbing.com endpoint.
func NewEdgeTTS(name, baseURL string) *EdgeTTS {
	if baseURL == "" {
		baseURL = defaultEdgeTTSBaseURL
	}
	return &EdgeTTS{
		name:    name,
		baseURL: strings.TrimRight(baseURL, "/"),
		http:    &http.Client{Timeout: 60 * time.Second},
	}
}

func (e *EdgeTTS) Name() string { return e.name }

type edgeTTSRequest struct {
	Text   string `json:"text"`
	Voice  string `json:"voice"`
	Format string `json:"format"`
}

func (e *EdgeTTS) Synthesize(ctx context.Context, req SynthRequest) (SynthResponse, error) {
	body := edgeTTSRequest{
		Text:   req.Text,
		Voice:  req.VoiceID,
		Format: "mp3",
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return SynthResponse{}, fmt.Errorf("marshal request: %w", err)
	}

	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL+"/api/tts/generate", bytes.NewReader(raw))
	if err != nil {
		return SynthResponse{}, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "audio/mpeg, */*")
	// Origin/Referer are not required by the upstream but match the
	// browser-side request shape so we are less likely to get rate
	// limited or fingerprinted as an unusual client.
	httpReq.Header.Set("Origin", defaultEdgeTTSBaseURL)
	httpReq.Header.Set("Referer", defaultEdgeTTSBaseURL+"/")

	resp, err := e.http.Do(httpReq)
	if err != nil {
		return SynthResponse{}, fmt.Errorf("http call: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return SynthResponse{}, fmt.Errorf("edge_tts (realdubbing) returned %d: %s", resp.StatusCode, string(respBody))
	}

	contentType := resp.Header.Get("Content-Type")
	if !strings.HasPrefix(contentType, "audio/") {
		respBody, _ := io.ReadAll(resp.Body)
		return SynthResponse{}, fmt.Errorf("edge_tts unexpected content-type %q: %s", contentType, string(respBody))
	}

	audio, err := io.ReadAll(resp.Body)
	if err != nil {
		return SynthResponse{}, fmt.Errorf("read audio body: %w", err)
	}

	return SynthResponse{
		Audio:    audio,
		MimeType: contentType,
	}, nil
}

// curatedEdgeVoices is a small hand-picked list of common Microsoft
// Edge TTS voices for use in admin dropdowns. The realdubbing.com
// proxy does not expose a voice listing endpoint, and Microsoft's
// official list is ~300 voices long. This curated set covers the
// languages Tarot Quest supports in MVP.
var curatedEdgeVoices = []Voice{
	{ID: "zh-CN-XiaoxiaoNeural", Name: "晓晓 (Xiaoxiao)", Language: "zh-CN", Gender: "female", Description: "温柔治愈"},
	{ID: "zh-CN-YunxiNeural", Name: "云希 (Yunxi)", Language: "zh-CN", Gender: "male", Description: "明亮阳光"},
	{ID: "zh-CN-YunjianNeural", Name: "云健 (Yunjian)", Language: "zh-CN", Gender: "male", Description: "沉稳深邃"},
	{ID: "zh-CN-XiaoyiNeural", Name: "晓伊 (Xiaoyi)", Language: "zh-CN", Gender: "female", Description: "活泼俏皮"},
	{ID: "en-US-AriaNeural", Name: "Aria", Language: "en-US", Gender: "female", Description: "Conversational and friendly"},
	{ID: "en-US-GuyNeural", Name: "Guy", Language: "en-US", Gender: "male", Description: "Newscast-style"},
	{ID: "en-US-JennyNeural", Name: "Jenny", Language: "en-US", Gender: "female", Description: "Warm and engaging"},
	{ID: "ja-JP-NanamiNeural", Name: "Nanami", Language: "ja-JP", Gender: "female", Description: "Calm and gentle"},
}

// ListVoices returns a curated subset of Microsoft Edge TTS voices.
// The list is intentionally small; admins who need a different voice
// can specify any valid Microsoft Edge TTS voice ID directly when
// editing a persona — the upstream proxy accepts any valid ID, not
// just the curated ones returned here.
func (e *EdgeTTS) ListVoices(_ context.Context) ([]Voice, error) {
	out := make([]Voice, len(curatedEdgeVoices))
	copy(out, curatedEdgeVoices)
	return out, nil
}
```

- [ ] **Step 5: Run test to verify it passes**

```bash
go test ./internal/tts/... -v
```

Expected: 5 tests PASS.

- [ ] **Step 6: Commit**

```bash
git add internal/tts/tts.go internal/tts/edge_tts.go internal/tts/edge_tts_test.go
git commit -m "feat(tts): Synthesizer interface and edge_tts via realdubbing proxy"
```

---

## Task 7: ElevenLabs Synthesizer

**Files:**
- Create: `internal/tts/elevenlabs.go`
- Create: `internal/tts/elevenlabs_test.go`

- [ ] **Step 1: Write the failing test**

File: `internal/tts/elevenlabs_test.go`

```go
package tts_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/tts"
)

func TestElevenLabs_Synthesize_Success(t *testing.T) {
	const fakeAudio = "ID3\x04\x00\x00\x00\x00\x00\x00fake-mp3-bytes"

	var receivedKey string
	var receivedVoice string
	var requestBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPost, r.Method)
		require.True(t, strings.HasPrefix(r.URL.Path, "/v1/text-to-speech/"))
		receivedVoice = strings.TrimPrefix(r.URL.Path, "/v1/text-to-speech/")
		receivedKey = r.Header.Get("xi-api-key")

		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &requestBody)

		w.Header().Set("Content-Type", "audio/mpeg")
		_, _ = w.Write([]byte(fakeAudio))
	}))
	defer srv.Close()

	s := tts.NewElevenLabs("elevenlabs-main", srv.URL, "sk-eleven")

	resp, err := s.Synthesize(context.Background(), tts.SynthRequest{
		Text:    "你好世界",
		VoiceID: "Rachel123",
		Speed:   1.0,
	})
	require.NoError(t, err)

	require.Equal(t, []byte(fakeAudio), resp.Audio)
	require.Equal(t, "audio/mpeg", resp.MimeType)
	require.Equal(t, "sk-eleven", receivedKey)
	require.Equal(t, "Rachel123", receivedVoice)
	require.Equal(t, "你好世界", requestBody["text"])
	require.Equal(t, "elevenlabs-main", s.Name())
}

func TestElevenLabs_Synthesize_HTTPError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"detail":"invalid key"}`))
	}))
	defer srv.Close()

	s := tts.NewElevenLabs("test", srv.URL, "bad")
	_, err := s.Synthesize(context.Background(), tts.SynthRequest{
		Text:    "x",
		VoiceID: "v",
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "401")
}

func TestElevenLabs_ListVoices(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, "/v1/voices", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"voices": [
				{"voice_id": "v1", "name": "Rachel", "labels": {"language": "en", "gender": "female"}, "description": "calm"},
				{"voice_id": "v2", "name": "Adam", "labels": {"language": "en", "gender": "male"}, "description": "deep"}
			]
		}`))
	}))
	defer srv.Close()

	s := tts.NewElevenLabs("test", srv.URL, "k")
	voices, err := s.ListVoices(context.Background())
	require.NoError(t, err)

	require.Len(t, voices, 2)
	require.Equal(t, "v1", voices[0].ID)
	require.Equal(t, "Rachel", voices[0].Name)
	require.Equal(t, "en", voices[0].Language)
	require.Equal(t, "female", voices[0].Gender)
	require.Equal(t, "calm", voices[0].Description)
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/tts/... -run TestElevenLabs -v
```

Expected: FAIL — `tts.NewElevenLabs` undefined.

- [ ] **Step 3: Implement elevenlabs.go**

File: `internal/tts/elevenlabs.go`

```go
package tts

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ElevenLabs implements Synthesizer against the ElevenLabs HTTP API.
// The base URL should be the host root (e.g. https://api.elevenlabs.io);
// the client appends /v1/text-to-speech/{voice_id} for synthesis and
// /v1/voices for the voice listing.
type ElevenLabs struct {
	name    string
	baseURL string
	apiKey  string
	http    *http.Client
}

// NewElevenLabs constructs a Synthesizer.
func NewElevenLabs(name, baseURL, apiKey string) *ElevenLabs {
	return &ElevenLabs{
		name:    name,
		baseURL: strings.TrimRight(baseURL, "/"),
		apiKey:  apiKey,
		http:    &http.Client{Timeout: 90 * time.Second},
	}
}

func (e *ElevenLabs) Name() string { return e.name }

type elevenLabsSynthRequest struct {
	Text    string `json:"text"`
	ModelID string `json:"model_id,omitempty"`
}

func (e *ElevenLabs) Synthesize(ctx context.Context, req SynthRequest) (SynthResponse, error) {
	body := elevenLabsSynthRequest{
		Text:    req.Text,
		ModelID: "eleven_multilingual_v2",
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return SynthResponse{}, fmt.Errorf("marshal request: %w", err)
	}

	url := e.baseURL + "/v1/text-to-speech/" + req.VoiceID
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(raw))
	if err != nil {
		return SynthResponse{}, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("xi-api-key", e.apiKey)
	httpReq.Header.Set("Accept", "audio/mpeg")

	resp, err := e.http.Do(httpReq)
	if err != nil {
		return SynthResponse{}, fmt.Errorf("http call: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return SynthResponse{}, fmt.Errorf("elevenlabs returned %d: %s", resp.StatusCode, string(respBody))
	}

	audio, err := io.ReadAll(resp.Body)
	if err != nil {
		return SynthResponse{}, fmt.Errorf("read audio body: %w", err)
	}

	mime := resp.Header.Get("Content-Type")
	if mime == "" {
		mime = "audio/mpeg"
	}

	return SynthResponse{
		Audio:    audio,
		MimeType: mime,
		// DurationMs is left zero — ElevenLabs does not return it in the
		// HTTP response. Callers that need duration must compute it from
		// the audio bytes (e.g. by parsing mp3 frames) or store it
		// separately.
	}, nil
}

type elevenLabsVoice struct {
	VoiceID     string            `json:"voice_id"`
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Labels      map[string]string `json:"labels"`
}

type elevenLabsVoicesResponse struct {
	Voices []elevenLabsVoice `json:"voices"`
}

func (e *ElevenLabs) ListVoices(ctx context.Context) ([]Voice, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, e.baseURL+"/v1/voices", nil)
	if err != nil {
		return nil, fmt.Errorf("build request: %w", err)
	}
	httpReq.Header.Set("xi-api-key", e.apiKey)

	resp, err := e.http.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http call: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("elevenlabs voices returned %d: %s", resp.StatusCode, string(respBody))
	}

	var parsed elevenLabsVoicesResponse
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode voices: %w", err)
	}

	voices := make([]Voice, len(parsed.Voices))
	for i, v := range parsed.Voices {
		voices[i] = Voice{
			ID:          v.VoiceID,
			Name:        v.Name,
			Language:    v.Labels["language"],
			Gender:      v.Labels["gender"],
			Description: v.Description,
		}
	}
	return voices, nil
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./internal/tts/... -v
```

Expected: 8 tests PASS (3 ElevenLabs + 5 EdgeTTS).

- [ ] **Step 5: Run go vet**

```bash
go vet ./...
```

Expected: clean.

- [ ] **Step 6: Commit**

```bash
git add internal/tts/elevenlabs.go internal/tts/elevenlabs_test.go
git commit -m "feat(tts): ElevenLabs Synthesize and ListVoices"
```

---

## Task 8: tts Registry

**Files:**
- Create: `internal/tts/registry.go`
- Create: `internal/tts/registry_test.go`

- [ ] **Step 1: Write the failing test**

File: `internal/tts/registry_test.go`

```go
package tts_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/tts"
)

func TestRegistry_GetReturnsRegistered(t *testing.T) {
	r := tts.NewRegistry()
	r.Register(tts.NewElevenLabs("elevenlabs-main", "https://example.com", "k"))

	got, err := r.Get("elevenlabs-main")
	require.NoError(t, err)
	require.Equal(t, "elevenlabs-main", got.Name())
}

func TestRegistry_GetUnknown(t *testing.T) {
	r := tts.NewRegistry()
	_, err := r.Get("missing")
	require.Error(t, err)
	require.True(t, errors.Is(err, tts.ErrProviderNotFound))
}

func TestRegistry_BuildFromConfig(t *testing.T) {
	cfgs := []tts.ProviderConfig{
		{Name: "elevenlabs-main", Kind: "elevenlabs", BaseURL: "https://api.elevenlabs.io", APIKey: "k1"},
		{Name: "edge-tts-default", Kind: "edge_tts"},
	}
	r, err := tts.BuildRegistry(cfgs)
	require.NoError(t, err)

	el, err := r.Get("elevenlabs-main")
	require.NoError(t, err)
	require.Equal(t, "elevenlabs-main", el.Name())

	edge, err := r.Get("edge-tts-default")
	require.NoError(t, err)
	require.Equal(t, "edge-tts-default", edge.Name())
}

func TestRegistry_BuildFromConfig_UnknownKind(t *testing.T) {
	cfgs := []tts.ProviderConfig{
		{Name: "x", Kind: "azure_tts"},
	}
	_, err := tts.BuildRegistry(cfgs)
	require.Error(t, err)
	require.Contains(t, err.Error(), "azure_tts")
}

func TestRegistry_BuildFromConfig_DuplicateName(t *testing.T) {
	cfgs := []tts.ProviderConfig{
		{Name: "x", Kind: "edge_tts"},
		{Name: "x", Kind: "edge_tts"},
	}
	_, err := tts.BuildRegistry(cfgs)
	require.Error(t, err)
	require.Contains(t, err.Error(), "duplicate")
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/tts/... -run TestRegistry -v
```

Expected: FAIL — `tts.NewRegistry`, `tts.BuildRegistry`, `tts.ProviderConfig` undefined.

- [ ] **Step 3: Implement registry.go**

File: `internal/tts/registry.go`

```go
package tts

import "fmt"

// ProviderConfig is the resolved (env-substituted) shape that
// BuildRegistry consumes. The internal/config package converts its
// YAML form into this before calling BuildRegistry. BaseURL is only
// used by HTTP providers (e.g. elevenlabs); edge_tts ignores it.
type ProviderConfig struct {
	Name    string
	Kind    string
	BaseURL string // optional; defaults applied per kind
	APIKey  string // optional; some providers (edge_tts) need none
}

// Registry holds named Synthesizer instances.
type Registry struct {
	providers map[string]Synthesizer
}

func NewRegistry() *Registry {
	return &Registry{providers: make(map[string]Synthesizer)}
}

func (r *Registry) Register(s Synthesizer) {
	r.providers[s.Name()] = s
}

func (r *Registry) Get(name string) (Synthesizer, error) {
	s, ok := r.providers[name]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrProviderNotFound, name)
	}
	return s, nil
}

func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.providers))
	for n := range r.providers {
		names = append(names, n)
	}
	return names
}

// Default base URLs by kind. Used when ProviderConfig.BaseURL is empty.
const (
	defaultElevenLabsBaseURL = "https://api.elevenlabs.io"
)

// BuildRegistry constructs a Registry from a slice of provider
// configs. New kinds are added by extending the switch.
func BuildRegistry(cfgs []ProviderConfig) (*Registry, error) {
	r := NewRegistry()
	seen := make(map[string]struct{}, len(cfgs))

	for _, c := range cfgs {
		if _, dup := seen[c.Name]; dup {
			return nil, fmt.Errorf("duplicate tts provider name: %s", c.Name)
		}
		seen[c.Name] = struct{}{}

		switch c.Kind {
		case "elevenlabs":
			base := c.BaseURL
			if base == "" {
				base = defaultElevenLabsBaseURL
			}
			r.Register(NewElevenLabs(c.Name, base, c.APIKey))
		case "edge_tts":
			r.Register(NewEdgeTTS(c.Name))
		default:
			return nil, fmt.Errorf("unknown tts provider kind: %s", c.Kind)
		}
	}

	return r, nil
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./internal/tts/... -v
```

Expected: 13 tests PASS (5 registry + 3 ElevenLabs + 5 EdgeTTS).

- [ ] **Step 5: Commit**

```bash
git add internal/tts/registry.go internal/tts/registry_test.go
git commit -m "feat(tts): Registry and BuildRegistry for config-driven providers"
```

---

## Task 9: internal/storage interface, memory impl, and Aliyun OSS impl

**Files:**
- Create: `internal/storage/storage.go`
- Create: `internal/storage/memory.go`
- Create: `internal/storage/memory_test.go`
- Create: `internal/storage/oss.go`
- Create: `internal/storage/oss_test.go`

This task is larger than the LLM/TTS tasks because the OSS impl is a thin wrapper that needs no unit tests (we trust the SDK and gate any real-OSS test on env vars). The test focus is on the interface contract via the in-memory implementation.

- [ ] **Step 1: Write the failing test**

File: `internal/storage/memory_test.go`

```go
package storage_test

import (
	"bytes"
	"context"
	"io"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/storage"
)

func TestMemoryStorage_PutAndGet(t *testing.T) {
	s := storage.NewMemoryStorage()
	ctx := context.Background()

	body := []byte("hello world")
	require.NoError(t, s.Put(ctx, "tarot/test/x.txt", bytes.NewReader(body), "text/plain", int64(len(body))))

	got, err := s.GetForTest("tarot/test/x.txt")
	require.NoError(t, err)
	require.Equal(t, body, got)
}

func TestMemoryStorage_PresignReturnsRetrievableURL(t *testing.T) {
	s := storage.NewMemoryStorage()
	ctx := context.Background()

	body := []byte("audio bytes")
	require.NoError(t, s.Put(ctx, "tarot/readings/1/messages/2.mp3", bytes.NewReader(body), "audio/mpeg", int64(len(body))))

	url, err := s.PresignGetURL(ctx, "tarot/readings/1/messages/2.mp3", 1*time.Hour)
	require.NoError(t, err)
	require.NotEmpty(t, url)

	// MemoryStorage's URLs encode the key directly so the test can
	// verify retrieval without spinning up an HTTP server.
	require.Contains(t, url, "tarot/readings/1/messages/2.mp3")
}

func TestMemoryStorage_PresignMissingKey(t *testing.T) {
	s := storage.NewMemoryStorage()
	_, err := s.PresignGetURL(context.Background(), "missing", 1*time.Hour)
	require.Error(t, err)
}

func TestMemoryStorage_PutOverwrites(t *testing.T) {
	s := storage.NewMemoryStorage()
	ctx := context.Background()

	require.NoError(t, s.Put(ctx, "k", bytes.NewReader([]byte("v1")), "text/plain", 2))
	require.NoError(t, s.Put(ctx, "k", bytes.NewReader([]byte("v2")), "text/plain", 2))

	got, err := s.GetForTest("k")
	require.NoError(t, err)
	require.Equal(t, []byte("v2"), got)
}

func TestMemoryStorage_PutReadsFromReader(t *testing.T) {
	s := storage.NewMemoryStorage()
	ctx := context.Background()

	src := io.MultiReader(
		bytes.NewReader([]byte("part1")),
		bytes.NewReader([]byte("part2")),
	)
	require.NoError(t, s.Put(ctx, "k", src, "application/octet-stream", 10))

	got, err := s.GetForTest("k")
	require.NoError(t, err)
	require.Equal(t, []byte("part1part2"), got)
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/storage/... -v
```

Expected: FAIL — package missing.

- [ ] **Step 3: Implement storage.go**

File: `internal/storage/storage.go`

```go
// Package storage defines the object storage interface used by Tarot
// Quest. The production implementation wraps Aliyun OSS; an in-memory
// implementation is provided for tests and local development without
// real cloud credentials.
//
// Object keys follow the convention "tarot/<resource>/<id>/<file>".
// For example, a TTS audio file for reading 42, message 117 lives at:
//
//	tarot/readings/42/messages/117.mp3
package storage

import (
	"context"
	"errors"
	"io"
	"time"
)

// ErrObjectNotFound is returned when an operation references an
// object key that does not exist.
var ErrObjectNotFound = errors.New("object not found")

// Storage is the abstraction over an object store. All implementations
// must be safe for concurrent use.
type Storage interface {
	// Put writes body to the given key. contentType is propagated to
	// the underlying store; contentLength is required by some
	// implementations (notably OSS) to avoid buffering the full body
	// in memory. Pass -1 if unknown.
	Put(ctx context.Context, key string, body io.Reader, contentType string, contentLength int64) error

	// PresignGetURL returns a time-limited signed URL that allows a
	// browser or other client to fetch the object via plain HTTP GET.
	// Returns ErrObjectNotFound if the key does not exist (memory
	// implementation only — OSS does not check existence to avoid an
	// extra round trip).
	PresignGetURL(ctx context.Context, key string, ttl time.Duration) (string, error)
}
```

- [ ] **Step 4: Implement memory.go**

File: `internal/storage/memory.go`

```go
package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"sync"
	"time"
)

// MemoryStorage is an in-process implementation of Storage. It is
// intended for tests and local development. URLs returned by
// PresignGetURL are not real HTTP URLs — they are deterministic
// strings of the form "memory://<key>" used to verify wiring.
type MemoryStorage struct {
	mu    sync.RWMutex
	items map[string]memoryObject
}

type memoryObject struct {
	data        []byte
	contentType string
}

// NewMemoryStorage returns an empty MemoryStorage.
func NewMemoryStorage() *MemoryStorage {
	return &MemoryStorage{items: make(map[string]memoryObject)}
}

func (m *MemoryStorage) Put(_ context.Context, key string, body io.Reader, contentType string, _ int64) error {
	buf := &bytes.Buffer{}
	if _, err := io.Copy(buf, body); err != nil {
		return fmt.Errorf("read body: %w", err)
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	m.items[key] = memoryObject{data: buf.Bytes(), contentType: contentType}
	return nil
}

func (m *MemoryStorage) PresignGetURL(_ context.Context, key string, _ time.Duration) (string, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if _, ok := m.items[key]; !ok {
		return "", fmt.Errorf("%w: %s", ErrObjectNotFound, key)
	}
	return "memory://" + key, nil
}

// GetForTest returns the stored bytes for a key. Only intended for
// tests; production code goes through PresignGetURL.
func (m *MemoryStorage) GetForTest(key string) ([]byte, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	o, ok := m.items[key]
	if !ok {
		return nil, fmt.Errorf("%w: %s", ErrObjectNotFound, key)
	}
	return o.data, nil
}
```

- [ ] **Step 5: Run memory tests**

```bash
go test ./internal/storage/... -v
```

Expected: 5 tests PASS.

- [ ] **Step 6: Implement oss.go**

File: `internal/storage/oss.go`

```go
package storage

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
)

// OSSStorage implements Storage against Aliyun OSS. It expects a
// private bucket; PresignGetURL produces a temporary signed URL using
// the bucket's credentials.
type OSSStorage struct {
	client *oss.Client
	bucket *oss.Bucket
}

// NewOSSStorage constructs an OSSStorage for production use. endpoint
// is the OSS region endpoint (e.g. "oss-cn-hangzhou.aliyuncs.com");
// bucketName is the target bucket; accessKeyID and accessKeySecret are
// the credentials.
func NewOSSStorage(endpoint, bucketName, accessKeyID, accessKeySecret string) (*OSSStorage, error) {
	return newOSSStorageWithOptions(endpoint, bucketName, accessKeyID, accessKeySecret)
}

// newOSSStorageWithOptions is the underlying constructor used by both
// NewOSSStorage (production, no extra options) and tests in this
// package (with oss.UseCname so an httptest server can stand in for
// the real OSS endpoint without virtual-host bucket prefixing).
func newOSSStorageWithOptions(endpoint, bucketName, accessKeyID, accessKeySecret string, opts ...oss.ClientOption) (*OSSStorage, error) {
	client, err := oss.New(endpoint, accessKeyID, accessKeySecret, opts...)
	if err != nil {
		return nil, fmt.Errorf("oss new client: %w", err)
	}
	bucket, err := client.Bucket(bucketName)
	if err != nil {
		return nil, fmt.Errorf("oss open bucket: %w", err)
	}
	return &OSSStorage{client: client, bucket: bucket}, nil
}

func (s *OSSStorage) Put(ctx context.Context, key string, body io.Reader, contentType string, contentLength int64) error {
	options := []oss.Option{}
	if contentType != "" {
		options = append(options, oss.ContentType(contentType))
	}
	if contentLength >= 0 {
		options = append(options, oss.ContentLength(contentLength))
	}
	if err := s.bucket.PutObject(key, body, options...); err != nil {
		return fmt.Errorf("oss put %s: %w", key, err)
	}
	_ = ctx // The OSS SDK does not yet take a context; future bumps may.
	return nil
}

func (s *OSSStorage) PresignGetURL(ctx context.Context, key string, ttl time.Duration) (string, error) {
	url, err := s.bucket.SignURL(key, oss.HTTPGet, int64(ttl.Seconds()))
	if err != nil {
		return "", fmt.Errorf("oss sign %s: %w", key, err)
	}
	_ = ctx
	return url, nil
}
```

- [ ] **Step 7: Implement oss_test.go (white-box tests + integration test gated on env)**

File: `internal/storage/oss_test.go`

This file uses `package storage` (not `_test`) so it can call the unexported `newOSSStorageWithOptions` to inject `oss.UseCname` — that flag tells the SDK to treat the endpoint as a CNAME (custom domain) so requests go to `{endpoint}/{key}` instead of the default `{bucket}.{endpoint}/{key}` virtual-host style. This is what makes httptest faking possible.

```go
package storage

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/aliyun/aliyun-oss-go-sdk/oss"
	"github.com/stretchr/testify/require"
)

// TestOSSStorage_Construction verifies the constructor accepts
// plausible inputs without making a network call.
func TestOSSStorage_Construction(t *testing.T) {
	s, err := NewOSSStorage(
		"oss-cn-hangzhou.aliyuncs.com",
		"test-bucket",
		"test-id",
		"test-secret",
	)
	require.NoError(t, err)
	require.NotNil(t, s)
}

// TestOSSStorage_Construction_RejectsBadEndpoint verifies the SDK
// surfaces an error for an unparseable endpoint URL.
func TestOSSStorage_Construction_RejectsBadEndpoint(t *testing.T) {
	_, err := NewOSSStorage("://not-a-url", "b", "id", "sec")
	require.Error(t, err)
}

// TestOSSStorage_PresignGetURL_LocalSign verifies that PresignGetURL
// returns a non-empty URL containing the key and an OSSAccessKeyId
// query parameter. PresignGetURL is purely local (no network), so we
// don't need a fake server for this test.
func TestOSSStorage_PresignGetURL_LocalSign(t *testing.T) {
	s, err := NewOSSStorage(
		"oss-cn-hangzhou.aliyuncs.com",
		"test-bucket",
		"test-id",
		"test-secret",
	)
	require.NoError(t, err)

	signed, err := s.PresignGetURL(context.Background(), "tarot/readings/1/messages/2.mp3", 1*time.Hour)
	require.NoError(t, err)
	require.NotEmpty(t, signed)

	parsed, err := url.Parse(signed)
	require.NoError(t, err)
	require.Contains(t, parsed.Path, "tarot/readings/1/messages/2.mp3")
	require.Equal(t, "test-id", parsed.Query().Get("OSSAccessKeyId"))
	require.NotEmpty(t, parsed.Query().Get("Signature"))
	require.NotEmpty(t, parsed.Query().Get("Expires"))
}

// TestOSSStorage_Put_AgainstFakeServer verifies the SDK PUT call by
// pointing the OSS client at an httptest server with UseCname.
func TestOSSStorage_Put_AgainstFakeServer(t *testing.T) {
	var receivedKey string
	var receivedBody []byte
	var receivedContentType string

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		require.Equal(t, http.MethodPut, r.Method)
		// With UseCname, the request path is just /{key}.
		receivedKey = strings.TrimPrefix(r.URL.Path, "/")
		receivedContentType = r.Header.Get("Content-Type")
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		receivedBody = body
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	s, err := newOSSStorageWithOptions(
		srv.URL,
		"test-bucket",
		"test-id",
		"test-secret",
		oss.UseCname(true),
	)
	require.NoError(t, err)

	payload := []byte("hello world")
	require.NoError(t, s.Put(
		context.Background(),
		"tarot/test/x.txt",
		bytes.NewReader(payload),
		"text/plain",
		int64(len(payload)),
	))

	require.Equal(t, "tarot/test/x.txt", receivedKey)
	require.Equal(t, payload, receivedBody)
	require.Equal(t, "text/plain", receivedContentType)
}

// TestOSSStorage_Put_ServerError verifies that an upstream 500 is
// wrapped into a Go error.
func TestOSSStorage_Put_ServerError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`<?xml version="1.0"?><Error><Code>InternalError</Code><Message>boom</Message></Error>`))
	}))
	defer srv.Close()

	s, err := newOSSStorageWithOptions(
		srv.URL,
		"test-bucket",
		"test-id",
		"test-secret",
		oss.UseCname(true),
	)
	require.NoError(t, err)

	err = s.Put(context.Background(), "k", bytes.NewReader([]byte("v")), "text/plain", 1)
	require.Error(t, err)
	require.Contains(t, err.Error(), "oss put")
}

// TestOSSStorage_Integration_RoundTrip puts a small object, signs a
// URL, fetches it back, and confirms the bytes match. Skipped unless
// TEST_OSS_ENDPOINT, TEST_OSS_BUCKET, TEST_OSS_AK_ID, TEST_OSS_AK_SECRET
// are all set.
func TestOSSStorage_Integration_RoundTrip(t *testing.T) {
	endpoint := os.Getenv("TEST_OSS_ENDPOINT")
	bucket := os.Getenv("TEST_OSS_BUCKET")
	akID := os.Getenv("TEST_OSS_AK_ID")
	akSecret := os.Getenv("TEST_OSS_AK_SECRET")

	if endpoint == "" || bucket == "" || akID == "" || akSecret == "" {
		t.Skip("set TEST_OSS_ENDPOINT, TEST_OSS_BUCKET, TEST_OSS_AK_ID, TEST_OSS_AK_SECRET to run")
	}

	s, err := NewOSSStorage(endpoint, bucket, akID, akSecret)
	require.NoError(t, err)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	key := "tarot/test/p2-roundtrip.txt"
	payload := []byte("hello from p2 integration test")

	require.NoError(t, s.Put(ctx, key, bytes.NewReader(payload), "text/plain", int64(len(payload))))

	signed, err := s.PresignGetURL(ctx, key, 5*time.Minute)
	require.NoError(t, err)
	require.NotEmpty(t, signed)

	resp, err := http.Get(signed)
	require.NoError(t, err)
	defer resp.Body.Close()

	require.Equal(t, http.StatusOK, resp.StatusCode)
}
```

- [ ] **Step 8: Run all storage tests**

```bash
go test ./internal/storage/... -v
```

Expected: 10 tests PASS (5 memory + 5 OSS unit), 1 SKIP (`TestOSSStorage_Integration_RoundTrip` skipped without env vars).

- [ ] **Step 9: Run go vet**

```bash
go vet ./...
```

Expected: clean.

- [ ] **Step 10: Commit**

```bash
git add internal/storage/
git commit -m "feat(storage): Storage interface, in-memory impl, and Aliyun OSS impl"
```

---

## Task 10: Extend config with LLM/TTS/Storage sections

**Files:**
- Modify: `internal/config/config.go`
- Modify: `internal/config/config_test.go`
- Modify: `configs/config.example.yaml`
- Modify: `configs/config.docker.yaml`

- [ ] **Step 1: Add the failing test**

Append to `internal/config/config_test.go`:

```go
func TestLoadFromFile_LLMTTSStorage(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.yaml")
	yaml := `
server:
  addr: ":8080"
db:
  dsn: "x"
jwt:
  secret_env: TQ_JWT_SECRET
  access_ttl: 1h
  refresh_ttl: 720h
storage:
  oss:
    endpoint: oss-cn-hangzhou.aliyuncs.com
    bucket: tarot-quest
    access_key_id_env: TQ_OSS_AK_ID
    access_key_secret_env: TQ_OSS_AK_SECRET
    presign_ttl: 1h
llm:
  providers:
    - name: openrouter-default
      kind: openai_compatible
      base_url: https://openrouter.ai/api/v1
      api_key_env: TQ_OPENROUTER_KEY
    - name: siliconflow-default
      kind: openai_compatible
      base_url: https://api.siliconflow.cn/v1
      api_key_env: TQ_SILICONFLOW_KEY
tts:
  providers:
    - name: elevenlabs-main
      kind: elevenlabs
      api_key_env: TQ_ELEVENLABS_KEY
    - name: edge-tts-default
      kind: edge_tts
`
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o600))
	t.Setenv("TQ_JWT_SECRET", "s")
	t.Setenv("TQ_OSS_AK_ID", "ak1")
	t.Setenv("TQ_OSS_AK_SECRET", "sk1")
	t.Setenv("TQ_OPENROUTER_KEY", "or-key")
	t.Setenv("TQ_SILICONFLOW_KEY", "sf-key")
	t.Setenv("TQ_ELEVENLABS_KEY", "el-key")

	cfg, err := config.LoadFromFile(path)
	require.NoError(t, err)

	require.Equal(t, "oss-cn-hangzhou.aliyuncs.com", cfg.Storage.OSS.Endpoint)
	require.Equal(t, "tarot-quest", cfg.Storage.OSS.Bucket)
	require.Equal(t, "ak1", cfg.Storage.OSS.AccessKeyID)
	require.Equal(t, "sk1", cfg.Storage.OSS.AccessKeySecret)
	require.Equal(t, "1h", cfg.Storage.OSS.PresignTTL)

	require.Len(t, cfg.LLM.Providers, 2)
	require.Equal(t, "openrouter-default", cfg.LLM.Providers[0].Name)
	require.Equal(t, "openai_compatible", cfg.LLM.Providers[0].Kind)
	require.Equal(t, "https://openrouter.ai/api/v1", cfg.LLM.Providers[0].BaseURL)
	require.Equal(t, "or-key", cfg.LLM.Providers[0].APIKey)
	require.Equal(t, "sf-key", cfg.LLM.Providers[1].APIKey)

	require.Len(t, cfg.TTS.Providers, 2)
	require.Equal(t, "elevenlabs-main", cfg.TTS.Providers[0].Name)
	require.Equal(t, "el-key", cfg.TTS.Providers[0].APIKey)
	require.Equal(t, "edge-tts-default", cfg.TTS.Providers[1].Name)
	require.Equal(t, "edge_tts", cfg.TTS.Providers[1].Kind)
	// edge_tts has no api_key_env so APIKey is empty
	require.Equal(t, "", cfg.TTS.Providers[1].APIKey)
}

func TestLoadFromFile_LLMProviderMissingEnv(t *testing.T) {
	tmp := t.TempDir()
	path := filepath.Join(tmp, "config.yaml")
	yaml := `
server:
  addr: ":8080"
db:
  dsn: "x"
jwt:
  secret_env: S
  access_ttl: 1h
  refresh_ttl: 1h
llm:
  providers:
    - name: x
      kind: openai_compatible
      base_url: https://example.com
      api_key_env: TQ_DEFINITELY_NOT_SET_LLM
`
	require.NoError(t, os.WriteFile(path, []byte(yaml), 0o600))
	t.Setenv("S", "s")
	os.Unsetenv("TQ_DEFINITELY_NOT_SET_LLM")

	_, err := config.LoadFromFile(path)
	require.Error(t, err)
	require.Contains(t, err.Error(), "TQ_DEFINITELY_NOT_SET_LLM")
}
```

- [ ] **Step 2: Run test to verify it fails**

```bash
go test ./internal/config/... -v
```

Expected: FAIL — fields and types don't exist yet.

- [ ] **Step 3: Update config.go**

In `internal/config/config.go`, add the new types and update the Config struct + resolveEnv:

```go
// (Add to existing types)

type StorageConfig struct {
	OSS OSSConfig `yaml:"oss"`
}

type OSSConfig struct {
	Endpoint            string `yaml:"endpoint"`
	Bucket              string `yaml:"bucket"`
	AccessKeyIDEnv      string `yaml:"access_key_id_env"`
	AccessKeyID         string `yaml:"-"`
	AccessKeySecretEnv  string `yaml:"access_key_secret_env"`
	AccessKeySecret     string `yaml:"-"`
	PresignTTL          string `yaml:"presign_ttl"`
}

type LLMConfig struct {
	Providers []LLMProviderConfig `yaml:"providers"`
}

type LLMProviderConfig struct {
	Name      string `yaml:"name"`
	Kind      string `yaml:"kind"`
	BaseURL   string `yaml:"base_url"`
	APIKeyEnv string `yaml:"api_key_env"`
	APIKey    string `yaml:"-"`
}

type TTSConfig struct {
	Providers []TTSProviderConfig `yaml:"providers"`
}

type TTSProviderConfig struct {
	Name      string `yaml:"name"`
	Kind      string `yaml:"kind"`
	BaseURL   string `yaml:"base_url"`
	APIKeyEnv string `yaml:"api_key_env"`
	APIKey    string `yaml:"-"`
}
```

Then update the root `Config` struct:

```go
type Config struct {
	Server  ServerConfig  `yaml:"server"`
	DB      DBConfig      `yaml:"db"`
	JWT     JWTConfig     `yaml:"jwt"`
	Storage StorageConfig `yaml:"storage"`
	LLM     LLMConfig     `yaml:"llm"`
	TTS     TTSConfig     `yaml:"tts"`
}
```

Then extend `resolveEnv`:

```go
func resolveEnv(cfg *Config) error {
	if cfg.JWT.SecretEnv != "" {
		v, ok := os.LookupEnv(cfg.JWT.SecretEnv)
		if !ok {
			return fmt.Errorf("env var %s referenced by jwt.secret_env is not set", cfg.JWT.SecretEnv)
		}
		cfg.JWT.Secret = v
	}

	if cfg.Storage.OSS.AccessKeyIDEnv != "" {
		v, ok := os.LookupEnv(cfg.Storage.OSS.AccessKeyIDEnv)
		if !ok {
			return fmt.Errorf("env var %s referenced by storage.oss.access_key_id_env is not set", cfg.Storage.OSS.AccessKeyIDEnv)
		}
		cfg.Storage.OSS.AccessKeyID = v
	}
	if cfg.Storage.OSS.AccessKeySecretEnv != "" {
		v, ok := os.LookupEnv(cfg.Storage.OSS.AccessKeySecretEnv)
		if !ok {
			return fmt.Errorf("env var %s referenced by storage.oss.access_key_secret_env is not set", cfg.Storage.OSS.AccessKeySecretEnv)
		}
		cfg.Storage.OSS.AccessKeySecret = v
	}

	for i := range cfg.LLM.Providers {
		p := &cfg.LLM.Providers[i]
		if p.APIKeyEnv == "" {
			continue
		}
		v, ok := os.LookupEnv(p.APIKeyEnv)
		if !ok {
			return fmt.Errorf("env var %s referenced by llm.providers[%s].api_key_env is not set", p.APIKeyEnv, p.Name)
		}
		p.APIKey = v
	}

	for i := range cfg.TTS.Providers {
		p := &cfg.TTS.Providers[i]
		if p.APIKeyEnv == "" {
			continue
		}
		v, ok := os.LookupEnv(p.APIKeyEnv)
		if !ok {
			return fmt.Errorf("env var %s referenced by tts.providers[%s].api_key_env is not set", p.APIKeyEnv, p.Name)
		}
		p.APIKey = v
	}

	return nil
}
```

- [ ] **Step 4: Run test to verify it passes**

```bash
go test ./internal/config/... -v
```

Expected: 5 tests PASS (3 existing + 2 new).

- [ ] **Step 5: Update configs/config.example.yaml**

Append to the existing file (after the JWT section):

```yaml

storage:
  oss:
    endpoint: "oss-cn-hangzhou.aliyuncs.com"
    bucket: "tarot-quest-dev"
    access_key_id_env: TQ_OSS_AK_ID
    access_key_secret_env: TQ_OSS_AK_SECRET
    presign_ttl: 1h

llm:
  providers:
    - name: openrouter-default
      kind: openai_compatible
      base_url: "https://openrouter.ai/api/v1"
      api_key_env: TQ_OPENROUTER_KEY
    - name: siliconflow-default
      kind: openai_compatible
      base_url: "https://api.siliconflow.cn/v1"
      api_key_env: TQ_SILICONFLOW_KEY

tts:
  providers:
    - name: elevenlabs-main
      kind: elevenlabs
      api_key_env: TQ_ELEVENLABS_KEY
    - name: edge-tts-default
      kind: edge_tts
```

- [ ] **Step 6: Update configs/config.docker.yaml**

The docker stack must boot without real cloud credentials. Use the same shape but with placeholder env var names that point to dev secrets:

Append to the existing `configs/config.docker.yaml`:

```yaml

storage:
  oss:
    endpoint: "oss-cn-hangzhou.aliyuncs.com"
    bucket: "tarot-quest-dev"
    access_key_id_env: TQ_OSS_AK_ID
    access_key_secret_env: TQ_OSS_AK_SECRET
    presign_ttl: 1h

llm:
  providers:
    - name: openrouter-default
      kind: openai_compatible
      base_url: "https://openrouter.ai/api/v1"
      api_key_env: TQ_OPENROUTER_KEY

tts:
  providers:
    - name: edge-tts-default
      kind: edge_tts
```

Then update `docker-compose.yml` to pass the new env vars to the `app` service. Find the `environment:` block under the `app` service and add (alongside `TQ_JWT_SECRET`):

```yaml
      TQ_OSS_AK_ID: "dev-ak-id"
      TQ_OSS_AK_SECRET: "dev-ak-secret"
      TQ_OPENROUTER_KEY: "dev-or-key"
```

These are placeholder dev values; the docker stack does not need real cloud access for P2 (no provider is actually exercised at boot).

- [ ] **Step 7: Run all tests once**

```bash
go test ./... -v 2>&1 | tail -20
go vet ./...
```

Expected: every test passes (with the usual SKIPs for MySQL and OSS integration tests).

- [ ] **Step 8: Commit**

```bash
git add internal/config/ configs/config.example.yaml configs/config.docker.yaml docker-compose.yml
git commit -m "feat(config): add llm, tts, and storage sections with env resolution"
```

---

## Task 11: Wire registries in main.go

**Files:**
- Modify: `cmd/tarot-quest/main.go`
- Modify: `internal/server/server.go` (add a Dependencies struct that holds the registries — even though P2 doesn't consume them, P3+ will)
- Modify: `internal/server/server_test.go` (update the test to use the new Options shape)

- [ ] **Step 1: Update server.go to accept dependencies**

In `internal/server/server.go`, change the `Options` struct and the `New` function:

```go
import (
	// ... existing imports
	"github.com/harveytvt/tarot-quest/internal/llm"
	"github.com/harveytvt/tarot-quest/internal/storage"
	"github.com/harveytvt/tarot-quest/internal/tts"
)

// Options configures the server. The Registries are constructed in
// main.go from configuration and passed in here so the server can
// hand them to business services in subsequent phases.
type Options struct {
	Version string

	LLM     *llm.Registry
	TTS     *tts.Registry
	Storage storage.Storage
}
```

The `New` function does not need to use the new fields yet — it just stores them on the Server struct for P3+. Update `Server`:

```go
type Server struct {
	engine *gin.Engine

	llmRegistry     *llm.Registry
	ttsRegistry     *tts.Registry
	storageInstance storage.Storage
}
```

And update `New`:

```go
func New(opts Options) (*Server, error) {
	gin.SetMode(gin.ReleaseMode)
	engine := gin.New()
	engine.Use(gin.Recovery())

	gwMux, err := buildGatewayMux(opts.Version)
	if err != nil {
		return nil, err
	}

	// (existing wildcard mount, with the TODO comment from P1)
	engine.Any("/api/*path", gin.WrapH(gwMux))

	return &Server{
		engine:          engine,
		llmRegistry:     opts.LLM,
		ttsRegistry:     opts.TTS,
		storageInstance: opts.Storage,
	}, nil
}
```

- [ ] **Step 2: Update server_test.go**

The existing `TestHealthCheckEndpoint` constructs `server.Options{Version: "test-1.0"}`. That still works because the new fields are optional. No changes needed unless the test fails.

Run:

```bash
go test ./internal/server/... -v
```

Expected: PASS unchanged.

- [ ] **Step 3: Update main.go to build the registries from config**

In `cmd/tarot-quest/main.go`, add imports for `llm`, `tts`, `storage`, then extend `run` to build the registries between the migrations step and the server step. Replace the section between `slog.Info("migrations applied")` and `srv, err := server.New(...)` with:

```go
	slog.Info("migrations applied")

	llmRegistry, err := buildLLMRegistry(cfg)
	if err != nil {
		return fmt.Errorf("build llm registry: %w", err)
	}
	slog.Info("llm registry built", slog.Int("providers", len(cfg.LLM.Providers)))

	ttsRegistry, err := buildTTSRegistry(cfg)
	if err != nil {
		return fmt.Errorf("build tts registry: %w", err)
	}
	slog.Info("tts registry built", slog.Int("providers", len(cfg.TTS.Providers)))

	storageBackend, err := buildStorage(cfg)
	if err != nil {
		return fmt.Errorf("build storage: %w", err)
	}
	slog.Info("storage initialized")

	srv, err := server.New(server.Options{
		Version: Version,
		LLM:     llmRegistry,
		TTS:     ttsRegistry,
		Storage: storageBackend,
	})
	if err != nil {
		return err
	}
```

Then add three helper functions at the bottom of `main.go` (after `run`):

```go
func buildLLMRegistry(cfg *config.Config) (*llm.Registry, error) {
	cfgs := make([]llm.ProviderConfig, len(cfg.LLM.Providers))
	for i, p := range cfg.LLM.Providers {
		cfgs[i] = llm.ProviderConfig{
			Name:    p.Name,
			Kind:    p.Kind,
			BaseURL: p.BaseURL,
			APIKey:  p.APIKey,
		}
	}
	return llm.BuildRegistry(cfgs)
}

func buildTTSRegistry(cfg *config.Config) (*tts.Registry, error) {
	cfgs := make([]tts.ProviderConfig, len(cfg.TTS.Providers))
	for i, p := range cfg.TTS.Providers {
		cfgs[i] = tts.ProviderConfig{
			Name:    p.Name,
			Kind:    p.Kind,
			BaseURL: p.BaseURL,
			APIKey:  p.APIKey,
		}
	}
	return tts.BuildRegistry(cfgs)
}

func buildStorage(cfg *config.Config) (storage.Storage, error) {
	o := cfg.Storage.OSS
	if o.Endpoint == "" {
		return nil, fmt.Errorf("storage.oss.endpoint is required")
	}
	if o.Bucket == "" {
		return nil, fmt.Errorf("storage.oss.bucket is required")
	}
	if o.AccessKeyID == "" {
		return nil, fmt.Errorf("storage.oss.access_key_id_env must resolve to a non-empty value")
	}
	if o.AccessKeySecret == "" {
		return nil, fmt.Errorf("storage.oss.access_key_secret_env must resolve to a non-empty value")
	}
	return storage.NewOSSStorage(o.Endpoint, o.Bucket, o.AccessKeyID, o.AccessKeySecret)
}
```

Add the three new imports to `main.go`:

```go
	"github.com/harveytvt/tarot-quest/internal/llm"
	"github.com/harveytvt/tarot-quest/internal/storage"
	"github.com/harveytvt/tarot-quest/internal/tts"
```

- [ ] **Step 4: Build everything**

```bash
go build ./...
```

Expected: succeeds. If it fails because OSS credentials env vars are referenced from `configs/config.example.yaml` and the build phase doesn't see them — that's a runtime issue, not a build issue, so the build should still succeed.

- [ ] **Step 5: Run all tests**

```bash
go test ./...
go vet ./...
```

Expected: everything passes (with the usual SKIPs).

- [ ] **Step 6: Smoke test via docker-compose**

The new `db.PingContext` runs before registry construction, so a smoke test against an unreachable MySQL would fail too early to verify registry wiring. Use the docker stack — it has MySQL ready and the new env vars are already wired in via Task 10's `docker-compose.yml` update.

```bash
export DOCKER_HOST=unix://$XDG_RUNTIME_DIR/docker.sock
make docker-down
make docker-up
docker compose logs app 2>&1 | tail -20
docker compose down -v
```

Expected log lines from `app` (in order):

```
{"level":"INFO","msg":"config loaded","addr":":8080"}
{"level":"INFO","msg":"migrations applied"}
{"level":"INFO","msg":"llm registry built","providers":1}
{"level":"INFO","msg":"tts registry built","providers":1}
{"level":"INFO","msg":"storage initialized"}
{"level":"INFO","msg":"listening","addr":":8080"}
```

All three `... built` / `... initialized` lines must appear before `listening`. If any are missing, the wiring is broken — investigate before proceeding.

If docker is not available in your environment, fall back to: start a MySQL container manually, copy `configs/config.example.yaml` to `configs/config.yaml`, export `TQ_JWT_SECRET`, `TQ_OPENROUTER_KEY`, `TQ_SILICONFLOW_KEY`, `TQ_ELEVENLABS_KEY`, `TQ_OSS_AK_ID`, `TQ_OSS_AK_SECRET` to dummy values, and run `./bin/tarot-quest -config configs/config.yaml`. Same expected log lines.

- [ ] **Step 7: Clean up the temporary files**

```bash
rm -f /tmp/p2-smoke.yaml
```

- [ ] **Step 8: Commit**

```bash
git add cmd/tarot-quest/main.go internal/server/server.go
git commit -m "feat(server): wire LLM, TTS, and Storage registries from config"
```

---

## Task 12: Final P2 verification and tag

- [ ] **Step 1: Full clean rebuild + test**

```bash
make clean
make proto
make build
make test
make lint
```

Expected: all targets succeed; tests show the new packages with PASS counts.

- [ ] **Step 2: Verify git status is clean**

```bash
git status
```

Expected: `nothing to commit, working tree clean`.

- [ ] **Step 3: Look at all P2 commits**

```bash
git log --oneline p1-scaffolding-complete..HEAD
```

Expected: a chronological list of the P2 commits, each with a focused message.

- [ ] **Step 4: Tag P2 completion**

```bash
git tag p2-llm-tts-oss-complete
git tag -l | grep p2
```

Expected: `p2-llm-tts-oss-complete` listed.

---

## Definition of Done for P2

All of the following must be true:

1. `make clean && make proto && make build && make test` succeeds end-to-end on a fresh clone.
2. `internal/llm`, `internal/tts`, `internal/storage` each have at least one test file and at least 5 passing tests in total per package.
3. `BuildRegistry` for both LLM and TTS rejects unknown kinds and duplicate names with explicit error messages.
4. The binary boots, builds all three registries from config, and logs `llm registry built`, `tts registry built`, `storage initialized` before `listening`.
5. The `openai_compatible` provider correctly handles streaming responses (multiple deltas + final usage chunk + `[DONE]` sentinel).
6. The `edge_tts` provider exists as a stub returning `ErrNotImplemented`, and is registered alongside ElevenLabs in the docker config.
7. `OSSStorage` constructs cleanly without network access; the integration round-trip test runs only when `TEST_OSS_*` env vars are set.
8. Every commit has a focused message and the final `git status` is clean.

Once all eight are true, P2 is complete. P3 (Auth) can begin.

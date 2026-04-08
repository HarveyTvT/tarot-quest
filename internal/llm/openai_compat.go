package llm

import (
	"bufio"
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
	go p.consumeStream(ctx, resp.Body, out)
	return out, nil
}

// consumeStream reads SSE lines from body, parses each `data:` payload
// as a JSON chunk, and forwards them to out. Closes out when done.
// Body is closed by this goroutine.
func (p *OpenAICompat) consumeStream(ctx context.Context, body io.ReadCloser, out chan<- ChatChunk) {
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
			select {
			case out <- ChatChunk{Err: fmt.Errorf("parse stream chunk: %w", err)}:
			case <-ctx.Done():
			}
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
		select {
		case out <- chunk:
		case <-ctx.Done():
			return
		}
	}

	if err := scanner.Err(); err != nil {
		select {
		case out <- ChatChunk{Err: fmt.Errorf("scan stream: %w", err)}:
		case <-ctx.Done():
		}
	}
}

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

func TestOpenAICompat_ChatStream_MidStreamMalformedJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		flusher, ok := w.(http.Flusher)
		require.True(t, ok)

		write := func(s string) {
			_, _ = w.Write([]byte(s))
			flusher.Flush()
		}

		// One valid delta then a malformed JSON payload. The producer
		// must surface the parse error via a chunk.Err and stop.
		write("data: {\"choices\":[{\"index\":0,\"delta\":{\"content\":\"hello\"}}]}\n\n")
		write("data: {not-valid-json\n\n")
	}))
	defer srv.Close()

	p := llm.NewOpenAICompat("test", srv.URL, "k")
	ch, err := p.ChatStream(context.Background(), llm.ChatRequest{
		Model:    "m",
		Messages: []llm.Message{{Role: llm.RoleUser, Content: "hi"}},
	})
	require.NoError(t, err)

	var sawDelta bool
	var sawErr bool
	for chunk := range ch {
		if chunk.Err != nil {
			sawErr = true
			require.Contains(t, chunk.Err.Error(), "parse stream chunk")
			continue
		}
		if chunk.Delta == "hello" {
			sawDelta = true
		}
	}

	require.True(t, sawDelta, "expected the valid delta to arrive before the error")
	require.True(t, sawErr, "expected an error chunk for the malformed payload")
}

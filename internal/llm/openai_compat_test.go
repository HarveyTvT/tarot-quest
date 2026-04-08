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

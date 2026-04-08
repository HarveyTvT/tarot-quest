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

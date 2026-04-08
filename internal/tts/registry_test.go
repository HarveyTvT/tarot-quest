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

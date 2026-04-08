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

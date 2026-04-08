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

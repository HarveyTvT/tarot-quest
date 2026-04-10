package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/db"
	"github.com/harveytvt/tarot-quest/internal/deck"
	"github.com/harveytvt/tarot-quest/internal/llm"
	"github.com/harveytvt/tarot-quest/internal/persona"
	"github.com/harveytvt/tarot-quest/internal/reading"
	"github.com/harveytvt/tarot-quest/internal/server"
	"github.com/harveytvt/tarot-quest/internal/sms"
	"github.com/harveytvt/tarot-quest/internal/storage"
	"github.com/harveytvt/tarot-quest/internal/tts"
	"github.com/harveytvt/tarot-quest/internal/wechat"
)

func setupP5Server(t *testing.T) *httptest.Server {
	t.Helper()
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN not set")
	}
	bunDB, err := db.New(dsn)
	require.NoError(t, err)
	t.Cleanup(func() { bunDB.Close() })
	require.NoError(t, db.RunMigrations(t.Context(), bunDB))

	jwtMgr := auth.NewJWTManager("integration-test-secret-32bytes!", 1*time.Hour)
	authSvc := auth.NewService(
		auth.NewRepo(bunDB), jwtMgr,
		sms.NewMockProvider(), wechat.NewMockProvider(),
		30*24*time.Hour,
	)
	llmReg := llm.NewRegistry()
	ttsReg := tts.NewRegistry()
	stor := storage.NewMemoryStorage()
	personaRepo := persona.NewRepo(bunDB)
	deckRepo := deck.NewRepo(bunDB)
	readingRepo := reading.NewRepo(bunDB)
	readingSvc := reading.NewService(readingRepo, personaRepo, deckRepo, llmReg, ttsReg, stor)

	srv, err := server.New(server.Options{
		Version:     "test",
		Auth:        authSvc,
		JWTManager:  jwtMgr,
		PersonaRepo: personaRepo,
		DeckRepo:    deckRepo,
		LLM:         llmReg,
		TTS:         ttsReg,
		Storage:     stor,
		ReadingSvc:  readingSvc,
	})
	require.NoError(t, err)
	return httptest.NewServer(srv.Handler())
}

// TestP5_CreateReading_Anonymous creates a published persona via admin API,
// then submits a reading as an anonymous session and asserts that the response
// includes a reading_id and the expected number of drawn cards.
func TestP5_CreateReading_Anonymous(t *testing.T) {
	ts := setupP5Server(t)
	defer ts.Close()

	token := adminToken(t)

	// 1. Create a free-tier persona.
	slug := fmt.Sprintf("p5-anon-persona-%d", time.Now().UnixNano())
	resp := postJSONWithAuth(t, ts, "/api/v1/admin/personas", token, map[string]any{
		"slug":              slug,
		"name":              "P5 Anon Persona",
		"tier":              "free",
		"system_prompt":     "You are a test tarot reader.",
		"llm_provider_name": "test",
		"llm_model":         "test",
		"tts_provider_name": "test",
		"tts_voice_id":      "test",
		"default_deck_id":   1,
	})
	require.Equal(t, 200, resp.StatusCode)

	var created struct {
		Id int64 `json:"id"`
	}
	readJSON(t, resp, &created)
	require.NotZero(t, created.Id)

	// Cleanup persona after test.
	defer func() {
		req, _ := http.NewRequest("DELETE", ts.URL+"/api/v1/admin/personas/"+itoa(created.Id), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		http.DefaultClient.Do(req) //nolint:errcheck
	}()

	// 2. Publish the persona.
	resp = postJSONWithAuth(t, ts, "/api/v1/admin/personas/"+itoa(created.Id)+"/publish", token, map[string]any{"published": true})
	require.Equal(t, 200, resp.StatusCode)
	resp.Body.Close()

	// 3. Submit a reading as anonymous (spread ID 1 = single-card, free tier).
	anonSession := "test-anon-session-p5"
	body, _ := json.Marshal(map[string]any{
		"persona_id": created.Id,
		"spread_id":  1,
		"question":   "What does my future hold?",
	})
	req, err := http.NewRequest("POST", ts.URL+"/api/v1/readings", bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Anon-Session", anonSession)

	resp2, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, 200, resp2.StatusCode)

	var readingResp struct {
		ReadingId int64 `json:"readingId"`
		Cards     []struct {
			PositionIndex int  `json:"positionIndex"`
			Reversed      bool `json:"reversed"`
			Card          struct {
				Name string `json:"name"`
			} `json:"card"`
		} `json:"cards"`
	}
	readJSON(t, resp2, &readingResp)
	require.NotZero(t, readingResp.ReadingId)
	// Single-card spread has 1 card.
	require.Len(t, readingResp.Cards, 1)
}

// TestP5_ListMyReadings_RequiresAuth verifies that GET /api/v1/readings
// returns 401 when no authorization token is provided.
func TestP5_ListMyReadings_RequiresAuth(t *testing.T) {
	ts := setupP5Server(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/readings")
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, 401, resp.StatusCode)
}

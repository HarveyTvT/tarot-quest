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
	"github.com/harveytvt/tarot-quest/internal/server"
	"github.com/harveytvt/tarot-quest/internal/sms"
	"github.com/harveytvt/tarot-quest/internal/tts"
	"github.com/harveytvt/tarot-quest/internal/wechat"
)

func setupP4Server(t *testing.T) *httptest.Server {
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

	srv, err := server.New(server.Options{
		Version:     "test",
		Auth:        authSvc,
		JWTManager:  jwtMgr,
		PersonaRepo: persona.NewRepo(bunDB),
		DeckRepo:    deck.NewRepo(bunDB),
		LLM:         llmReg,
		TTS:         ttsReg,
	})
	require.NoError(t, err)
	return httptest.NewServer(srv.Handler())
}

func adminToken(t *testing.T) string {
	t.Helper()
	jm := auth.NewJWTManager("integration-test-secret-32bytes!", 1*time.Hour)
	tok, err := jm.GenerateAccessToken(1, "admin", "paid")
	require.NoError(t, err)
	return tok
}

func postJSONWithAuth(t *testing.T, ts *httptest.Server, path, token string, body any) *http.Response {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest("POST", ts.URL+path, bytes.NewReader(b))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+token)
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	return resp
}

func itoa(n int64) string {
	return fmt.Sprintf("%d", n)
}

func TestP4_ListDecks(t *testing.T) {
	ts := setupP4Server(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/decks")
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	var body struct {
		Decks []struct {
			Slug      string `json:"slug"`
			IsDefault bool   `json:"isDefault"`
		} `json:"decks"`
	}
	readJSON(t, resp, &body)
	require.True(t, len(body.Decks) >= 1)
}

func TestP4_GetDeckWithCards(t *testing.T) {
	ts := setupP4Server(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/decks/rider-waite-smith")
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	var body struct {
		Cards []json.RawMessage `json:"cards"`
	}
	readJSON(t, resp, &body)
	require.Equal(t, 78, len(body.Cards))
}

func TestP4_ListSpreads(t *testing.T) {
	ts := setupP4Server(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/spreads")
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	var body struct {
		Spreads []struct {
			Slug string `json:"slug"`
		} `json:"spreads"`
	}
	readJSON(t, resp, &body)
	require.Equal(t, 5, len(body.Spreads))
}

func TestP4_ListPersonasEmpty(t *testing.T) {
	ts := setupP4Server(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/personas")
	require.NoError(t, err)
	require.Equal(t, 200, resp.StatusCode)

	var body struct {
		Personas []struct {
			Slug string `json:"slug"`
		} `json:"personas"`
	}
	readJSON(t, resp, &body)
	// No published personas seeded by default.
	require.NotNil(t, body.Personas)
}

func TestP4_AdminPersonaCRUD(t *testing.T) {
	ts := setupP4Server(t)
	defer ts.Close()
	token := adminToken(t)

	// 1. Create persona via admin API.
	resp := postJSONWithAuth(t, ts, "/api/v1/admin/personas", token, map[string]any{
		"slug":              "test-p4-persona",
		"name":              "P4 Test Persona",
		"tier":              "free",
		"system_prompt":     "You are a test.",
		"llm_provider_name": "test",
		"llm_model":         "test",
		"tts_provider_name": "test",
		"tts_voice_id":      "test",
		"default_deck_id":   1,
	})
	require.Equal(t, 200, resp.StatusCode)
	var created struct {
		Id          int64  `json:"id"`
		IsPublished bool   `json:"isPublished"`
		Slug        string `json:"slug"`
	}
	readJSON(t, resp, &created)
	require.False(t, created.IsPublished)
	require.Equal(t, "test-p4-persona", created.Slug)

	// Cleanup at end.
	defer func() {
		req, _ := http.NewRequest("DELETE", ts.URL+"/api/v1/admin/personas/"+itoa(created.Id), nil)
		req.Header.Set("Authorization", "Bearer "+token)
		http.DefaultClient.Do(req) //nolint:errcheck
	}()

	// 2. Public list should NOT include unpublished persona.
	resp2, err := http.Get(ts.URL + "/api/v1/personas")
	require.NoError(t, err)
	var listResp struct {
		Personas []struct{ Slug string } `json:"personas"`
	}
	readJSON(t, resp2, &listResp)
	for _, p := range listResp.Personas {
		require.NotEqual(t, "test-p4-persona", p.Slug)
	}

	// 3. Publish it.
	resp = postJSONWithAuth(t, ts, "/api/v1/admin/personas/"+itoa(created.Id)+"/publish", token, map[string]any{"published": true})
	require.Equal(t, 200, resp.StatusCode)
	resp.Body.Close()

	// 4. Public list should now include it.
	resp3, err := http.Get(ts.URL + "/api/v1/personas")
	require.NoError(t, err)
	var listResp2 struct {
		Personas []struct{ Slug string } `json:"personas"`
	}
	readJSON(t, resp3, &listResp2)
	found := false
	for _, p := range listResp2.Personas {
		if p.Slug == "test-p4-persona" {
			found = true
		}
	}
	require.True(t, found, "published persona should appear in public list")
}

func TestP4_AdminRequiresAuth(t *testing.T) {
	ts := setupP4Server(t)
	defer ts.Close()

	// Anonymous request to admin endpoint should get 403.
	resp, err := http.Get(ts.URL + "/api/v1/admin/personas")
	require.NoError(t, err)
	require.Equal(t, 403, resp.StatusCode)
	resp.Body.Close()
}

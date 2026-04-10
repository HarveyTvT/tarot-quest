package server_test

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"

	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/db"
	"github.com/harveytvt/tarot-quest/internal/server"
	"github.com/harveytvt/tarot-quest/internal/sms"
	"github.com/harveytvt/tarot-quest/internal/wechat"
)

func setupIntegrationServer(t *testing.T) (*httptest.Server, *sms.MockProvider) {
	t.Helper()
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN not set, skipping integration test")
	}

	bunDB, err := db.New(dsn)
	require.NoError(t, err)
	t.Cleanup(func() { bunDB.Close() })
	require.NoError(t, db.RunMigrations(t.Context(), bunDB))

	cleanupAuthTables(t, bunDB)

	jwtMgr := auth.NewJWTManager("integration-test-secret-32bytes!", 1*time.Hour)
	smsP := sms.NewMockProvider()
	wxP := wechat.NewMockProvider()
	repo := auth.NewRepo(bunDB)
	authSvc := auth.NewService(repo, jwtMgr, smsP, wxP, 30*24*time.Hour)

	srv, err := server.New(server.Options{
		Version:    "test",
		Auth:       authSvc,
		JWTManager: jwtMgr,
	})
	require.NoError(t, err)

	return httptest.NewServer(srv.Handler()), smsP
}

func cleanupAuthTables(t *testing.T, bunDB *bun.DB) {
	t.Helper()
	ctx := t.Context()
	bunDB.NewTruncateTable().Model((*auth.Session)(nil)).Exec(ctx)
	bunDB.NewTruncateTable().Model((*auth.SmsCode)(nil)).Exec(ctx)
	bunDB.NewTruncateTable().Model((*auth.User)(nil)).Exec(ctx)
}

func TestAuthFlow_SMS(t *testing.T) {
	ts, smsP := setupIntegrationServer(t)
	defer ts.Close()

	// 1. Send SMS code.
	resp := postJSON(t, ts, "/api/v1/auth/sms/send", map[string]string{"phone": "13800200001"})
	require.Equal(t, 200, resp.StatusCode)
	resp.Body.Close()

	_, code := smsP.LastCode()
	require.Len(t, code, 6)

	// 2. Login by SMS.
	resp = postJSON(t, ts, "/api/v1/auth/sms/login", map[string]string{
		"phone": "13800200001",
		"code":  code,
	})
	require.Equal(t, 200, resp.StatusCode)
	var loginResp struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
		User         struct {
			ID   int64  `json:"id"`
			Role string `json:"role"`
			Tier string `json:"tier"`
		} `json:"user"`
	}
	readJSON(t, resp, &loginResp)
	require.NotEmpty(t, loginResp.AccessToken)
	require.NotEmpty(t, loginResp.RefreshToken)
	require.Equal(t, "user", loginResp.User.Role)

	// 3. Me (authenticated).
	req, _ := http.NewRequest("GET", ts.URL+"/api/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer "+loginResp.AccessToken)
	meResp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	require.Equal(t, 200, meResp.StatusCode)
	meResp.Body.Close()

	// 4. Refresh token.
	resp = postJSON(t, ts, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": loginResp.RefreshToken,
	})
	require.Equal(t, 200, resp.StatusCode)
	var refreshResp struct {
		AccessToken  string `json:"accessToken"`
		RefreshToken string `json:"refreshToken"`
	}
	readJSON(t, resp, &refreshResp)
	require.NotEmpty(t, refreshResp.AccessToken)

	// 5. Logout.
	resp = postJSON(t, ts, "/api/v1/auth/logout", map[string]string{
		"refresh_token": refreshResp.RefreshToken,
	})
	require.Equal(t, 200, resp.StatusCode)
	resp.Body.Close()

	// 6. Refresh should fail after logout.
	resp = postJSON(t, ts, "/api/v1/auth/refresh", map[string]string{
		"refresh_token": refreshResp.RefreshToken,
	})
	require.Equal(t, 401, resp.StatusCode)
	resp.Body.Close()
}

func TestAuthFlow_Me_Anonymous_401(t *testing.T) {
	ts, _ := setupIntegrationServer(t)
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/api/v1/auth/me")
	require.NoError(t, err)
	require.Equal(t, 401, resp.StatusCode)
	resp.Body.Close()
}

func postJSON(t *testing.T, ts *httptest.Server, path string, body any) *http.Response {
	t.Helper()
	b, _ := json.Marshal(body)
	resp, err := http.Post(ts.URL+path, "application/json", bytes.NewReader(b))
	require.NoError(t, err)
	return resp
}

func readJSON(t *testing.T, resp *http.Response, v any) {
	t.Helper()
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.NoError(t, json.Unmarshal(b, v))
}

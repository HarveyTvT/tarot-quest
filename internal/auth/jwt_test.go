package auth_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/auth"
)

const testSecret = "test-secret-32-bytes-long-xxxxx"

func TestGenerateAccessToken(t *testing.T) {
	j := auth.NewJWTManager(testSecret, 1*time.Hour)

	token, err := j.GenerateAccessToken(42, "user", "free")
	require.NoError(t, err)
	require.NotEmpty(t, token)
}

func TestParseAccessToken(t *testing.T) {
	j := auth.NewJWTManager(testSecret, 1*time.Hour)

	token, _ := j.GenerateAccessToken(42, "admin", "paid")
	claims, err := j.ParseAccessToken(token)
	require.NoError(t, err)
	require.Equal(t, int64(42), claims.UserID)
	require.Equal(t, "admin", claims.Role)
	require.Equal(t, "paid", claims.Tier)
}

func TestParseAccessToken_Expired(t *testing.T) {
	j := auth.NewJWTManager(testSecret, -1*time.Second)

	token, _ := j.GenerateAccessToken(1, "user", "free")
	_, err := j.ParseAccessToken(token)
	require.Error(t, err)
}

func TestParseAccessToken_BadSecret(t *testing.T) {
	j1 := auth.NewJWTManager("secret-aaa-32-bytes-long-xxxxxx", 1*time.Hour)
	j2 := auth.NewJWTManager("secret-bbb-32-bytes-long-xxxxxx", 1*time.Hour)

	token, _ := j1.GenerateAccessToken(1, "user", "free")
	_, err := j2.ParseAccessToken(token)
	require.Error(t, err)
}

func TestGenerateRefreshToken(t *testing.T) {
	raw, hash := auth.GenerateRefreshToken()
	require.Len(t, raw, 64) // 32 bytes hex-encoded
	require.Len(t, hash, 64) // SHA-256 hex
	require.NotEqual(t, raw, hash)
}

func TestHashRefreshToken(t *testing.T) {
	raw, hash := auth.GenerateRefreshToken()
	require.Equal(t, hash, auth.HashRefreshToken(raw))
}

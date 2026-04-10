package auth_test

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"

	"github.com/harveytvt/tarot-quest/internal/auth"
	"github.com/harveytvt/tarot-quest/internal/db"
)

func setupTestDB(t *testing.T) *bun.DB {
	t.Helper()
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN not set, skipping integration test")
	}
	bunDB, err := db.New(dsn)
	require.NoError(t, err)
	t.Cleanup(func() { bunDB.Close() })

	ctx := context.Background()
	require.NoError(t, db.RunMigrations(ctx, bunDB))
	return bunDB
}

func TestRepo_UserCRUD(t *testing.T) {
	bunDB := setupTestDB(t)
	repo := auth.NewRepo(bunDB)
	ctx := context.Background()

	phone := "13800001111"
	u := &auth.User{
		Phone:    &phone,
		Nickname: "TestUser",
	}
	require.NoError(t, repo.CreateUser(ctx, u))
	require.NotZero(t, u.ID)

	found, err := repo.FindUserByPhone(ctx, phone)
	require.NoError(t, err)
	require.Equal(t, u.ID, found.ID)
	require.Equal(t, "user", found.Role)
	require.Equal(t, "free", found.Tier)

	_, err = repo.FindUserByPhone(ctx, "nonexistent")
	require.ErrorIs(t, err, auth.ErrNotFound)
}

func TestRepo_SmsCodeFlow(t *testing.T) {
	bunDB := setupTestDB(t)
	repo := auth.NewRepo(bunDB)
	ctx := context.Background()

	sc := &auth.SmsCode{
		Phone:     "13800002222",
		Code:      "123456",
		Purpose:   "login",
		ExpiresAt: time.Now().Add(5 * time.Minute),
	}
	require.NoError(t, repo.CreateSmsCode(ctx, sc))

	found, err := repo.FindLatestValidSmsCode(ctx, "13800002222", "login")
	require.NoError(t, err)
	require.Equal(t, "123456", found.Code)

	require.NoError(t, repo.ConsumeSmsCode(ctx, found.ID))

	_, err = repo.FindLatestValidSmsCode(ctx, "13800002222", "login")
	require.ErrorIs(t, err, auth.ErrNotFound)
}

func TestRepo_SessionFlow(t *testing.T) {
	bunDB := setupTestDB(t)
	repo := auth.NewRepo(bunDB)
	ctx := context.Background()

	phone := "13800003333"
	u := &auth.User{Phone: &phone, Nickname: "SessionUser"}
	require.NoError(t, repo.CreateUser(ctx, u))

	s := &auth.Session{
		UserID:           u.ID,
		RefreshTokenHash: "abc123def456abc123def456abc123def456abc123def456abc123def456abcd",
		ExpiresAt:        time.Now().Add(30 * 24 * time.Hour),
	}
	require.NoError(t, repo.CreateSession(ctx, s))

	found, err := repo.FindSessionByTokenHash(ctx, s.RefreshTokenHash)
	require.NoError(t, err)
	require.Equal(t, u.ID, found.UserID)

	require.NoError(t, repo.DeleteSession(ctx, found.ID))

	_, err = repo.FindSessionByTokenHash(ctx, s.RefreshTokenHash)
	require.ErrorIs(t, err, auth.ErrNotFound)
}

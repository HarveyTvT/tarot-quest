package persona_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"

	"github.com/harveytvt/tarot-quest/internal/db"
	"github.com/harveytvt/tarot-quest/internal/persona"
)

func setupTestDB(t *testing.T) *bun.DB {
	t.Helper()
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN not set")
	}
	bunDB, err := db.New(dsn)
	require.NoError(t, err)
	t.Cleanup(func() { bunDB.Close() })
	require.NoError(t, db.RunMigrations(context.Background(), bunDB))
	return bunDB
}

func TestRepo_PersonaCRUD(t *testing.T) {
	bunDB := setupTestDB(t)
	repo := persona.NewRepo(bunDB)
	ctx := context.Background()

	var deckID int64
	err := bunDB.NewSelect().TableExpr("decks").ColumnExpr("id").Where("is_default = TRUE").Scan(ctx, &deckID)
	if err != nil {
		t.Skip("No default deck found")
	}

	p := &persona.Persona{
		Slug: "test-persona", Name: "Test Persona", Tier: "free",
		SystemPrompt: "You are a test.", LLMProviderName: "test",
		LLMModel: "test", TTSProviderName: "test", TTSVoiceID: "test",
		DefaultDeckID: deckID,
	}
	require.NoError(t, repo.Create(ctx, p))
	require.NotZero(t, p.ID)
	t.Cleanup(func() { repo.Delete(ctx, p.ID) })

	published, _ := repo.ListPublished(ctx)
	for _, pp := range published {
		require.NotEqual(t, p.ID, pp.ID)
	}

	require.NoError(t, repo.SetPublished(ctx, p.ID, true))

	found, err := repo.FindBySlug(ctx, "test-persona")
	require.NoError(t, err)
	require.Equal(t, p.ID, found.ID)
}

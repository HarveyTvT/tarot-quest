package reading_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"

	"github.com/harveytvt/tarot-quest/internal/db"
	"github.com/harveytvt/tarot-quest/internal/reading"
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

func TestRepo_ReadingLifecycle(t *testing.T) {
	bunDB := setupTestDB(t)
	repo := reading.NewRepo(bunDB)
	ctx := context.Background()

	var deckID, spreadID, personaID int64
	err := bunDB.NewSelect().TableExpr("decks").ColumnExpr("id").Where("is_default = TRUE").Scan(ctx, &deckID)
	if err != nil { t.Skip("No default deck") }
	err = bunDB.NewSelect().TableExpr("spreads").ColumnExpr("id").Limit(1).Scan(ctx, &spreadID)
	if err != nil { t.Skip("No spreads") }
	_, err = bunDB.NewRaw(
		"INSERT INTO personas (slug, name, tier, system_prompt, llm_provider_name, llm_model, tts_provider_name, tts_voice_id, default_deck_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)",
		"test-reading-persona", "Test", "free", "test", "test", "test", "test", "test", deckID,
	).Exec(ctx)
	require.NoError(t, err)
	err = bunDB.NewSelect().TableExpr("personas").ColumnExpr("id").Where("slug = ?", "test-reading-persona").Scan(ctx, &personaID)
	require.NoError(t, err)
	t.Cleanup(func() { bunDB.NewDelete().TableExpr("personas").Where("slug = ?", "test-reading-persona").Exec(ctx) })

	anonID := "test-anon-001"
	rd := &reading.Reading{
		AnonSessionID: &anonID, PersonaID: personaID, DeckID: deckID,
		SpreadID: spreadID, Question: "Test question?",
	}
	require.NoError(t, repo.CreateReading(ctx, rd))
	require.NotZero(t, rd.ID)
	t.Cleanup(func() { bunDB.NewDelete().Model((*reading.Reading)(nil)).Where("id = ?", rd.ID).Exec(ctx) })

	found, err := repo.FindReadingByID(ctx, rd.ID)
	require.NoError(t, err)
	require.Equal(t, "drawn", found.Status)

	require.NoError(t, repo.UpdateReadingStatus(ctx, rd.ID, "interpreted"))
	found, _ = repo.FindReadingByID(ctx, rd.ID)
	require.Equal(t, "interpreted", found.Status)
}

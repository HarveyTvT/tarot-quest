package deck_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun"

	"github.com/harveytvt/tarot-quest/internal/db"
	"github.com/harveytvt/tarot-quest/internal/deck"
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

func TestRepo_DeckAndCards(t *testing.T) {
	bunDB := setupTestDB(t)
	repo := deck.NewRepo(bunDB)
	ctx := context.Background()

	decks, err := repo.ListDecks(ctx)
	require.NoError(t, err)
	require.True(t, len(decks) > 0)

	d, err := repo.FindDeckBySlug(ctx, "rider-waite-smith")
	require.NoError(t, err)
	require.True(t, d.IsDefault)

	cards, err := repo.ListCardsByDeck(ctx, d.ID)
	require.NoError(t, err)
	require.Equal(t, 78, len(cards))
}

func TestRepo_Spreads(t *testing.T) {
	bunDB := setupTestDB(t)
	repo := deck.NewRepo(bunDB)
	ctx := context.Background()

	spreads, err := repo.ListSpreads(ctx)
	require.NoError(t, err)
	require.Equal(t, 5, len(spreads))

	s, err := repo.FindSpreadBySlug(ctx, "celtic-cross")
	require.NoError(t, err)
	require.Equal(t, 10, s.CardCount)
	require.Equal(t, "paid", s.Tier)
}

package db_test

import (
	"context"
	"os"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/harveytvt/tarot-quest/internal/db"
)

func TestRunMigrations_AppliesBaseline(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set TEST_MYSQL_DSN to run")
	}

	bunDB, err := db.New(dsn)
	require.NoError(t, err)
	defer bunDB.Close()

	ctx := context.Background()

	// Reset state from any prior run.
	_, _ = bunDB.ExecContext(ctx, "DROP TABLE IF EXISTS schema_baseline")
	_, _ = bunDB.ExecContext(ctx, "DROP TABLE IF EXISTS bun_migrations")
	_, _ = bunDB.ExecContext(ctx, "DROP TABLE IF EXISTS bun_migration_locks")

	require.NoError(t, db.RunMigrations(ctx, bunDB))

	// Verify the baseline table exists by inserting a row.
	_, err = bunDB.ExecContext(ctx, "INSERT INTO schema_baseline () VALUES ()")
	require.NoError(t, err)

	// Running again is a no-op (idempotent).
	require.NoError(t, db.RunMigrations(ctx, bunDB))
}

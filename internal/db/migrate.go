package db

import (
	"context"
	"fmt"

	"github.com/uptrace/bun"
	"github.com/uptrace/bun/migrate"

	"github.com/harveytvt/tarot-quest/migrations"
)

// RunMigrations applies all pending SQL migrations from the embedded
// migrations/ directory. Safe to call repeatedly; bun tracks applied
// migrations in the bun_migrations table.
func RunMigrations(ctx context.Context, bunDB *bun.DB) error {
	m := migrate.NewMigrations(migrate.WithMigrationsDirectory("migrations"))
	if err := m.Discover(migrations.FS); err != nil {
		return fmt.Errorf("discover migrations: %w", err)
	}

	migrator := migrate.NewMigrator(bunDB, m)
	if err := migrator.Init(ctx); err != nil {
		return fmt.Errorf("init migrator: %w", err)
	}
	if _, err := migrator.Migrate(ctx); err != nil {
		return fmt.Errorf("apply migrations: %w", err)
	}
	return nil
}

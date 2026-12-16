package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
)

// CheckHealth verifies basic database connectivity and that the
// schema_migrations table exists. It is intended for the /livez endpoint:
// the process is alive and the database is reachable.
func CheckHealth(ctx context.Context, pool *pgxpool.Pool) error {
	if err := pool.Ping(ctx); err != nil {
		return fmt.Errorf("health: ping failed: %w", err)
	}

	var exists bool
	err := pool.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = 'public' AND table_name = 'schema_migrations'
		)
	`).Scan(&exists)
	if err != nil {
		return fmt.Errorf("health: check schema_migrations: %w", err)
	}
	if !exists {
		return fmt.Errorf("health: schema_migrations table does not exist")
	}

	return nil
}

// CheckReady verifies that the database is reachable and that all known
// migrations have been applied. It is intended for the /readyz endpoint:
// the service is ready to accept traffic only when the schema is up to date.
//
// expectedVersion is the highest migration version the binary knows about.
// If -1 is passed, the check only verifies that at least one migration
// has been applied.
func CheckReady(ctx context.Context, pool *pgxpool.Pool, expectedVersion int) error {
	if err := CheckHealth(ctx, pool); err != nil {
		return err
	}

	var latestVersion int
	err := pool.QueryRow(ctx,
		"SELECT COALESCE(MAX(version), -1) FROM schema_migrations",
	).Scan(&latestVersion)
	if err != nil {
		return fmt.Errorf("ready: query latest migration: %w", err)
	}

	if latestVersion < 0 {
		return fmt.Errorf("ready: no migrations have been applied")
	}

	if expectedVersion >= 0 && latestVersion < expectedVersion {
		return fmt.Errorf(
			"ready: schema at version %d, expected at least %d",
			latestVersion, expectedVersion,
		)
	}

	return nil
}

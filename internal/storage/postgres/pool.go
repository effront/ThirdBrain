// Package postgres provides the production database connection pool and
// migration runner for Third Brain Sec. It uses pgx/v5 and enforces the
// RLS-based workspace isolation described in the PRD.
package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// NewPool creates a pgxpool.Pool from a PostgreSQL DSN and verifies
// connectivity before returning. The caller owns the pool and must call
// pool.Close() when done.
func NewPool(ctx context.Context, dsn string) (*pgxpool.Pool, error) {
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("postgres: parse pool config: %w", err)
	}

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("postgres: create pool: %w", err)
	}

	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("postgres: ping database: %w", err)
	}

	return pool, nil
}

// WithWorkspace begins a transaction configured for workspace-scoped access.
// It sets the session role to thirdbrain_app (which is subject to RLS) and
// sets the transaction-local thirdbrain.workspace_id GUC so that RLS policies
// filter rows to the given workspace.
//
// The caller is responsible for committing or rolling back the returned
// transaction. On any setup error the transaction is rolled back automatically.
func WithWorkspace(ctx context.Context, pool *pgxpool.Pool, workspaceID string) (pgx.Tx, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("postgres: begin transaction: %w", err)
	}

	// Switch to the application role (no BYPASSRLS).
	if _, err := tx.Exec(ctx, "SET LOCAL ROLE thirdbrain_app"); err != nil {
		_ = tx.Rollback(ctx)
		return nil, fmt.Errorf("postgres: set role thirdbrain_app: %w", err)
	}

	// Set the workspace_id for RLS policies using the parameterized
	// set_config function to prevent injection.
	if _, err := tx.Exec(ctx, "SELECT set_config('thirdbrain.workspace_id', $1, true)", workspaceID); err != nil {
		_ = tx.Rollback(ctx)
		return nil, fmt.Errorf("postgres: set workspace_id: %w", err)
	}

	return tx, nil
}

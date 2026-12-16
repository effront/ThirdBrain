package postgres

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"
)

// schemaCreateMigrations is the DDL for the migration tracking table.
// It is created by the connected user (typically a superuser or the
// owner of the database) before any migration files are executed.
const schemaCreateMigrations = `
CREATE TABLE IF NOT EXISTS schema_migrations (
    version     INT PRIMARY KEY,
    applied_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    checksum    TEXT NOT NULL
)`

// RunMigrations reads SQL migration files from the provided filesystem,
// applies them in filename order, and records each in the schema_migrations
// table with a SHA-256 checksum. It is idempotent: already-applied
// migrations are skipped after checksum verification.
//
// The migrations filesystem should contain files named like
// 000_description.sql, 001_description.sql, etc.  The numeric prefix is
// the version number.
//
// When the thirdbrain_migrate role exists (created by migration 000),
// subsequent migrations execute with SET LOCAL ROLE thirdbrain_migrate.
func RunMigrations(ctx context.Context, pool *pgxpool.Pool, migrations fs.FS) error {
	// Ensure the schema_migrations table exists.
	if _, err := pool.Exec(ctx, schemaCreateMigrations); err != nil {
		return fmt.Errorf("migrate: create schema_migrations: %w", err)
	}

	entries, err := readMigrationFiles(migrations)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		if err := applyMigration(ctx, pool, entry); err != nil {
			return err
		}
	}

	return nil
}

// migrationEntry holds a parsed migration file ready for execution.
type migrationEntry struct {
	version  int
	filename string
	sql      string
	checksum string
}

// readMigrationFiles discovers and parses all .sql files in the FS root,
// sorted by filename (which sorts by version prefix).
func readMigrationFiles(migrations fs.FS) ([]migrationEntry, error) {
	dirEntries, err := fs.ReadDir(migrations, ".")
	if err != nil {
		return nil, fmt.Errorf("migrate: read directory: %w", err)
	}

	var entries []migrationEntry
	for _, de := range dirEntries {
		name := de.Name()
		if de.IsDir() || path.Ext(name) != ".sql" {
			continue
		}

		version, err := parseVersion(name)
		if err != nil {
			return nil, fmt.Errorf("migrate: parse version from %q: %w", name, err)
		}

		content, err := fs.ReadFile(migrations, name)
		if err != nil {
			return nil, fmt.Errorf("migrate: read %q: %w", name, err)
		}

		hash := sha256.Sum256(content)
		entries = append(entries, migrationEntry{
			version:  version,
			filename: name,
			sql:      string(content),
			checksum: fmt.Sprintf("%x", hash),
		})
	}

	sort.Slice(entries, func(i, j int) bool {
		return entries[i].version < entries[j].version
	})

	return entries, nil
}

// parseVersion extracts the integer version from a migration filename
// like "001_baseline_schema.sql".
func parseVersion(filename string) (int, error) {
	base := strings.TrimSuffix(filename, path.Ext(filename))
	parts := strings.SplitN(base, "_", 2)
	if len(parts) == 0 {
		return 0, fmt.Errorf("no version prefix in %q", filename)
	}
	v, err := strconv.Atoi(parts[0])
	if err != nil {
		return 0, fmt.Errorf("non-numeric version prefix %q: %w", parts[0], err)
	}
	return v, nil
}

// applyMigration runs a single migration inside a transaction, recording
// it in schema_migrations. If the migration was already applied, it
// verifies the checksum matches.
func applyMigration(ctx context.Context, pool *pgxpool.Pool, entry migrationEntry) error {
	// Check if already applied.
	var existingChecksum string
	err := pool.QueryRow(ctx, // codacy:ignore - parameterized query with $1
		"SELECT checksum FROM schema_migrations WHERE version = $1",
		entry.version,
	).Scan(&existingChecksum)

	if err == nil {
		// Already applied - verify checksum.
		if existingChecksum != entry.checksum {
			return fmt.Errorf(
				"migrate: checksum mismatch for version %d (%s): recorded %s, computed %s",
				entry.version, entry.filename, existingChecksum, entry.checksum,
			)
		}
		return nil // Already applied, checksum matches.
	}

	// Execute the migration in a transaction.
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("migrate: begin tx for version %d: %w", entry.version, err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Attempt to use the thirdbrain_migrate role for DDL isolation.
	// Migration 000 creates this role, so it may not exist on the first run.
	if migrationRoleExists(ctx, pool) {
		if _, err := tx.Exec(ctx, "SET LOCAL ROLE thirdbrain_migrate"); err != nil {
			return fmt.Errorf("migrate: set role thirdbrain_migrate for version %d: %w", entry.version, err)
		}
	}

	// Execute the migration SQL (trusted embedded content, not user input).
	if _, err := tx.Exec(ctx, entry.sql); err != nil { // codacy:ignore - migration SQL from embedded fs.FS
		return fmt.Errorf("migrate: execute version %d (%s): %w", entry.version, entry.filename, err)
	}

	// Reset role before writing to schema_migrations, in case the
	// thirdbrain_migrate role does not have INSERT on that table yet.
	if _, err := tx.Exec(ctx, "RESET ROLE"); err != nil {
		return fmt.Errorf("migrate: reset role for version %d: %w", entry.version, err)
	}

	// Record the migration.
	if _, err := tx.Exec(ctx, // codacy:ignore - parameterized query with $1, $2
		"INSERT INTO schema_migrations (version, checksum) VALUES ($1, $2)",
		entry.version, entry.checksum,
	); err != nil {
		return fmt.Errorf("migrate: record version %d: %w", entry.version, err)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("migrate: commit version %d: %w", entry.version, err)
	}

	return nil
}

// migrationRoleExists checks whether the thirdbrain_migrate role has been
// created. This avoids a SET ROLE error on the very first migration.
func migrationRoleExists(ctx context.Context, pool *pgxpool.Pool) bool {
	var exists bool
	err := pool.QueryRow(ctx,
		"SELECT EXISTS(SELECT 1 FROM pg_roles WHERE rolname = 'thirdbrain_migrate')",
	).Scan(&exists)
	return err == nil && exists
}

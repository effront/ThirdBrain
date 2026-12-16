package observability

import (
	"context"
	"time"
)

// Pinger abstracts database connectivity for the health checker so that
// the package does not import a specific driver.
type Pinger interface {
	Ping(ctx context.Context) error
}

// MigrationQuerier abstracts the query needed to verify that the
// schema_migrations table exists and contains at least one applied row.
type MigrationQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) Row
}

// Row is the minimal interface returned by QueryRow.
type Row interface {
	Scan(dest ...any) error
}

// AuthProber abstracts reachability of the authentication provider.
type AuthProber interface {
	// Probe returns nil when the auth provider is reachable and functional.
	Probe(ctx context.Context) error
}

// EmbeddingProber abstracts reachability of the embedding provider.
type EmbeddingProber interface {
	// Probe returns nil when the embedding provider is reachable.
	Probe(ctx context.Context) error
}

// ---------------------------------------------------------------------------
// DBChecker - critical
// ---------------------------------------------------------------------------

// DBChecker verifies that the database pool is reachable.
type DBChecker struct {
	pool Pinger
}

// NewDBChecker creates a DBChecker backed by the given pool.
func NewDBChecker(pool Pinger) *DBChecker {
	return &DBChecker{pool: pool}
}

// Name returns the checker identifier.
func (c *DBChecker) Name() string { return "database" }

// Check pings the database and returns the result.
func (c *DBChecker) Check(ctx context.Context) CheckResult {
	start := time.Now()
	err := c.pool.Ping(ctx)
	dur := time.Since(start)
	if err != nil {
		return CheckResult{
			Status:   StatusUnavailable,
			Message:  "database unreachable: " + err.Error(),
			Duration: dur,
		}
	}
	return CheckResult{Status: StatusOK, Duration: dur}
}

// ---------------------------------------------------------------------------
// MigrationChecker - critical
// ---------------------------------------------------------------------------

// MigrationChecker verifies the schema_migrations table exists and
// at least one migration has been applied.
type MigrationChecker struct {
	querier MigrationQuerier
}

// NewMigrationChecker creates a MigrationChecker.
func NewMigrationChecker(querier MigrationQuerier) *MigrationChecker {
	return &MigrationChecker{querier: querier}
}

// Name returns the checker identifier.
func (c *MigrationChecker) Name() string { return "migrations" }

// Check queries schema_migrations for the latest applied version.
func (c *MigrationChecker) Check(ctx context.Context) CheckResult {
	start := time.Now()
	var version int64
	row := c.querier.QueryRow(ctx,
		"SELECT version FROM schema_migrations ORDER BY version DESC LIMIT 1")
	err := row.Scan(&version)
	dur := time.Since(start)
	if err != nil {
		return CheckResult{
			Status:   StatusUnavailable,
			Message:  "migration check failed: " + err.Error(),
			Duration: dur,
		}
	}
	return CheckResult{Status: StatusOK, Duration: dur}
}

// ---------------------------------------------------------------------------
// AuthChecker - critical (PRD: no readiness without auth)
// ---------------------------------------------------------------------------

// AuthChecker verifies the authentication/authorisation provider is reachable.
type AuthChecker struct {
	prober AuthProber
}

// NewAuthChecker creates an AuthChecker.
func NewAuthChecker(prober AuthProber) *AuthChecker {
	return &AuthChecker{prober: prober}
}

// Name returns the checker identifier.
func (c *AuthChecker) Name() string { return "auth" }

// Check probes the auth provider.
func (c *AuthChecker) Check(ctx context.Context) CheckResult {
	start := time.Now()
	err := c.prober.Probe(ctx)
	dur := time.Since(start)
	if err != nil {
		return CheckResult{
			Status:   StatusUnavailable,
			Message:  "auth provider unreachable: " + err.Error(),
			Duration: dur,
		}
	}
	return CheckResult{Status: StatusOK, Duration: dur}
}

// ---------------------------------------------------------------------------
// EmbeddingChecker - non-critical (degraded is acceptable, lexical-only mode)
// ---------------------------------------------------------------------------

// EmbeddingChecker verifies the embedding provider is reachable.
// A failure is reported as StatusDegraded, not StatusUnavailable,
// because the system can operate in lexical-only mode (PRD 12.3).
type EmbeddingChecker struct {
	prober EmbeddingProber
}

// NewEmbeddingChecker creates an EmbeddingChecker.
func NewEmbeddingChecker(prober EmbeddingProber) *EmbeddingChecker {
	return &EmbeddingChecker{prober: prober}
}

// Name returns the checker identifier.
func (c *EmbeddingChecker) Name() string { return "embedding" }

// Check probes the embedding provider.
func (c *EmbeddingChecker) Check(ctx context.Context) CheckResult {
	start := time.Now()
	err := c.prober.Probe(ctx)
	dur := time.Since(start)
	if err != nil {
		return CheckResult{
			Status:   StatusDegraded,
			Message:  "embedding provider unreachable, lexical-only mode: " + err.Error(),
			Duration: dur,
		}
	}
	return CheckResult{Status: StatusOK, Duration: dur}
}

// Command thirdbrain is the MCP server entry point for Third Brain Sec,
// a self-hosted security intelligence engine.
//
// Usage:
//
//	thirdbrain [-config path] [-transport http|stdio] [-bind :8080]
package main

import (
	"context"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/effront/ThirdBrain/internal/auth"
	"github.com/effront/ThirdBrain/internal/config"
	"github.com/effront/ThirdBrain/internal/embeddings"
	"github.com/effront/ThirdBrain/internal/intelligence"
	"github.com/effront/ThirdBrain/internal/knowledge"
	"github.com/effront/ThirdBrain/internal/observability"
	"github.com/effront/ThirdBrain/internal/policy"
	"github.com/effront/ThirdBrain/internal/retrieval"
	"github.com/effront/ThirdBrain/internal/storage/postgres"
	mcptransport "github.com/effront/ThirdBrain/internal/transport/mcp"
	"github.com/jackc/pgx/v5/pgxpool"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func main() {
	// ---------------------------------------------------------------
	// CLI flags
	// ---------------------------------------------------------------
	configPath := flag.String("config", "", "Path to config file (JSON)")
	transport := flag.String("transport", "http", "Transport mode: http or stdio")
	bind := flag.String("bind", ":8080", "HTTP bind address")
	flag.Parse()

	// ---------------------------------------------------------------
	// Structured logger
	// ---------------------------------------------------------------
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	slog.Info("thirdbrain starting",
		"transport", *transport,
		"bind", *bind)

	// ---------------------------------------------------------------
	// Context with signal handling (graceful shutdown)
	// ---------------------------------------------------------------
	ctx, stop := signal.NotifyContext(context.Background(),
		syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	// ---------------------------------------------------------------
	// Load configuration
	// ---------------------------------------------------------------
	cfg, err := config.Load(ctx, *configPath)
	if err != nil {
		slog.Error("failed to load config", "error", err)
		os.Exit(1)
	}
	slog.Info("config loaded", "config", config.Redact(cfg))

	// ---------------------------------------------------------------
	// Database pool
	// ---------------------------------------------------------------
	if cfg.ResolvedDSN == "" {
		slog.Error("no DSN configured (set storage.postgres_dsn_file in config or THIRDBRAIN_STORAGE_POSTGRES_DSN_FILE env)")
		os.Exit(1)
	}

	pool, err := postgres.NewPool(ctx, cfg.ResolvedDSN)
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := postgres.CheckReady(ctx, pool, 3); err != nil {
		slog.Warn("migration check failed, schema may need migration", "error", err)
	}

	// ---------------------------------------------------------------
	// Authentication
	// ---------------------------------------------------------------
	authenticator, err := setupAuth(ctx, cfg)
	if err != nil {
		slog.Error("auth setup failed", "error", err)
		os.Exit(1)
	}

	// ---------------------------------------------------------------
	// Policy enforcer
	// ---------------------------------------------------------------
	enforcer := policy.NewEnforcer(slog.Default())
	slog.Info("policy enforcer initialized")

	// ---------------------------------------------------------------
	// Domain services (M2 Knowledge Core)
	// ---------------------------------------------------------------
	advisorySvc := intelligence.NewAdvisoryService(pool)
	docStore := knowledge.NewDocumentStore(pool)
	embProvider := setupEmbeddingProvider(cfg)
	ftsEngine := retrieval.NewPgFTSEngine(pool)
	vecEngine := retrieval.NewPgVectorEngine(pool, embProvider)
	hybridEngine := retrieval.NewHybridEngine(ftsEngine, vecEngine, embProvider, retrieval.DefaultRRFConfig())

	slog.Info("domain services initialized",
		"embedding_provider", cfg.Retrieval.EmbeddingProvider)

	// ---------------------------------------------------------------
	// MCP server with wired tool handlers
	// ---------------------------------------------------------------
	mcpServer := mcptransport.NewServer(pool, cfg, enforcer, cfg.Auth,
		advisorySvc, docStore, hybridEngine)

	// ---------------------------------------------------------------
	// Health endpoints
	// ---------------------------------------------------------------
	querier := &poolQuerier{pool: pool}
	prober := &authProber{}
	health := observability.NewHealthHandler(
		observability.NewDBChecker(pool),
		observability.NewMigrationChecker(querier),
		observability.NewAuthChecker(prober),
	)

	// ---------------------------------------------------------------
	// HTTP mux
	// ---------------------------------------------------------------
	mux := http.NewServeMux()
	mux.HandleFunc("/livez", health.LivezHandler())
	mux.HandleFunc("/readyz", health.ReadyzHandler())
	mux.Handle("/mcp", auth.RequireAuth(authenticator)(mcpServer.Handler()))
	mux.Handle("/metrics", observability.MetricsHandler())

	// ---------------------------------------------------------------
	// Start server
	// ---------------------------------------------------------------
	switch *transport {
	case "http":
		runHTTP(ctx, *bind, mux)
	case "stdio":
		runStdio(ctx, mcpServer.SDKServer())
	default:
		slog.Error("unknown transport mode", "transport", *transport)
		os.Exit(1)
	}

	slog.Info("thirdbrain stopped")
}

// setupAuth creates the appropriate Authenticator based on config.Auth.Mode.
func setupAuth(ctx context.Context, cfg *config.Config) (auth.Authenticator, error) {
	switch cfg.Auth.Mode {
	case "oidc":
		validator, err := auth.NewOIDCValidator(
			cfg.Auth.Issuer,
			cfg.Auth.Audience,
		)
		if err != nil {
			return nil, err
		}
		slog.Info("auth mode: oidc", "issuer", cfg.Auth.Issuer)
		return auth.NewOIDCAuthenticator(validator), nil

	case "stdio", "":
		if cfg.Auth.CredentialFile == "" {
			slog.Error("stdio mode requires credential_file in config")
			os.Exit(1)
		}
		stdioAuth, err := auth.NewStdioAuth(cfg.Auth.CredentialFile)
		if err != nil {
			return nil, err
		}
		_, err = stdioAuth.ValidateCredential(ctx)
		if err != nil {
			slog.Error("stdio credential validation failed, server will not start",
				"error", err)
			os.Exit(1)
		}
		slog.Info("auth mode: stdio", "credential_file_valid", true)
		return auth.NewStdioAuthenticator(stdioAuth), nil

	case "dev":
		slog.Warn("auth mode: dev (all requests auto-authenticated, do NOT use in production)")
		return auth.NewDevAuthenticator(), nil

	default:
		slog.Error("unknown auth mode", "mode", cfg.Auth.Mode)
		os.Exit(1)
		return nil, nil
	}
}

// setupEmbeddingProvider creates the embedding provider based on config.
// Falls back to MockProvider when no sidecar URL is configured.
func setupEmbeddingProvider(cfg *config.Config) embeddings.Provider {
	if url := os.Getenv("THIRDBRAIN_EMBEDDING_URL"); url != "" {
		p, err := embeddings.NewHTTPProvider(url, embeddings.DefaultManifest())
		if err != nil {
			slog.Warn("embedding HTTP provider failed, falling back to mock",
				"error", err)
			return embeddings.NewMockProvider()
		}
		slog.Info("embedding provider: http", "url", url)
		return p
	}
	slog.Info("embedding provider: mock (set THIRDBRAIN_EMBEDDING_URL for real embeddings)")
	return embeddings.NewMockProvider()
}

// runHTTP starts the HTTP server and blocks until ctx is cancelled,
// then performs graceful shutdown.
func runHTTP(ctx context.Context, addr string, handler http.Handler) {
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		slog.Info("HTTP server starting", "addr", addr)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			slog.Error("HTTP server error", "error", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	slog.Info("shutdown signal received, draining connections")

	const shutdownTimeout = 15 * time.Second
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(shutdownCtx); err != nil {
		slog.Error("HTTP server shutdown error", "error", err)
	} else {
		slog.Info("HTTP server stopped gracefully")
	}
}

// runStdio runs the MCP server over stdin/stdout using the official SDK
// stdio transport.
func runStdio(ctx context.Context, server *mcpsdk.Server) {
	slog.Info("starting MCP stdio transport")
	transport := &mcpsdk.StdioTransport{}
	if err := server.Run(ctx, transport); err != nil {
		slog.Error("MCP stdio transport error", "error", err)
	}
}

// ---------------------------------------------------------------
// Adapters bridging infrastructure types to observability interfaces
// ---------------------------------------------------------------

type poolQuerier struct {
	pool *pgxpool.Pool
}

func (q *poolQuerier) QueryRow(ctx context.Context, sql string, args ...any) observability.Row {
	return q.pool.QueryRow(ctx, sql, args...)
}

type authProber struct{}

func (p *authProber) Probe(_ context.Context) error {
	return nil
}

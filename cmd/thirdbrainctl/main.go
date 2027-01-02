package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/effront/ThirdBrain/internal/config"
	"github.com/effront/ThirdBrain/internal/storage/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stderr, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))
	slog.SetDefault(logger)

	if len(os.Args) < 2 {
		printUsage()
		os.Exit(1)
	}

	// Global flags parsed before subcommand.
	globalFlags := flag.NewFlagSet("thirdbrainctl", flag.ExitOnError)
	configPath := globalFlags.String("config", "", "Path to config file (JSON)")
	dsn := globalFlags.String("dsn", "", "PostgreSQL DSN (overrides config and env)")

	// Find the subcommand position: first arg that does not start with -.
	subIdx := 1
	for subIdx < len(os.Args) && os.Args[subIdx][0] == '-' {
		subIdx++
		// Skip the value of a flag that takes one (e.g. -config foo.json).
		if subIdx < len(os.Args) && os.Args[subIdx][0] != '-' {
			subIdx++
		}
	}
	if subIdx >= len(os.Args) {
		printUsage()
		os.Exit(1)
	}

	subcmd := os.Args[subIdx]
	subArgs := os.Args[subIdx+1:]

	// Healthcheck needs no config or DB - handle early.
	if subcmd == "healthcheck" {
		addr := ""
		if len(subArgs) > 0 {
			addr = subArgs[0]
		}
		runHealthcheck(addr)
		return
	}

	// Parse global flags from the args before the subcommand.
	if err := globalFlags.Parse(os.Args[1:subIdx]); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	cfg, err := config.Load(ctx, *configPath)
	if err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}

	if *dsn != "" {
		cfg.ResolvedDSN = *dsn
	}

	dispatch(ctx, cfg, subcmd, subArgs)
}

// dispatch routes a parsed subcommand to its handler.
func dispatch(ctx context.Context, cfg *config.Config, subcmd string, subArgs []string) {
	switch subcmd {
	case "migrate":
		runMigrate(ctx, cfg, subArgs)
	case "workspace":
		runWorkspace(ctx, cfg, subArgs)
	case "grant":
		runGrant(ctx, cfg, subArgs)
	case "principal":
		runPrincipal(ctx, cfg, subArgs)
	case "source":
		runSource(ctx, cfg, subArgs)
	case "ingest":
		runIngest(ctx, cfg, subArgs)
	case "note":
		runNote(ctx, cfg, subArgs)
	case "finding":
		runFinding(ctx, cfg, subArgs)
	case "advisory":
		runAdvisory(ctx, cfg, subArgs)
	default:
		fmt.Fprintf(os.Stderr, "unknown subcommand: %s\n", subcmd)
		printUsage()
		os.Exit(1)
	}
}

func printUsage() {
	fmt.Fprintln(os.Stderr, "Usage: thirdbrainctl [-config path] [-dsn dsn] <subcommand> [flags]")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "Subcommands:")
	fmt.Fprintln(os.Stderr, "  migrate              Run database migrations")
	fmt.Fprintln(os.Stderr, "  workspace create     Create a workspace")
	fmt.Fprintln(os.Stderr, "  workspace list       List workspaces")
	fmt.Fprintln(os.Stderr, "  principal register   Register a principal")
	fmt.Fprintln(os.Stderr, "  principal list       List principals")
	fmt.Fprintln(os.Stderr, "  grant create         Create a grant")
	fmt.Fprintln(os.Stderr, "  grant revoke         Revoke a grant")
	fmt.Fprintln(os.Stderr, "  grant list           List grants")
	fmt.Fprintln(os.Stderr, "  source register      Register a content source")
	fmt.Fprintln(os.Stderr, "  source list          List content sources")
	fmt.Fprintln(os.Stderr, "  source enable        Enable a source")
	fmt.Fprintln(os.Stderr, "  source disable       Disable a source")
	fmt.Fprintln(os.Stderr, "  ingest               Ingest files into a source")
	fmt.Fprintln(os.Stderr, "  note review          Review a note")
	fmt.Fprintln(os.Stderr, "  note list            List notes in a workspace")
	fmt.Fprintln(os.Stderr, "  note tombstone       Soft-delete a note")
	fmt.Fprintln(os.Stderr, "  finding create       Create a finding")
	fmt.Fprintln(os.Stderr, "  finding triage       Triage a finding")
	fmt.Fprintln(os.Stderr, "  finding list         List findings in a workspace")
	fmt.Fprintln(os.Stderr, "  advisory import      Import advisories offline from a local cvelistV5 clone")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "Global flags:")
	fmt.Fprintln(os.Stderr, "  -config path   Path to JSON config file")
	fmt.Fprintln(os.Stderr, "  -dsn dsn       PostgreSQL DSN (overrides config/env)")
}

// connectDB opens a pgxpool connection using the DSN from config.
func connectDB(ctx context.Context, cfg *config.Config) (*pgxpool.Pool, error) {
	if cfg.ResolvedDSN == "" {
		return nil, fmt.Errorf("no DSN configured (use -dsn, -config, or THIRDBRAIN_STORAGE_POSTGRES_DSN_FILE env)")
	}
	pool, err := postgres.NewPool(ctx, cfg.ResolvedDSN)
	if err != nil {
		return nil, fmt.Errorf("connect to database: %w", err)
	}
	return pool, nil
}

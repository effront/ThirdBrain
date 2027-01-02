package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/effront/ThirdBrain/adapters/cvelist"
	"github.com/effront/ThirdBrain/internal/config"
)

func runAdvisory(ctx context.Context, cfg *config.Config, args []string) {
	if len(args) == 0 {
		printAdvisoryUsage()
		os.Exit(1)
	}
	switch args[0] {
	case "import":
		runAdvisoryImport(ctx, cfg, args[1:])
	default:
		fmt.Fprintf(os.Stderr, "unknown advisory subcommand: %s\n", args[0])
		printAdvisoryUsage()
		os.Exit(1)
	}
}

func printAdvisoryUsage() {
	fmt.Fprintln(os.Stderr, "Usage: thirdbrainctl advisory import -dir <cvelistV5-clone> [flags]")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "Import advisories offline from a local cvelistV5 clone (cves/<year>/...).")
	fmt.Fprintln(os.Stderr, "Flags:")
	fmt.Fprintln(os.Stderr, "  -dir string          Path to the cvelistV5 clone (required)")
	fmt.Fprintln(os.Stderr, "  -concurrency int     Parallel upsert workers (default 8)")
	fmt.Fprintln(os.Stderr, "  -max int             Stop after N files (0 = all)")
	fmt.Fprintln(os.Stderr, "  -dry-run             Parse and count only, no database writes")
}

func runAdvisoryImport(ctx context.Context, cfg *config.Config, args []string) {
	fs := flag.NewFlagSet("advisory import", flag.ExitOnError)
	dir := fs.String("dir", "", "Path to the cvelistV5 clone (required)")
	concurrency := fs.Int("concurrency", 8, "Parallel upsert workers")
	maxFiles := fs.Int("max", 0, "Stop after N files (0 = all)")
	dryRun := fs.Bool("dry-run", false, "Parse and count only, no database writes")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	if *dir == "" {
		fmt.Fprintln(os.Stderr, "error: -dir is required")
		printAdvisoryUsage()
		os.Exit(1)
	}

	opts := cvelist.LocalLoadOptions{
		Concurrency: *concurrency,
		MaxFiles:    *maxFiles,
		Progress: func(parsed int) {
			fmt.Fprintf(os.Stdout, "  ... %d parsed\n", parsed)
		},
	}

	start := time.Now()

	if *dryRun {
		upsert := func(context.Context, cvelist.CVERecord) error { return nil }
		res, err := cvelist.LoadLocalDir(ctx, *dir, opts, upsert)
		if err != nil {
			slog.Error("advisory import dry-run", "error", err)
			os.Exit(1)
		}
		fmt.Fprintf(os.Stdout,
			"\n[DRY RUN] %d files, %d parsed, %d parse errors (%.1fs) - no DB writes\n",
			res.Files, res.Parsed, res.ParseErr, time.Since(start).Seconds())
		return
	}

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	store := cvelist.NewAdvisoryStore(pool)
	res, err := cvelist.LoadLocalDir(ctx, *dir, opts, store.UpsertAdvisory)
	if err != nil {
		slog.Error("advisory import", "error", err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stdout,
		"\nDone: %d files, %d parsed, %d upserted, %d parse errors, %d upsert errors (%.1fs)\n",
		res.Files, res.Parsed, res.Upserted, res.ParseErr, res.UpsertErr, time.Since(start).Seconds())
}

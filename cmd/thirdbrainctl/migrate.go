package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"

	"github.com/effront/ThirdBrain/internal/config"
	"github.com/effront/ThirdBrain/internal/storage/postgres"
)

func runMigrate(ctx context.Context, cfg *config.Config, args []string) {
	fs := flag.NewFlagSet("migrate", flag.ExitOnError)
	migrationsDir := fs.String("migrations", "migrations", "Path to migrations directory")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	action := fs.Arg(0)
	if action == "" {
		action = "up"
	}

	if action != "up" {
		fmt.Fprintf(os.Stderr, "unknown migrate action: %s (supported: up)\n", action)
		os.Exit(1)
	}

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	migrationsFS := os.DirFS(*migrationsDir)
	if err := postgres.RunMigrations(ctx, pool, migrationsFS); err != nil {
		slog.Error("run migrations", "error", err)
		os.Exit(1)
	}

	fmt.Fprintln(os.Stderr, "migrations applied successfully")
}

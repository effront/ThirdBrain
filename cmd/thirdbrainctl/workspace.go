package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"text/tabwriter"
	"time"

	"github.com/effront/ThirdBrain/internal/config"
)

func runWorkspace(ctx context.Context, cfg *config.Config, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: thirdbrainctl workspace <create|list> [flags]")
		os.Exit(1)
	}

	action := args[0]
	subArgs := args[1:]

	switch action {
	case "create":
		workspaceCreate(ctx, cfg, subArgs)
	case "list":
		workspaceList(ctx, cfg, subArgs)
	default:
		fmt.Fprintf(os.Stderr, "unknown workspace action: %s (supported: create, list)\n", action)
		os.Exit(1)
	}
}

func workspaceCreate(ctx context.Context, cfg *config.Config, args []string) {
	fs := flag.NewFlagSet("workspace create", flag.ExitOnError)
	slug := fs.String("slug", "", "Workspace slug (required)")
	classification := fs.String("classification", "internal", "Workspace classification")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if *slug == "" {
		fmt.Fprintln(os.Stderr, "error: -slug is required")
		os.Exit(1)
	}

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	var id string
	err = pool.QueryRow(ctx,
		"INSERT INTO workspaces (slug, classification) VALUES ($1, $2) RETURNING id",
		*slug, *classification,
	).Scan(&id)
	if err != nil {
		slog.Error("create workspace", "error", err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stdout, "workspace created: id=%s slug=%s classification=%s\n", id, *slug, *classification)
}

func workspaceList(ctx context.Context, cfg *config.Config, args []string) {
	fs := flag.NewFlagSet("workspace list", flag.ExitOnError)
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	rows, err := pool.Query(ctx,
		"SELECT id, slug, classification, state, created_at FROM workspaces ORDER BY created_at")
	if err != nil {
		slog.Error("list workspaces", "error", err)
		os.Exit(1)
	}
	defer rows.Close()

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tSLUG\tCLASSIFICATION\tSTATE\tCREATED_AT")

	for rows.Next() {
		var id, slug, classification, state string
		var createdAt time.Time
		if err := rows.Scan(&id, &slug, &classification, &state, &createdAt); err != nil {
			slog.Error("scan workspace", "error", err)
			os.Exit(1)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", id, slug, classification, state, createdAt.Format(time.RFC3339))
	}
	if err := rows.Err(); err != nil {
		slog.Error("iterate workspaces", "error", err)
		os.Exit(1)
	}

	_ = w.Flush()
}

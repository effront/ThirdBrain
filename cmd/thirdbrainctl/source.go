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
	"github.com/effront/ThirdBrain/internal/knowledge"
)

func runSource(ctx context.Context, cfg *config.Config, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: thirdbrainctl source <register|list|enable|disable> [flags]")
		os.Exit(1)
	}

	action := args[0]
	subArgs := args[1:]

	switch action {
	case "register":
		sourceRegister(ctx, cfg, subArgs)
	case "list":
		sourceList(ctx, cfg, subArgs)
	case "enable":
		sourceSetEnabled(ctx, cfg, subArgs, true)
	case "disable":
		sourceSetEnabled(ctx, cfg, subArgs, false)
	default:
		fmt.Fprintf(os.Stderr, "unknown source action: %s (supported: register, list, enable, disable)\n", action)
		os.Exit(1)
	}
}

func sourceRegister(ctx context.Context, cfg *config.Config, args []string) {
	fs := flag.NewFlagSet("source register", flag.ExitOnError)
	visibility := fs.String("visibility", "public", "Source visibility (public, private)")
	workspaceID := fs.String("workspace-id", "", "Workspace ID (required for private sources)")
	originURI := fs.String("origin-uri", "", "Origin URI of the source")
	sourceType := fs.String("source-type", "", "Source type (required)")
	license := fs.String("license", "", "License identifier")
	trustTier := fs.String("trust-tier", "unreviewed", "Trust tier")
	refreshPolicy := fs.String("refresh-policy", "", "Refresh policy")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if *sourceType == "" {
		fmt.Fprintln(os.Stderr, "error: -source-type is required")
		os.Exit(1)
	}

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	store := knowledge.NewSourceStore(pool)

	opts := knowledge.RegisterSourceOpts{
		Visibility:    *visibility,
		OriginURI:     *originURI,
		SourceType:    *sourceType,
		License:       *license,
		TrustTier:     *trustTier,
		RefreshPolicy: *refreshPolicy,
	}
	if *workspaceID != "" {
		opts.WorkspaceID = workspaceID
	}

	src, err := store.RegisterSource(ctx, opts)
	if err != nil {
		slog.Error("register source", "error", err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stdout, "source registered: id=%s type=%s visibility=%s\n", src.ID, src.SourceType, src.Visibility)
}

func sourceList(ctx context.Context, cfg *config.Config, args []string) {
	fs := flag.NewFlagSet("source list", flag.ExitOnError)
	visibility := fs.String("visibility", "", "Filter by visibility")
	sourceType := fs.String("source-type", "", "Filter by source type")
	enabledOnly := fs.Bool("enabled-only", false, "Show only enabled sources")
	limit := fs.Int("limit", 0, "Maximum number of results")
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

	store := knowledge.NewSourceStore(pool)

	sources, err := store.ListSources(ctx, knowledge.ListSourcesOpts{
		Visibility:  *visibility,
		SourceType:  *sourceType,
		EnabledOnly: *enabledOnly,
		Limit:       *limit,
	})
	if err != nil {
		slog.Error("list sources", "error", err)
		os.Exit(1)
	}

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tTYPE\tVISIBILITY\tTRUST_TIER\tENABLED\tCREATED_AT")

	for _, src := range sources {
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%t\t%s\n",
			src.ID, src.SourceType, src.Visibility, src.TrustTier,
			src.Enabled, src.CreatedAt.Format(time.RFC3339))
	}

	_ = w.Flush()
}

func sourceSetEnabled(ctx context.Context, cfg *config.Config, args []string, enabled bool) {
	if len(args) == 0 {
		action := "enable"
		if !enabled {
			action = "disable"
		}
		fmt.Fprintf(os.Stderr, "Usage: thirdbrainctl source %s <source-id>\n", action)
		os.Exit(1)
	}

	sourceID := args[0]

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	store := knowledge.NewSourceStore(pool)

	if err := store.UpdateSource(ctx, sourceID, knowledge.UpdateSourceOpts{
		Enabled: &enabled,
	}); err != nil {
		slog.Error("update source", "error", err)
		os.Exit(1)
	}

	action := "enabled"
	if !enabled {
		action = "disabled"
	}
	fmt.Fprintf(os.Stdout, "source %s: %s\n", action, sourceID)
}

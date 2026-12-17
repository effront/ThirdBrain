package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"

	"github.com/effront/ThirdBrain/internal/config"
	"github.com/effront/ThirdBrain/internal/memory"
)

func runFinding(ctx context.Context, cfg *config.Config, args []string) {
	if len(args) == 0 {
		printFindingUsage()
		os.Exit(1)
	}

	subcmd := args[0]
	subArgs := args[1:]

	switch subcmd {
	case "create":
		runFindingCreate(ctx, cfg, subArgs)
	case "triage":
		runFindingTriage(ctx, cfg, subArgs)
	case "list":
		runFindingList(ctx, cfg, subArgs)
	default:
		fmt.Fprintf(os.Stderr, "unknown finding subcommand: %s\n", subcmd)
		printFindingUsage()
		os.Exit(1)
	}
}

func printFindingUsage() {
	fmt.Fprintln(os.Stderr, "Usage: thirdbrainctl finding <subcommand> [flags]")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "Subcommands:")
	fmt.Fprintln(os.Stderr, "  create  -workspace <id> -summary \"...\" [-severity medium] [-engagement <id>]")
	fmt.Fprintln(os.Stderr, "  triage  -status triaged|confirmed|rejected|remediated|archived <finding-id>")
	fmt.Fprintln(os.Stderr, "  list    -workspace <id> [-status ...] [-severity ...] [-limit N]")
}

func runFindingCreate(ctx context.Context, cfg *config.Config, args []string) {
	flagSet := flag.NewFlagSet("finding create", flag.ExitOnError)
	workspaceID := flagSet.String("workspace", "", "Workspace UUID (required)")
	summary := flagSet.String("summary", "", "Finding summary (required)")
	severity := flagSet.String("severity", "", "Severity (critical|high|medium|low|informational)")
	engagementID := flagSet.String("engagement", "", "Engagement UUID (optional)")
	assetID := flagSet.String("asset", "", "Asset UUID (optional)")
	if err := flagSet.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if *workspaceID == "" {
		fmt.Fprintln(os.Stderr, "error: -workspace is required")
		os.Exit(1)
	}
	if *summary == "" {
		fmt.Fprintln(os.Stderr, "error: -summary is required")
		os.Exit(1)
	}

	req := memory.CreateFindingRequest{
		WorkspaceID: *workspaceID,
		Summary:     *summary,
	}
	if *severity != "" {
		req.Severity = severity
	}
	if *engagementID != "" {
		req.EngagementID = engagementID
	}
	if *assetID != "" {
		req.AssetID = assetID
	}

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	store := memory.NewFindingStore(pool)
	finding, err := store.CreateFinding(ctx, cliPrincipalID, req)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	sev := "<none>"
	if finding.Severity != nil {
		sev = *finding.Severity
	}
	fmt.Fprintf(os.Stdout, "Finding created:\n  ID:       %s\n  Status:   %s\n  Severity: %s\n  Summary:  %s\n",
		finding.ID, finding.Status, sev, finding.Summary)
}

func runFindingTriage(ctx context.Context, cfg *config.Config, args []string) {
	flagSet := flag.NewFlagSet("finding triage", flag.ExitOnError)
	status := flagSet.String("status", "", "New status (triaged|confirmed|rejected|remediated|archived)")
	if err := flagSet.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	findingID := flagSet.Arg(0)
	if findingID == "" {
		fmt.Fprintln(os.Stderr, "error: finding-id argument is required")
		os.Exit(1)
	}
	if *status == "" {
		fmt.Fprintln(os.Stderr, "error: -status is required")
		os.Exit(1)
	}

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	store := memory.NewFindingStore(pool)
	finding, err := store.TriageFinding(ctx, cliPrincipalID, findingID, *status)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stdout, "Finding %s transitioned to %s\n", finding.ID, finding.Status)
}

func runFindingList(ctx context.Context, cfg *config.Config, args []string) {
	flagSet := flag.NewFlagSet("finding list", flag.ExitOnError)
	workspaceID := flagSet.String("workspace", "", "Workspace UUID (required)")
	statusFilter := flagSet.String("status", "", "Filter by status (comma-separated)")
	severityFilter := flagSet.String("severity", "", "Filter by severity (comma-separated)")
	limit := flagSet.Int("limit", 20, "Max results")
	cursor := flagSet.String("cursor", "", "Pagination cursor")
	if err := flagSet.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if *workspaceID == "" {
		fmt.Fprintln(os.Stderr, "error: -workspace is required")
		os.Exit(1)
	}

	var filters memory.FindingFilters
	if *statusFilter != "" {
		filters.Status = splitCSV(*statusFilter)
	}
	if *severityFilter != "" {
		filters.Severity = splitCSV(*severityFilter)
	}

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	store := memory.NewFindingStore(pool)
	findings, nextCursor, err := store.ListFindings(ctx, *workspaceID, filters, *limit, *cursor)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if len(findings) == 0 {
		fmt.Fprintln(os.Stdout, "No findings found.")
		return
	}

	for _, f := range findings {
		sev := "<none>"
		if f.Severity != nil {
			sev = *f.Severity
		}
		fmt.Fprintf(os.Stdout, "%s  status=%s severity=%s\n  %s\n\n",
			f.ID, f.Status, sev, f.Summary)
	}

	fmt.Fprintf(os.Stdout, "Listed %d findings.\n", len(findings))
	if nextCursor != "" {
		fmt.Fprintf(os.Stdout, "Next cursor: %s\n", nextCursor)
	}
}

func splitCSV(val string) []string {
	var result []string
	for _, s := range strings.Split(val, ",") {
		s = strings.TrimSpace(s)
		if s != "" {
			result = append(result, s)
		}
	}
	return result
}

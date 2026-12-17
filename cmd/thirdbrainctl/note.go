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

const cliPrincipalID = "00000000-0000-0000-0000-000000000002"

func runNote(ctx context.Context, cfg *config.Config, args []string) {
	if len(args) == 0 {
		printNoteUsage()
		os.Exit(1)
	}

	subcmd := args[0]
	subArgs := args[1:]

	switch subcmd {
	case "review":
		runNoteReview(ctx, cfg, subArgs)
	case "list":
		runNoteList(ctx, cfg, subArgs)
	case "tombstone":
		runNoteTombstone(ctx, cfg, subArgs)
	default:
		fmt.Fprintf(os.Stderr, "unknown note subcommand: %s\n", subcmd)
		printNoteUsage()
		os.Exit(1)
	}
}

func printNoteUsage() {
	fmt.Fprintln(os.Stderr, "Usage: thirdbrainctl note <subcommand> [flags]")
	fmt.Fprintln(os.Stderr, "")
	fmt.Fprintln(os.Stderr, "Subcommands:")
	fmt.Fprintln(os.Stderr, "  review    -status reviewed|unreviewed <note-id>")
	fmt.Fprintln(os.Stderr, "  list      -workspace <id> [-unreviewed] [-limit N]")
	fmt.Fprintln(os.Stderr, "  tombstone <note-id>")
}

func runNoteReview(ctx context.Context, cfg *config.Config, args []string) {
	flagSet := flag.NewFlagSet("note review", flag.ExitOnError)
	status := flagSet.String("status", "", "Review status (reviewed|unreviewed)")
	if err := flagSet.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	noteID := flagSet.Arg(0)
	if noteID == "" {
		fmt.Fprintln(os.Stderr, "error: note-id argument is required")
		os.Exit(1)
	}
	if *status == "" {
		fmt.Fprintln(os.Stderr, "error: -status is required (reviewed|unreviewed)")
		os.Exit(1)
	}

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	store := memory.NewNoteStore(pool)
	if err := store.ReviewNote(ctx, noteID, *status); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stdout, "Note %s review_status set to %s\n", noteID, *status)
}

func runNoteList(ctx context.Context, cfg *config.Config, args []string) {
	flagSet := flag.NewFlagSet("note list", flag.ExitOnError)
	workspaceID := flagSet.String("workspace", "", "Workspace UUID (required)")
	unreviewed := flagSet.Bool("unreviewed", false, "Include unreviewed agent notes")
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

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	store := memory.NewNoteStore(pool)
	notes, nextCursor, err := store.ListNotes(ctx, *workspaceID, *unreviewed, *limit, *cursor)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if len(notes) == 0 {
		fmt.Fprintln(os.Stdout, "No notes found.")
		return
	}

	for _, n := range notes {
		bodyPreview := n.Body
		if len(bodyPreview) > 80 {
			bodyPreview = bodyPreview[:80] + "..."
		}
		bodyPreview = strings.ReplaceAll(bodyPreview, "\n", " ")

		fmt.Fprintf(os.Stdout, "%s  [%s] author=%s kind=%s review=%s trust=%s\n  %s\n\n",
			n.ID, n.State, n.Author, n.AuthorKind, n.ReviewStatus, n.TrustTier, bodyPreview)
	}

	fmt.Fprintf(os.Stdout, "Listed %d notes.\n", len(notes))
	if nextCursor != "" {
		fmt.Fprintf(os.Stdout, "Next cursor: %s\n", nextCursor)
	}
}

func runNoteTombstone(ctx context.Context, cfg *config.Config, args []string) {
	flagSet := flag.NewFlagSet("note tombstone", flag.ExitOnError)
	if err := flagSet.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	noteID := flagSet.Arg(0)
	if noteID == "" {
		fmt.Fprintln(os.Stderr, "error: note-id argument is required")
		os.Exit(1)
	}

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	store := memory.NewNoteStore(pool)
	if err := store.TombstoneNote(ctx, cliPrincipalID, noteID); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stdout, "Note %s tombstoned.\n", noteID)
}

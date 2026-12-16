package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/effront/ThirdBrain/internal/config"
)

func runGrant(ctx context.Context, cfg *config.Config, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: thirdbrainctl grant <create|revoke|list> [flags]")
		os.Exit(1)
	}

	action := args[0]
	subArgs := args[1:]

	switch action {
	case "create":
		grantCreate(ctx, cfg, subArgs)
	case "revoke":
		grantRevoke(ctx, cfg, subArgs)
	case "list":
		grantList(ctx, cfg, subArgs)
	default:
		fmt.Fprintf(os.Stderr, "unknown grant action: %s (supported: create, revoke, list)\n", action)
		os.Exit(1)
	}
}

func grantCreate(ctx context.Context, cfg *config.Config, args []string) {
	fs := flag.NewFlagSet("grant create", flag.ExitOnError)
	principalID := fs.String("principal", "", "Principal UUID (required)")
	workspaceID := fs.String("workspace", "", "Workspace UUID (required)")
	role := fs.String("role", "", "Role name (required)")
	scopesStr := fs.String("scopes", "", "Comma-separated scopes")
	expiry := fs.String("expiry", "", "Expiry duration (e.g. 24h, 720h)")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if *principalID == "" || *workspaceID == "" || *role == "" {
		fmt.Fprintln(os.Stderr, "error: -principal, -workspace, and -role are required")
		os.Exit(1)
	}

	var scopes []string
	if *scopesStr != "" {
		for _, s := range strings.Split(*scopesStr, ",") {
			trimmed := strings.TrimSpace(s)
			if trimmed != "" {
				scopes = append(scopes, trimmed)
			}
		}
	}

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	var expiresAt *time.Time
	if *expiry != "" {
		d, err := time.ParseDuration(*expiry)
		if err != nil {
			slog.Error("parse expiry duration", "error", err)
			os.Exit(1)
		}
		t := time.Now().Add(d)
		expiresAt = &t
	}

	var id string
	err = pool.QueryRow(ctx,
		"INSERT INTO grants (principal_id, workspace_id, role, scopes, expiry) VALUES ($1, $2, $3, $4, $5) RETURNING id",
		*principalID, *workspaceID, *role, scopes, expiresAt,
	).Scan(&id)
	if err != nil {
		slog.Error("create grant", "error", err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stdout, "grant created: id=%s principal=%s workspace=%s role=%s\n",
		id, *principalID, *workspaceID, *role)
}

func grantRevoke(ctx context.Context, cfg *config.Config, args []string) {
	fs := flag.NewFlagSet("grant revoke", flag.ExitOnError)
	grantID := fs.String("id", "", "Grant UUID to revoke (required)")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if *grantID == "" {
		fmt.Fprintln(os.Stderr, "error: -id is required")
		os.Exit(1)
	}

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	tag, err := pool.Exec(ctx,
		"UPDATE grants SET revoked_at = now() WHERE id = $1 AND revoked_at IS NULL",
		*grantID,
	)
	if err != nil {
		slog.Error("revoke grant", "error", err)
		os.Exit(1)
	}

	if tag.RowsAffected() == 0 {
		fmt.Fprintln(os.Stderr, "no active grant found with that ID")
		os.Exit(1)
	}

	fmt.Fprintf(os.Stdout, "grant revoked: id=%s\n", *grantID)
}

func grantList(ctx context.Context, cfg *config.Config, args []string) {
	fs := flag.NewFlagSet("grant list", flag.ExitOnError)
	workspaceID := fs.String("workspace", "", "Filter by workspace UUID")
	principalID := fs.String("principal", "", "Filter by principal UUID")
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

	query := "SELECT id, principal_id, workspace_id, role, scopes, expiry, revoked_at, created_at FROM grants WHERE true"
	queryArgs := []any{}
	argIdx := 1

	if *workspaceID != "" {
		query += fmt.Sprintf(" AND workspace_id = $%d", argIdx)
		queryArgs = append(queryArgs, *workspaceID)
		argIdx++
	}
	if *principalID != "" {
		query += fmt.Sprintf(" AND principal_id = $%d", argIdx)
		queryArgs = append(queryArgs, *principalID)
		argIdx++
	}
	_ = argIdx

	query += " ORDER BY created_at"

	// codacy:ignore -- dynamic SQL uses only $N placeholders, never user strings
	rows, err := pool.Query(ctx, query, queryArgs...)
	if err != nil {
		slog.Error("list grants", "error", err)
		os.Exit(1)
	}
	defer rows.Close()

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tPRINCIPAL\tWORKSPACE\tROLE\tSCOPES\tEXPIRES_AT\tREVOKED_AT\tCREATED_AT")

	for rows.Next() {
		var (
			id, principalID, workspaceID, role string
			scopes                             []string
			expiresAt, revokedAt               *time.Time
			createdAt                          time.Time
		)
		if err := rows.Scan(&id, &principalID, &workspaceID, &role, &scopes, &expiresAt, &revokedAt, &createdAt); err != nil {
			slog.Error("scan grant", "error", err)
			os.Exit(1)
		}

		expiresStr := "-"
		if expiresAt != nil {
			expiresStr = expiresAt.Format(time.RFC3339)
		}
		revokedStr := "-"
		if revokedAt != nil {
			revokedStr = revokedAt.Format(time.RFC3339)
		}

		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			id, principalID, workspaceID, role,
			strings.Join(scopes, ","),
			expiresStr, revokedStr,
			createdAt.Format(time.RFC3339),
		)
	}
	if err := rows.Err(); err != nil {
		slog.Error("iterate grants", "error", err)
		os.Exit(1)
	}

	_ = w.Flush()
}

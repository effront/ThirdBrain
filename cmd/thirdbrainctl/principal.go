package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"text/tabwriter"
	"time"

	"github.com/effront/ThirdBrain/internal/config"
)

// stdioCredential is the JSON structure written to the credential file.
// The MCP stdio transport reads this file to authenticate.
type stdioCredential struct {
	PrincipalID string `json:"principal_id"`
	Subject     string `json:"subject"`
	Issuer      string `json:"issuer"`
	Secret      string `json:"secret"`
}

func runPrincipal(ctx context.Context, cfg *config.Config, args []string) {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "Usage: thirdbrainctl principal <register|list> [flags]")
		os.Exit(1)
	}

	action := args[0]
	subArgs := args[1:]

	switch action {
	case "register":
		principalRegister(ctx, cfg, subArgs)
	case "list":
		principalList(ctx, cfg, subArgs)
	default:
		fmt.Fprintf(os.Stderr, "unknown principal action: %s (supported: register, list)\n", action)
		os.Exit(1)
	}
}

func principalRegister(ctx context.Context, cfg *config.Config, args []string) {
	fs := flag.NewFlagSet("principal register", flag.ExitOnError)
	subject := fs.String("subject", "", "Principal subject identifier (required)")
	issuer := fs.String("issuer", "", "Issuer identifier (required)")
	credDir := fs.String("cred-dir", ".", "Directory to write the credential file")
	if err := fs.Parse(args); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	if *subject == "" || *issuer == "" {
		fmt.Fprintln(os.Stderr, "error: -subject and -issuer are required")
		os.Exit(1)
	}

	pool, err := connectDB(ctx, cfg)
	if err != nil {
		slog.Error("connect", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	secretBytes := make([]byte, 32)
	if _, err := rand.Read(secretBytes); err != nil {
		slog.Error("generate secret", "error", err)
		os.Exit(1)
	}
	secret := hex.EncodeToString(secretBytes)

	var id string
	err = pool.QueryRow(ctx,
		"INSERT INTO principals (subject, issuer) VALUES ($1, $2) RETURNING id",
		*subject, *issuer,
	).Scan(&id)
	if err != nil {
		slog.Error("register principal", "error", err)
		os.Exit(1)
	}

	// Write the stdio credential file.
	cred := stdioCredential{
		PrincipalID: id,
		Subject:     *subject,
		Issuer:      *issuer,
		Secret:      secret,
	}

	credJSON, err := json.MarshalIndent(cred, "", "  ")
	if err != nil {
		slog.Error("marshal credential", "error", err)
		os.Exit(1)
	}

	credFile := filepath.Join(*credDir, fmt.Sprintf("thirdbrain-%s.json", id))
	if err := os.WriteFile(credFile, credJSON, 0600); err != nil {
		slog.Error("write credential file", "error", err)
		os.Exit(1)
	}

	fmt.Fprintf(os.Stdout, "principal registered: id=%s subject=%s issuer=%s\n", id, *subject, *issuer)
	fmt.Fprintf(os.Stdout, "credential file: %s\n", credFile)
}

func principalList(ctx context.Context, cfg *config.Config, args []string) {
	fs := flag.NewFlagSet("principal list", flag.ExitOnError)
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
		"SELECT id, subject, issuer, created_at FROM principals ORDER BY created_at")
	if err != nil {
		slog.Error("list principals", "error", err)
		os.Exit(1)
	}
	defer rows.Close()

	w := tabwriter.NewWriter(os.Stdout, 0, 4, 2, ' ', 0)
	fmt.Fprintln(w, "ID\tSUBJECT\tISSUER\tCREATED_AT")

	for rows.Next() {
		var id, subject, issuer string
		var createdAt time.Time
		if err := rows.Scan(&id, &subject, &issuer, &createdAt); err != nil {
			slog.Error("scan principal", "error", err)
			os.Exit(1)
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", id, subject, issuer, createdAt.Format(time.RFC3339))
	}
	if err := rows.Err(); err != nil {
		slog.Error("iterate principals", "error", err)
		os.Exit(1)
	}

	_ = w.Flush()
}

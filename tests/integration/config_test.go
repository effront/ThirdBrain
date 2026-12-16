package integration

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/effront/ThirdBrain/internal/config"
)

// TestConfigRedactHidesSecrets validates PRD exit criterion:
// "nenhum secret em logs" - config redaction masks DSN.
func TestConfigRedactHidesSecrets(t *testing.T) {
	cfg := config.Defaults()
	cfg.ResolvedDSN = "postgres://user:supersecret@localhost:5432/thirdbrain"

	redacted := config.Redact(cfg)

	if redacted.ResolvedDSN == cfg.ResolvedDSN {
		t.Error("Redact did not mask ResolvedDSN")
	}
	if redacted.ResolvedDSN != "***" {
		t.Errorf("Redact: ResolvedDSN = %q, want '***'", redacted.ResolvedDSN)
	}

	// Verify the original is not modified.
	if cfg.ResolvedDSN != "postgres://user:supersecret@localhost:5432/thirdbrain" {
		t.Error("Redact modified the original config")
	}

	// Also test the method form.
	methodRedacted := cfg.Redacted()
	if methodRedacted.ResolvedDSN != "***" {
		t.Errorf("cfg.Redacted(): ResolvedDSN = %q, want '***'", methodRedacted.ResolvedDSN)
	}

	// Redact of nil config should not panic.
	empty := config.Redact(nil)
	if empty.ResolvedDSN != "" {
		t.Errorf("Redact(nil): ResolvedDSN = %q, want empty", empty.ResolvedDSN)
	}
}

// TestConfigRejectInvalidOnStartup verifies that Load returns errors
// for configs with missing required fields.
func TestConfigRejectInvalidOnStartup(t *testing.T) {
	dir := t.TempDir()

	tests := []struct {
		name    string
		yaml    string
		wantErr string
	}{
		{
			name:    "invalid profile",
			yaml:    "profile: not-a-real-profile\n",
			wantErr: "profile",
		},
		{
			name:    "oidc without issuer",
			yaml:    "auth:\n  mode: oidc\n",
			wantErr: "auth.issuer",
		},
		{
			name:    "invalid auth mode",
			yaml:    "auth:\n  mode: broken\n",
			wantErr: "auth.mode",
		},
		{
			name:    "mcp path without slash",
			yaml:    "mcp:\n  path: no-slash\n",
			wantErr: "mcp.path",
		},
		{
			name:    "query deadline zero",
			yaml:    "retrieval:\n  query_deadline_ms: 0\n",
			wantErr: "retrieval.query_deadline_ms",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			cfgPath := filepath.Join(dir, tt.name+".yaml")
			if err := os.WriteFile(cfgPath, []byte(tt.yaml), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			_, err := config.Load(context.Background(), cfgPath)
			if err == nil {
				t.Fatal("expected validation error, got nil")
			}
			if !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("error = %q, want it to contain %q", err.Error(), tt.wantErr)
			}
		})
	}
}

// TestConfigDevProfileDefaults verifies that loading with no file
// returns sensible dev defaults.
func TestConfigDevProfileDefaults(t *testing.T) {
	cfg, err := config.Load(context.Background(), "")
	if err != nil {
		t.Fatalf("Load with no file: %v", err)
	}

	if cfg.Profile != config.ProfileDev {
		t.Errorf("Profile = %q, want %q", cfg.Profile, config.ProfileDev)
	}

	if cfg.Auth.Mode != config.AuthModeDev {
		t.Errorf("Auth.Mode = %q, want %q", cfg.Auth.Mode, config.AuthModeDev)
	}

	if cfg.MCP.Transport != "streamable-http" {
		t.Errorf("MCP.Transport = %q, want 'streamable-http'", cfg.MCP.Transport)
	}

	if !strings.HasPrefix(cfg.MCP.Path, "/") {
		t.Errorf("MCP.Path = %q, should start with /", cfg.MCP.Path)
	}

	if cfg.Retrieval.TopKDefault <= 0 {
		t.Errorf("Retrieval.TopKDefault = %d, want > 0", cfg.Retrieval.TopKDefault)
	}

	if cfg.Retrieval.TopKDefault > cfg.Retrieval.TopKMax {
		t.Errorf("TopKDefault (%d) > TopKMax (%d)", cfg.Retrieval.TopKDefault, cfg.Retrieval.TopKMax)
	}

	if cfg.Retrieval.QueryDeadlineMs <= 0 {
		t.Errorf("QueryDeadlineMs = %d, want > 0", cfg.Retrieval.QueryDeadlineMs)
	}

	// Privacy defaults per PRD: no content in logs.
	if cfg.Privacy.LogQueryContent {
		t.Error("Privacy.LogQueryContent should default to false")
	}
	if cfg.Privacy.LogResultContent {
		t.Error("Privacy.LogResultContent should default to false")
	}

	// Memory defaults per PRD: review required, no unreviewed in context.
	if !cfg.Memory.AgentNotes.ReviewRequired {
		t.Error("Memory.AgentNotes.ReviewRequired should default to true")
	}
	if cfg.Memory.AgentNotes.IncludeUnreviewedInContext {
		t.Error("Memory.AgentNotes.IncludeUnreviewedInContext should default to false")
	}
	if cfg.Memory.AgentNotes.AutoPromote {
		t.Error("Memory.AgentNotes.AutoPromote should default to false")
	}
}

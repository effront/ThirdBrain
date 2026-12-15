package config

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadDefaults(t *testing.T) {
	// Load with no file - should produce dev defaults.
	cfg, err := Load(context.Background(), "")
	if err != nil {
		t.Fatalf("Load with no file: %v", err)
	}

	if cfg.Profile != ProfileDev {
		t.Errorf("profile: got %q, want %q", cfg.Profile, ProfileDev)
	}
	if cfg.Auth.Mode != AuthModeDev {
		t.Errorf("auth.mode: got %q, want %q", cfg.Auth.Mode, AuthModeDev)
	}
	if cfg.MCP.Path != "/mcp" {
		t.Errorf("mcp.path: got %q, want %q", cfg.MCP.Path, "/mcp")
	}
	if cfg.MCP.MaxResponseBytes != 32768 {
		t.Errorf("mcp.max_response_bytes: got %d, want 32768", cfg.MCP.MaxResponseBytes)
	}
	if cfg.Retrieval.TopKDefault != 8 {
		t.Errorf("retrieval.top_k_default: got %d, want 8", cfg.Retrieval.TopKDefault)
	}
	if cfg.Retrieval.TopKMax != 20 {
		t.Errorf("retrieval.top_k_max: got %d, want 20", cfg.Retrieval.TopKMax)
	}
	if cfg.Retrieval.QueryDeadlineMs != 3000 {
		t.Errorf("retrieval.query_deadline_ms: got %d, want 3000", cfg.Retrieval.QueryDeadlineMs)
	}
	if cfg.Ingestion.Concurrency != 2 {
		t.Errorf("ingestion.concurrency: got %d, want 2", cfg.Ingestion.Concurrency)
	}
	if cfg.Ingestion.MaxAttempts != 5 {
		t.Errorf("ingestion.max_attempts: got %d, want 5", cfg.Ingestion.MaxAttempts)
	}
	if cfg.Privacy.LogQueryContent {
		t.Error("privacy.log_query_content: expected false")
	}
	if cfg.Privacy.LogResultContent {
		t.Error("privacy.log_result_content: expected false")
	}
	if cfg.Privacy.AuditRetentionDays != 180 {
		t.Errorf("privacy.audit_retention_days: got %d, want 180", cfg.Privacy.AuditRetentionDays)
	}
	if !cfg.Memory.AgentNotes.ReviewRequired {
		t.Error("memory.agent_notes.review_required: expected true")
	}
	if cfg.Memory.AgentNotes.IncludeUnreviewedInContext {
		t.Error("memory.agent_notes.include_unreviewed_in_context: expected false")
	}
	if cfg.Memory.AgentNotes.AutoPromote {
		t.Error("memory.agent_notes.auto_promote: expected false")
	}
}

func TestLoadYAML(t *testing.T) {
	yamlContent := `
profile: production-private
mcp:
  transport: streamable-http
  path: /mcp
  bind: 10.0.0.1:9090
  max_response_bytes: 65536
auth:
  mode: oidc
  issuer: https://idp.example.com
  audience: https://tbs.example.com/mcp
storage:
  postgres_dsn_file: %s
  object_store: s3
retrieval:
  mode: hybrid
  top_k_default: 5
  top_k_max: 15
  embedding_provider: local
  query_deadline_ms: 2000
ingestion:
  concurrency: 4
  max_attempts: 3
  egress: approved_sources_only
privacy:
  log_query_content: false
  log_result_content: false
  audit_retention_days: 90
memory:
  agent_notes:
    review_required: true
    include_unreviewed_in_context: false
    auto_promote: false
`
	// Create a temp DSN file for the secret.
	dsnFile := filepath.Join(t.TempDir(), "dsn")
	if err := os.WriteFile(dsnFile, []byte("postgres://user:pass@db:5432/thirdbrain\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	// Write the YAML config file with the DSN file path.
	yamlPath := filepath.Join(t.TempDir(), "config.yml")
	content := strings.ReplaceAll(yamlContent, "%s", dsnFile)
	if err := os.WriteFile(yamlPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(context.Background(), yamlPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Profile != ProfileProductionPrivate {
		t.Errorf("profile: got %q, want %q", cfg.Profile, ProfileProductionPrivate)
	}
	if cfg.MCP.Bind != "10.0.0.1:9090" {
		t.Errorf("mcp.bind: got %q, want %q", cfg.MCP.Bind, "10.0.0.1:9090")
	}
	if cfg.MCP.MaxResponseBytes != 65536 {
		t.Errorf("mcp.max_response_bytes: got %d, want 65536", cfg.MCP.MaxResponseBytes)
	}
	if cfg.Auth.Mode != AuthModeOIDC {
		t.Errorf("auth.mode: got %q, want %q", cfg.Auth.Mode, AuthModeOIDC)
	}
	if cfg.Auth.Issuer != "https://idp.example.com" {
		t.Errorf("auth.issuer: got %q", cfg.Auth.Issuer)
	}
	if cfg.Auth.Audience != "https://tbs.example.com/mcp" {
		t.Errorf("auth.audience: got %q", cfg.Auth.Audience)
	}
	if cfg.Storage.ObjectStore != "s3" {
		t.Errorf("storage.object_store: got %q, want %q", cfg.Storage.ObjectStore, "s3")
	}
	if cfg.Retrieval.TopKDefault != 5 {
		t.Errorf("retrieval.top_k_default: got %d, want 5", cfg.Retrieval.TopKDefault)
	}
	if cfg.Retrieval.TopKMax != 15 {
		t.Errorf("retrieval.top_k_max: got %d, want 15", cfg.Retrieval.TopKMax)
	}
	if cfg.Retrieval.QueryDeadlineMs != 2000 {
		t.Errorf("retrieval.query_deadline_ms: got %d, want 2000", cfg.Retrieval.QueryDeadlineMs)
	}
	if cfg.Ingestion.Concurrency != 4 {
		t.Errorf("ingestion.concurrency: got %d, want 4", cfg.Ingestion.Concurrency)
	}
	if cfg.Privacy.AuditRetentionDays != 90 {
		t.Errorf("privacy.audit_retention_days: got %d, want 90", cfg.Privacy.AuditRetentionDays)
	}
	if cfg.ResolvedDSN != "postgres://user:pass@db:5432/thirdbrain" {
		t.Errorf("resolved DSN: got %q", cfg.ResolvedDSN)
	}
}

func TestEnvOverride(t *testing.T) {
	// Set an env override for auth mode.
	t.Setenv("THIRDBRAIN_AUTH_MODE", "stdio")

	// Also set credential file so stdio validation passes.
	credFile := filepath.Join(t.TempDir(), "cred")
	if err := os.WriteFile(credFile, []byte("test-credential"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("THIRDBRAIN_AUTH_CREDENTIAL_FILE", credFile)

	cfg, err := Load(context.Background(), "")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Auth.Mode != AuthModeStdio {
		t.Errorf("auth.mode: got %q, want %q", cfg.Auth.Mode, AuthModeStdio)
	}
	if cfg.Auth.CredentialFile != credFile {
		t.Errorf("auth.credential_file: got %q, want %q", cfg.Auth.CredentialFile, credFile)
	}
}

func TestValidateOIDCRequiresIssuer(t *testing.T) {
	cfg := Defaults()
	cfg.Auth.Mode = AuthModeOIDC
	cfg.Auth.Issuer = ""
	cfg.Auth.Audience = "https://tbs.example.com/mcp"

	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected validation error for missing issuer")
	}

	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	found := false
	for _, fe := range ve.Errors {
		if fe.Field == "auth.issuer" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected auth.issuer error, got: %v", ve.Errors)
	}
}

func TestValidateOIDCRequiresAudience(t *testing.T) {
	cfg := Defaults()
	cfg.Auth.Mode = AuthModeOIDC
	cfg.Auth.Issuer = "https://idp.example.com"
	cfg.Auth.Audience = ""

	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected validation error for missing audience")
	}

	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	found := false
	for _, fe := range ve.Errors {
		if fe.Field == "auth.audience" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected auth.audience error, got: %v", ve.Errors)
	}
}

func TestValidateStdioRequiresCredential(t *testing.T) {
	cfg := Defaults()
	cfg.Auth.Mode = AuthModeStdio
	cfg.Auth.CredentialFile = ""

	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected validation error for missing credential_file")
	}

	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	found := false
	for _, fe := range ve.Errors {
		if fe.Field == "auth.credential_file" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected auth.credential_file error, got: %v", ve.Errors)
	}
}

func TestValidateStdioCredentialMustBeReadable(t *testing.T) {
	cfg := Defaults()
	cfg.Auth.Mode = AuthModeStdio
	cfg.Auth.CredentialFile = "/nonexistent/path/to/credential"

	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected validation error for unreadable credential_file")
	}

	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	found := false
	for _, fe := range ve.Errors {
		if fe.Field == "auth.credential_file" && strings.Contains(fe.Message, "not readable") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected auth.credential_file readability error, got: %v", ve.Errors)
	}
}

func TestValidateTopKRange(t *testing.T) {
	cfg := Defaults()
	cfg.Retrieval.TopKDefault = 25
	cfg.Retrieval.TopKMax = 20

	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected validation error for top_k_default > top_k_max")
	}

	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	found := false
	for _, fe := range ve.Errors {
		if fe.Field == "retrieval.top_k_default" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected retrieval.top_k_default error, got: %v", ve.Errors)
	}
}

func TestValidateQueryDeadline(t *testing.T) {
	cfg := Defaults()
	cfg.Retrieval.QueryDeadlineMs = 0

	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected validation error for query_deadline_ms = 0")
	}

	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	found := false
	for _, fe := range ve.Errors {
		if fe.Field == "retrieval.query_deadline_ms" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected retrieval.query_deadline_ms error, got: %v", ve.Errors)
	}
}

func TestValidatePostgresDSNFileRequiredForProduction(t *testing.T) {
	cfg := Defaults()
	cfg.Profile = ProfileProductionPrivate
	cfg.Auth.Mode = AuthModeOIDC
	cfg.Auth.Issuer = "https://idp.example.com"
	cfg.Auth.Audience = "https://tbs.example.com/mcp"
	cfg.Storage.PostgresDSNFile = ""

	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected validation error for missing postgres_dsn_file in production")
	}

	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	found := false
	for _, fe := range ve.Errors {
		if fe.Field == "storage.postgres_dsn_file" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected storage.postgres_dsn_file error, got: %v", ve.Errors)
	}
}

func TestValidateMultipleErrors(t *testing.T) {
	cfg := Defaults()
	cfg.Profile = "invalid"
	cfg.Auth.Mode = "invalid"
	cfg.MCP.Path = "no-slash"
	cfg.Retrieval.TopKDefault = 100
	cfg.Retrieval.TopKMax = 10
	cfg.Retrieval.QueryDeadlineMs = -1

	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected multiple validation errors")
	}

	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	// Should have at least 4 errors: profile, auth.mode, mcp.path, top_k, deadline.
	if len(ve.Errors) < 4 {
		t.Errorf("expected at least 4 errors, got %d: %v", len(ve.Errors), ve.Errors)
	}
}

func TestRedactHidesDSN(t *testing.T) {
	cfg := Defaults()
	cfg.ResolvedDSN = "postgres://user:supersecret@db:5432/thirdbrain"

	redacted := Redact(cfg)

	if redacted.ResolvedDSN != "***" {
		t.Errorf("ResolvedDSN should be redacted, got %q", redacted.ResolvedDSN)
	}

	// Original should be unchanged.
	if cfg.ResolvedDSN != "postgres://user:supersecret@db:5432/thirdbrain" {
		t.Error("original ResolvedDSN was modified")
	}
}

func TestRedactPreservesNonSensitive(t *testing.T) {
	cfg := Defaults()
	cfg.Profile = ProfileProductionPrivate
	cfg.Auth.Issuer = "https://idp.example.com"

	redacted := Redact(cfg)

	if redacted.Profile != ProfileProductionPrivate {
		t.Errorf("profile should be preserved, got %q", redacted.Profile)
	}
	if redacted.Auth.Issuer != "https://idp.example.com" {
		t.Errorf("auth.issuer should be preserved, got %q", redacted.Auth.Issuer)
	}
}

func TestRedactNilConfig(t *testing.T) {
	redacted := Redact(nil)
	if redacted.Profile != "" {
		t.Errorf("nil config should produce zero value, got profile %q", redacted.Profile)
	}
}

func TestSecretsFromFile(t *testing.T) {
	dsn := "postgres://admin:s3cret@prod-db.internal:5432/thirdbrain?sslmode=require"
	dsnFile := filepath.Join(t.TempDir(), "postgres_dsn")
	if err := os.WriteFile(dsnFile, []byte(dsn+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	yamlContent := `
profile: production-private
auth:
  mode: oidc
  issuer: https://idp.example.com
  audience: https://tbs.example.com/mcp
storage:
  postgres_dsn_file: ` + dsnFile + `
`
	yamlPath := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(yamlPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(context.Background(), yamlPath)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.ResolvedDSN != dsn {
		t.Errorf("resolved DSN: got %q, want %q", cfg.ResolvedDSN, dsn)
	}

	// Verify that the DSN file path is preserved.
	if cfg.Storage.PostgresDSNFile != dsnFile {
		t.Errorf("postgres_dsn_file: got %q, want %q", cfg.Storage.PostgresDSNFile, dsnFile)
	}
}

func TestSecretsFromFileEmptyFile(t *testing.T) {
	dsnFile := filepath.Join(t.TempDir(), "empty_dsn")
	if err := os.WriteFile(dsnFile, []byte("   \n"), 0o600); err != nil {
		t.Fatal(err)
	}

	yamlContent := `
profile: production-private
auth:
  mode: oidc
  issuer: https://idp.example.com
  audience: https://tbs.example.com/mcp
storage:
  postgres_dsn_file: ` + dsnFile + `
`
	yamlPath := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(yamlPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := Load(context.Background(), yamlPath)
	if err == nil {
		t.Fatal("expected error for empty DSN file")
	}
	if !strings.Contains(err.Error(), "empty") {
		t.Errorf("expected empty file error, got: %v", err)
	}
}

func TestSecretsFromFileMissing(t *testing.T) {
	yamlContent := `
profile: production-private
auth:
  mode: oidc
  issuer: https://idp.example.com
  audience: https://tbs.example.com/mcp
storage:
  postgres_dsn_file: /nonexistent/path/to/dsn
`
	yamlPath := filepath.Join(t.TempDir(), "config.yml")
	if err := os.WriteFile(yamlPath, []byte(yamlContent), 0o644); err != nil {
		t.Fatal(err)
	}

	_, err := Load(context.Background(), yamlPath)
	if err == nil {
		t.Fatal("expected error for missing DSN file")
	}
	if !strings.Contains(err.Error(), "reading postgres DSN") {
		t.Errorf("expected DSN read error, got: %v", err)
	}
}

func TestEnvOverrideIntFields(t *testing.T) {
	t.Setenv("THIRDBRAIN_RETRIEVAL_TOP_K_DEFAULT", "3")
	t.Setenv("THIRDBRAIN_RETRIEVAL_QUERY_DEADLINE_MS", "5000")
	t.Setenv("THIRDBRAIN_INGESTION_CONCURRENCY", "8")

	cfg, err := Load(context.Background(), "")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Retrieval.TopKDefault != 3 {
		t.Errorf("retrieval.top_k_default: got %d, want 3", cfg.Retrieval.TopKDefault)
	}
	if cfg.Retrieval.QueryDeadlineMs != 5000 {
		t.Errorf("retrieval.query_deadline_ms: got %d, want 5000", cfg.Retrieval.QueryDeadlineMs)
	}
	if cfg.Ingestion.Concurrency != 8 {
		t.Errorf("ingestion.concurrency: got %d, want 8", cfg.Ingestion.Concurrency)
	}
}

func TestEnvOverrideBoolFields(t *testing.T) {
	t.Setenv("THIRDBRAIN_PRIVACY_LOG_QUERY_CONTENT", "true")
	t.Setenv("THIRDBRAIN_MEMORY_AGENT_NOTES_REVIEW_REQUIRED", "false")

	cfg, err := Load(context.Background(), "")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if !cfg.Privacy.LogQueryContent {
		t.Error("privacy.log_query_content: expected true from env override")
	}
	// "false" should not set to true.
	if cfg.Memory.AgentNotes.ReviewRequired {
		t.Error("memory.agent_notes.review_required: expected false from env override")
	}
}

func TestValidateProfileValues(t *testing.T) {
	for _, profile := range []string{ProfileDev, ProfileProductionPrivate, ProfileScaleOut} {
		cfg := Defaults()
		cfg.Profile = profile
		// For non-dev, provide required fields.
		if profile != ProfileDev {
			cfg.Auth.Mode = AuthModeOIDC
			cfg.Auth.Issuer = "https://idp.example.com"
			cfg.Auth.Audience = "https://tbs.example.com/mcp"
			cfg.Storage.PostgresDSNFile = "/run/secrets/dsn"
		}
		err := Validate(cfg)
		if err != nil {
			t.Errorf("profile %q should be valid, got: %v", profile, err)
		}
	}
}

func TestValidateMCPPathMustStartWithSlash(t *testing.T) {
	cfg := Defaults()
	cfg.MCP.Path = "mcp"

	err := Validate(cfg)
	if err == nil {
		t.Fatal("expected validation error for path without /")
	}

	ve, ok := err.(*ValidationError)
	if !ok {
		t.Fatalf("expected *ValidationError, got %T", err)
	}

	found := false
	for _, fe := range ve.Errors {
		if fe.Field == "mcp.path" {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("expected mcp.path error, got: %v", ve.Errors)
	}
}

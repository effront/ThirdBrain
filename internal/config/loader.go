package config

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Load builds a Config by layering: defaults, YAML file (if configPath is
// non-empty), environment variable overrides (THIRDBRAIN_ prefix) and
// file-based secret resolution. It returns a validated Config or the first
// set of errors encountered.
//
// PRD 12.2: "Rejeitar config invalida no startup. Secrets por arquivo/
// mecanismo do runtime; nao expandir strings de config em shell."
func Load(_ context.Context, configPath string) (*Config, error) {
	cfg := Defaults()

	// Layer YAML file.
	if configPath != "" {
		data, err := os.ReadFile(configPath)
		if err != nil {
			return nil, fmt.Errorf("config: reading %s: %w", configPath, err)
		}
		if err := yaml.Unmarshal(data, cfg); err != nil {
			return nil, fmt.Errorf("config: parsing %s: %w", configPath, err)
		}
	}

	// Layer environment overrides for non-secret fields.
	applyEnvOverrides(cfg)

	// Resolve file-based secrets.
	if err := resolveSecrets(cfg); err != nil {
		return nil, err
	}

	// Validate before returning.
	if err := Validate(cfg); err != nil {
		return nil, err
	}

	return cfg, nil
}

// applyEnvOverrides reads THIRDBRAIN_ prefixed environment variables and
// applies them to the Config struct. Only non-secret scalars are overridden
// this way (PRD 12.2: secrets come from files, not env vars).
//
// Mapping uses the struct's yaml tags with underscores as level separators.
// For example THIRDBRAIN_AUTH_MODE maps to Auth.Mode (yaml:"mode" under
// yaml:"auth").
func applyEnvOverrides(cfg *Config) {
	overrides := envOverrideMap()
	for envKey, setter := range overrides {
		if v, ok := os.LookupEnv(envKey); ok {
			setter(cfg, v)
		}
	}
}

// envOverrideMap returns a map of environment variable names to setter
// functions. This explicit map avoids reflection tricks and makes the
// set of supported overrides auditable.
func envOverrideMap() map[string]func(*Config, string) {
	return map[string]func(*Config, string){
		// Profile
		"THIRDBRAIN_PROFILE": func(c *Config, v string) { c.Profile = v },

		// MCP
		"THIRDBRAIN_MCP_TRANSPORT":          func(c *Config, v string) { c.MCP.Transport = v },
		"THIRDBRAIN_MCP_PATH":               func(c *Config, v string) { c.MCP.Path = v },
		"THIRDBRAIN_MCP_BIND":               func(c *Config, v string) { c.MCP.Bind = v },
		"THIRDBRAIN_MCP_MAX_RESPONSE_BYTES": func(c *Config, v string) { c.MCP.MaxResponseBytes = atoi(v, c.MCP.MaxResponseBytes) },

		// Auth (non-secret fields only)
		"THIRDBRAIN_AUTH_MODE":            func(c *Config, v string) { c.Auth.Mode = v },
		"THIRDBRAIN_AUTH_ISSUER":          func(c *Config, v string) { c.Auth.Issuer = v },
		"THIRDBRAIN_AUTH_AUDIENCE":        func(c *Config, v string) { c.Auth.Audience = v },
		"THIRDBRAIN_AUTH_CREDENTIAL_FILE": func(c *Config, v string) { c.Auth.CredentialFile = v },

		// Storage (file path, not the secret itself)
		"THIRDBRAIN_STORAGE_POSTGRES_DSN_FILE": func(c *Config, v string) { c.Storage.PostgresDSNFile = v },
		"THIRDBRAIN_STORAGE_OBJECT_STORE":      func(c *Config, v string) { c.Storage.ObjectStore = v },

		// Retrieval
		"THIRDBRAIN_RETRIEVAL_MODE":               func(c *Config, v string) { c.Retrieval.Mode = v },
		"THIRDBRAIN_RETRIEVAL_TOP_K_DEFAULT":      func(c *Config, v string) { c.Retrieval.TopKDefault = atoi(v, c.Retrieval.TopKDefault) },
		"THIRDBRAIN_RETRIEVAL_TOP_K_MAX":          func(c *Config, v string) { c.Retrieval.TopKMax = atoi(v, c.Retrieval.TopKMax) },
		"THIRDBRAIN_RETRIEVAL_EMBEDDING_PROVIDER": func(c *Config, v string) { c.Retrieval.EmbeddingProvider = v },
		"THIRDBRAIN_RETRIEVAL_QUERY_DEADLINE_MS":  func(c *Config, v string) { c.Retrieval.QueryDeadlineMs = atoi(v, c.Retrieval.QueryDeadlineMs) },

		// Ingestion
		"THIRDBRAIN_INGESTION_CONCURRENCY":  func(c *Config, v string) { c.Ingestion.Concurrency = atoi(v, c.Ingestion.Concurrency) },
		"THIRDBRAIN_INGESTION_MAX_ATTEMPTS": func(c *Config, v string) { c.Ingestion.MaxAttempts = atoi(v, c.Ingestion.MaxAttempts) },
		"THIRDBRAIN_INGESTION_EGRESS":       func(c *Config, v string) { c.Ingestion.Egress = v },

		// Privacy
		"THIRDBRAIN_PRIVACY_LOG_QUERY_CONTENT":    func(c *Config, v string) { c.Privacy.LogQueryContent = parseBool(v) },
		"THIRDBRAIN_PRIVACY_LOG_RESULT_CONTENT":   func(c *Config, v string) { c.Privacy.LogResultContent = parseBool(v) },
		"THIRDBRAIN_PRIVACY_AUDIT_RETENTION_DAYS": func(c *Config, v string) { c.Privacy.AuditRetentionDays = atoi(v, c.Privacy.AuditRetentionDays) },

		// Memory - agent notes
		"THIRDBRAIN_MEMORY_AGENT_NOTES_REVIEW_REQUIRED":               func(c *Config, v string) { c.Memory.AgentNotes.ReviewRequired = parseBool(v) },
		"THIRDBRAIN_MEMORY_AGENT_NOTES_INCLUDE_UNREVIEWED_IN_CONTEXT": func(c *Config, v string) { c.Memory.AgentNotes.IncludeUnreviewedInContext = parseBool(v) },
		"THIRDBRAIN_MEMORY_AGENT_NOTES_AUTO_PROMOTE":                  func(c *Config, v string) { c.Memory.AgentNotes.AutoPromote = parseBool(v) },
	}
}

// resolveSecrets reads file-based secrets referenced by the config.
// PRD 12.2: secrets come from files or runtime mechanisms, never from
// shell expansion of config strings or plain env vars.
func resolveSecrets(cfg *Config) error {
	if cfg.Storage.PostgresDSNFile != "" {
		dsn, err := readSecretFile(cfg.Storage.PostgresDSNFile)
		if err != nil {
			return fmt.Errorf("config: reading postgres DSN from %s: %w", cfg.Storage.PostgresDSNFile, err)
		}
		cfg.ResolvedDSN = dsn
	}
	return nil
}

// readSecretFile reads a secret from the given file path, trims whitespace,
// and validates that the content is non-empty.
func readSecretFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	secret := strings.TrimSpace(string(data))
	if secret == "" {
		return "", fmt.Errorf("secret file %s is empty", path)
	}
	return secret, nil
}

// atoi parses s as an int, returning fallback on failure.
func atoi(s string, fallback int) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return fallback
	}
	return n
}

// parseBool interprets common boolean string representations.
func parseBool(s string) bool {
	lower := strings.ToLower(strings.TrimSpace(s))
	return lower == "true" || lower == "1" || lower == "yes"
}

// Redacted returns a redacted copy of the Config suitable for structured
// logging. See redact.go for the implementation.
//
// This is a convenience method so callers can write cfg.Redacted().
func (c *Config) Redacted() Config {
	return Redact(c)
}

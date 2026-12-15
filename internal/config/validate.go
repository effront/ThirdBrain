package config

import (
	"fmt"
	"os"
	"strings"
)

// ValidationError collects all validation failures so the operator sees
// every problem at once instead of fixing them one at a time.
// PRD 12.2: "Rejeitar config invalida no startup."
type ValidationError struct {
	Errors []FieldError
}

// FieldError identifies one invalid field by its dotted path.
type FieldError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	var b strings.Builder
	b.WriteString("config: validation failed:\n")
	for _, fe := range e.Errors {
		fmt.Fprintf(&b, "  %s: %s\n", fe.Field, fe.Message)
	}
	return b.String()
}

// Validate checks every field against PRD rules and returns all errors
// at once. Returns nil when the config is valid.
func Validate(cfg *Config) error {
	var errs []FieldError

	// Profile (PRD 12.1).
	switch cfg.Profile {
	case ProfileDev, ProfileProductionPrivate, ProfileScaleOut:
		// ok
	default:
		errs = append(errs, FieldError{
			Field:   "profile",
			Message: fmt.Sprintf("must be one of: %s, %s, %s", ProfileDev, ProfileProductionPrivate, ProfileScaleOut),
		})
	}

	// Auth mode (PRD 9.1).
	switch cfg.Auth.Mode {
	case AuthModeOIDC:
		if cfg.Auth.Issuer == "" {
			errs = append(errs, FieldError{
				Field:   "auth.issuer",
				Message: "required when auth.mode is oidc",
			})
		}
		if cfg.Auth.Audience == "" {
			errs = append(errs, FieldError{
				Field:   "auth.audience",
				Message: "required when auth.mode is oidc (PRD E15: audience = canonical MCP resource URI)",
			})
		}
	case AuthModeStdio:
		if cfg.Auth.CredentialFile == "" {
			errs = append(errs, FieldError{
				Field:   "auth.credential_file",
				Message: "required when auth.mode is stdio (PRD 9.1)",
			})
		} else if err := checkFileReadable(cfg.Auth.CredentialFile); err != nil {
			errs = append(errs, FieldError{
				Field:   "auth.credential_file",
				Message: fmt.Sprintf("file not readable: %v", err),
			})
		}
	case AuthModeDev:
		// No additional requirements for dev mode.
	default:
		errs = append(errs, FieldError{
			Field:   "auth.mode",
			Message: fmt.Sprintf("must be one of: %s, %s, %s", AuthModeOIDC, AuthModeStdio, AuthModeDev),
		})
	}

	// MCP path must start with / (PRD 12.2).
	if !strings.HasPrefix(cfg.MCP.Path, "/") {
		errs = append(errs, FieldError{
			Field:   "mcp.path",
			Message: "must start with /",
		})
	}

	// Retrieval top_k range (PRD 12.2).
	if cfg.Retrieval.TopKDefault > cfg.Retrieval.TopKMax {
		errs = append(errs, FieldError{
			Field:   "retrieval.top_k_default",
			Message: fmt.Sprintf("must be <= retrieval.top_k_max (%d > %d)", cfg.Retrieval.TopKDefault, cfg.Retrieval.TopKMax),
		})
	}

	// Query deadline (PRD 9.3, 12.2).
	if cfg.Retrieval.QueryDeadlineMs <= 0 {
		errs = append(errs, FieldError{
			Field:   "retrieval.query_deadline_ms",
			Message: "must be > 0",
		})
	}

	// PostgresDSNFile required for non-dev profiles.
	// Dev profile allows THIRDBRAIN_DEV_DSN env var as a convenience,
	// but production profiles require file-based secrets (PRD 12.2).
	if cfg.Storage.PostgresDSNFile == "" && cfg.Profile != ProfileDev {
		errs = append(errs, FieldError{
			Field:   "storage.postgres_dsn_file",
			Message: "required for non-dev profiles (PRD 12.2: secrets from file)",
		})
	}

	if len(errs) > 0 {
		return &ValidationError{Errors: errs}
	}
	return nil
}

// checkFileReadable verifies that a file exists and is readable.
func checkFileReadable(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	f.Close()
	return nil
}

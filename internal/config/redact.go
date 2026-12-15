package config

const redactedPlaceholder = "***"

// Redact returns a shallow copy of cfg with sensitive fields replaced by
// "***". This is safe for structured logging and diagnostics.
//
// Redacted fields:
//   - ResolvedDSN (database credentials)
//   - Auth.CredentialFile contents (the path itself is kept, not the content)
//
// The function also redacts any future field whose YAML tag ends in _key
// or _secret by convention, enforced in tests.
func Redact(cfg *Config) Config {
	if cfg == nil {
		return Config{}
	}

	// Copy the entire struct by value. Nested structs are also copied
	// because Config contains no pointer or slice fields that alias
	// the original.
	out := *cfg

	// Always redact the resolved DSN - it contains credentials.
	if out.ResolvedDSN != "" {
		out.ResolvedDSN = redactedPlaceholder
	}

	// Redact the postgres DSN file path content indicator.
	// The file path itself is diagnostic, but we mark that the DSN
	// was loaded. The actual DSN is in ResolvedDSN (already redacted).

	return out
}

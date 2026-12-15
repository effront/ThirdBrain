// Package config handles configuration loading, validation and redaction
// for Third Brain Sec. It implements PRD 12.2 (reference config) with
// file-based secret loading and startup-time rejection of invalid config.
package config

// Config is the top-level configuration for Third Brain Sec.
// Every section maps to a PRD 12.2 reference field.
type Config struct {
	// Profile selects the deployment profile (PRD 12.1).
	// Valid values: dev, production-private, scale-out.
	Profile string `yaml:"profile"`

	// MCP transport settings (PRD 12.2, 9.1).
	MCP MCPConfig `yaml:"mcp"`

	// Auth settings (PRD 9.1, 12.2).
	Auth AuthConfig `yaml:"auth"`

	// Storage backend settings (PRD 12.2).
	Storage StorageConfig `yaml:"storage"`

	// Retrieval/RAG parameters (PRD 7.2, 12.2).
	Retrieval RetrievalConfig `yaml:"retrieval"`

	// Ingestion worker settings (PRD 7.1, 12.2).
	Ingestion IngestionConfig `yaml:"ingestion"`

	// Privacy controls (PRD 10.1, 12.2).
	Privacy PrivacyConfig `yaml:"privacy"`

	// Memory subsystem settings (PRD 6.1, 12.2).
	Memory MemoryConfig `yaml:"memory"`

	// ResolvedDSN holds the actual DSN read from PostgresDSNFile.
	// Never serialised to YAML or logs. Populated by Load after
	// reading the secrets file.
	ResolvedDSN string `yaml:"-"`
}

// MCPConfig holds MCP transport settings (PRD 12.2).
type MCPConfig struct {
	// Transport protocol: streamable-http or stdio (PRD 9.1).
	Transport string `yaml:"transport"`

	// Path is the HTTP endpoint path, must start with / (PRD 12.2).
	Path string `yaml:"path"`

	// Bind address or interface name (PRD 12.2).
	Bind string `yaml:"bind"`

	// MaxResponseBytes caps MCP response size (PRD 9.3).
	MaxResponseBytes int `yaml:"max_response_bytes"`
}

// AuthConfig holds authentication settings (PRD 9.1, 12.2).
type AuthConfig struct {
	// Mode selects the authentication mechanism.
	// Valid values: oidc, stdio, dev (PRD 9.1).
	Mode string `yaml:"mode"`

	// Issuer is the OIDC issuer URL. Required when Mode is oidc (PRD 9.1).
	Issuer string `yaml:"issuer"`

	// Audience is the MCP resource URI used as the token audience.
	// Required when Mode is oidc (PRD 12.2, E15).
	Audience string `yaml:"audience"`

	// CredentialFile is the path to the local credential secret file.
	// Required when Mode is stdio (PRD 9.1).
	CredentialFile string `yaml:"credential_file"`
}

// StorageConfig holds persistence backend settings (PRD 12.2).
type StorageConfig struct {
	// PostgresDSNFile is the path to the file containing the Postgres DSN.
	// The DSN itself is never stored in config - only the file path
	// (PRD 12.2: "Secrets por arquivo/mecanismo do runtime").
	PostgresDSNFile string `yaml:"postgres_dsn_file"`

	// ObjectStore selects the object storage backend: private or s3 (PRD 12.2).
	ObjectStore string `yaml:"object_store"`
}

// RetrievalConfig holds hybrid retrieval parameters (PRD 7.2, 12.2).
type RetrievalConfig struct {
	// Mode selects retrieval strategy: hybrid, lexical, semantic (PRD 7.2).
	Mode string `yaml:"mode"`

	// TopKDefault is the default number of results returned (PRD 12.2).
	// Must be <= TopKMax.
	TopKDefault int `yaml:"top_k_default"`

	// TopKMax is the maximum allowed top_k value (PRD 12.2).
	TopKMax int `yaml:"top_k_max"`

	// EmbeddingProvider selects the embedding backend: local (PRD 12.2, ADR-004).
	EmbeddingProvider string `yaml:"embedding_provider"`

	// QueryDeadlineMs is the retrieval deadline in milliseconds (PRD 9.3, 12.2).
	// Must be > 0.
	QueryDeadlineMs int `yaml:"query_deadline_ms"`
}

// IngestionConfig holds ingestion worker settings (PRD 7.1, 12.2).
type IngestionConfig struct {
	// Concurrency is the number of concurrent ingestion workers (PRD 12.2).
	Concurrency int `yaml:"concurrency"`

	// MaxAttempts is the retry limit per ingestion job (PRD 12.2).
	MaxAttempts int `yaml:"max_attempts"`

	// Egress controls outbound network policy: approved_sources_only or unrestricted (PRD 10, 12.2).
	Egress string `yaml:"egress"`
}

// PrivacyConfig holds privacy and audit controls (PRD 10.1, 12.2).
type PrivacyConfig struct {
	// LogQueryContent controls whether query text is included in logs (PRD 12.2).
	// Default false per PRD.
	LogQueryContent bool `yaml:"log_query_content"`

	// LogResultContent controls whether result content is included in logs (PRD 12.2).
	// Default false per PRD.
	LogResultContent bool `yaml:"log_result_content"`

	// AuditRetentionDays is the retention period for audit metadata (PRD 10.1, 12.2).
	AuditRetentionDays int `yaml:"audit_retention_days"`
}

// MemoryConfig holds memory subsystem settings (PRD 6.1, 12.2).
type MemoryConfig struct {
	// AgentNotes controls the trust policy for agent-authored notes (PRD 6.1, E02).
	AgentNotes AgentNotesConfig `yaml:"agent_notes"`
}

// AgentNotesConfig controls the restrictive-by-default policy for
// agent-authored notes (PRD 6.1, E02).
type AgentNotesConfig struct {
	// ReviewRequired forces human review before agent notes become visible.
	// Default true per PRD.
	ReviewRequired bool `yaml:"review_required"`

	// IncludeUnreviewedInContext controls whether unreviewed agent notes
	// appear in get_context responses. Default false per PRD.
	IncludeUnreviewedInContext bool `yaml:"include_unreviewed_in_context"`

	// AutoPromote controls automatic promotion of agent notes.
	// Default false per PRD.
	AutoPromote bool `yaml:"auto_promote"`
}

// Known profiles from PRD 12.1.
const (
	ProfileDev               = "dev"
	ProfileProductionPrivate = "production-private"
	ProfileScaleOut          = "scale-out"
)

// Known auth modes from PRD 9.1.
const (
	AuthModeOIDC  = "oidc"
	AuthModeStdio = "stdio"
	AuthModeDev   = "dev"
)

// Known retrieval modes from PRD 7.2.
const (
	RetrievalModeHybrid   = "hybrid"
	RetrievalModeLexical  = "lexical"
	RetrievalModeSemantic = "semantic"
)

// Defaults returns a Config populated with sensible dev-profile defaults.
// These defaults let the service start locally without a YAML file.
func Defaults() *Config {
	return &Config{
		Profile: ProfileDev,
		MCP: MCPConfig{
			Transport:        "streamable-http",
			Path:             "/mcp",
			Bind:             "127.0.0.1:8080",
			MaxResponseBytes: 32768,
		},
		Auth: AuthConfig{
			Mode: AuthModeDev,
		},
		Storage: StorageConfig{
			ObjectStore: "private",
		},
		Retrieval: RetrievalConfig{
			Mode:              RetrievalModeHybrid,
			TopKDefault:       8,
			TopKMax:           20,
			EmbeddingProvider: "local",
			QueryDeadlineMs:   3000,
		},
		Ingestion: IngestionConfig{
			Concurrency: 2,
			MaxAttempts: 5,
			Egress:      "approved_sources_only",
		},
		Privacy: PrivacyConfig{
			LogQueryContent:    false,
			LogResultContent:   false,
			AuditRetentionDays: 180,
		},
		Memory: MemoryConfig{
			AgentNotes: AgentNotesConfig{
				ReviewRequired:             true,
				IncludeUnreviewedInContext: false,
				AutoPromote:                false,
			},
		},
	}
}

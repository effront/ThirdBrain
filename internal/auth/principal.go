package auth

import "time"

// Role constants for TBS principals.
const (
	RoleAdmin   = "admin"
	RoleAnalyst = "analyst"
	RoleViewer  = "viewer"
	RoleAgent   = "agent"
)

// Standard scope constants.
const (
	ScopeCorpusRead    = "corpus:read"
	ScopeCorpusWrite   = "corpus:write"
	ScopeMemoryRead    = "memory:read"
	ScopeMemoryWrite   = "memory:write"
	ScopeEvidenceRead  = "evidence:read"
	ScopeEvidenceWrite = "evidence:write"
	ScopeAdminAll      = "admin:all"
)

// Principal represents an authenticated identity within TBS.
type Principal struct {
	ID          string
	Subject     string
	Issuer      string
	WorkspaceID string // resolved from grants
	Scopes      []string
	ExpiresAt   time.Time
}

// HasScope reports whether the principal holds the given scope.
func (p *Principal) HasScope(scope string) bool {
	for _, s := range p.Scopes {
		if s == scope {
			return true
		}
	}
	return false
}

// IsExpired reports whether the principal's credentials have expired.
func (p *Principal) IsExpired() bool {
	return !p.ExpiresAt.IsZero() && time.Now().After(p.ExpiresAt)
}

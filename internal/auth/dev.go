package auth

import (
	"context"
	"net/http"
	"time"
)

// DevAuthenticator is an Authenticator that always succeeds with a
// default admin principal. It must only be used in the "dev" profile
// (see PRD 12.1) and never in production.
type DevAuthenticator struct{}

// NewDevAuthenticator returns a DevAuthenticator.
func NewDevAuthenticator() *DevAuthenticator {
	return &DevAuthenticator{}
}

// Authenticate always returns a fully-privileged dev principal.
func (d *DevAuthenticator) Authenticate(_ context.Context, _ *http.Request) (*Principal, error) {
	return &Principal{
		ID:          "dev-local",
		Subject:     "dev-local",
		Issuer:      "thirdbrain-dev",
		WorkspaceID: "default",
		Scopes: []string{
			ScopeCorpusRead,
			ScopeCorpusWrite,
			ScopeMemoryRead,
			ScopeMemoryWrite,
			ScopeEvidenceRead,
			ScopeEvidenceWrite,
			ScopeAdminAll,
		},
		ExpiresAt: time.Now().Add(24 * time.Hour),
	}, nil
}

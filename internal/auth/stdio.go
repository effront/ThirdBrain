package auth

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"sync"
	"time"
)

// PrincipalResolver resolves a principal from a credential.
// The DB layer will implement this interface.
type PrincipalResolver interface {
	ResolvePrincipal(ctx context.Context, principalID, secret string) (*Principal, error)
	CheckRevocation(ctx context.Context, principalID string) (bool, error)
}

// stdioCredential represents the JSON format of the credential file.
type stdioCredential struct {
	PrincipalID string `json:"principal_id"`
	Secret      string `json:"secret"`
	IssuedAt    string `json:"issued_at"`
}

// cachedPrincipal holds a resolved principal with a TTL.
type cachedPrincipal struct {
	principal  *Principal
	resolvedAt time.Time
}

const cacheTTL = 60 * time.Second

// StdioAuth authenticates stdio connections using a local credential file.
// Credentials are revalidated every call with a maximum 60-second cache.
type StdioAuth struct {
	credentialFile string
	resolver       PrincipalResolver

	mu    sync.Mutex
	cache map[string]*cachedPrincipal // keyed by principal ID
}

// NewStdioAuth creates a StdioAuth that reads credentials from the given file.
// The file must exist and have restricted permissions (0600 or 0400).
func NewStdioAuth(credentialFile string) (*StdioAuth, error) {
	info, err := os.Stat(credentialFile)
	if err != nil {
		return nil, fmt.Errorf("%w: credential file not accessible: %v", ErrCredentialInvalid, err)
	}

	mode := info.Mode().Perm()
	if !isRestrictedPermission(mode) {
		return nil, fmt.Errorf("%w: credential file has insecure permissions %04o (require 0600 or 0400)",
			ErrCredentialInvalid, mode)
	}

	return &StdioAuth{
		credentialFile: credentialFile,
		cache:          make(map[string]*cachedPrincipal),
	}, nil
}

// SetResolver sets the PrincipalResolver used for credential validation.
// This is separated from the constructor to allow wiring after DB init.
func (s *StdioAuth) SetResolver(r PrincipalResolver) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resolver = r
}

// InvalidateCache removes the cached entry for the given principal, used on revocation events.
func (s *StdioAuth) InvalidateCache(principalID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.cache, principalID)
}

// ValidateCredential reads the credential file and resolves the principal.
// Results are cached for at most 60 seconds and invalidated on revocation.
func (s *StdioAuth) ValidateCredential(ctx context.Context) (*Principal, error) {
	cred, err := s.readCredentialFile()
	if err != nil {
		return nil, err
	}

	// Check cache.
	s.mu.Lock()
	cached, ok := s.cache[cred.PrincipalID]
	s.mu.Unlock()

	if ok && time.Since(cached.resolvedAt) < cacheTTL {
		// Even with cache hit, check revocation.
		revoked, err := s.checkRevocation(ctx, cred.PrincipalID)
		if err != nil {
			return nil, fmt.Errorf("%w: revocation check failed", ErrUnauthenticated)
		}
		if revoked {
			s.InvalidateCache(cred.PrincipalID)
			slog.Info("auth: credential revoked", "principal_id", cred.PrincipalID)
			return nil, ErrCredentialRevoked
		}
		if cached.principal.IsExpired() {
			s.InvalidateCache(cred.PrincipalID)
			return nil, ErrTokenExpired
		}
		return cached.principal, nil
	}

	// Resolve from DB.
	principal, err := s.resolvePrincipal(ctx, cred.PrincipalID, cred.Secret)
	if err != nil {
		return nil, err
	}

	// Cache the resolved principal.
	s.mu.Lock()
	s.cache[cred.PrincipalID] = &cachedPrincipal{
		principal:  principal,
		resolvedAt: time.Now(),
	}
	s.mu.Unlock()

	return principal, nil
}

// readCredentialFile reads and parses the credential JSON file.
func (s *StdioAuth) readCredentialFile() (*stdioCredential, error) {
	data, err := os.ReadFile(s.credentialFile)
	if err != nil {
		return nil, fmt.Errorf("%w: cannot read credential file", ErrCredentialInvalid)
	}

	var cred stdioCredential
	if err := json.Unmarshal(data, &cred); err != nil {
		return nil, fmt.Errorf("%w: invalid credential file format", ErrCredentialInvalid)
	}

	if cred.PrincipalID == "" || cred.Secret == "" {
		return nil, fmt.Errorf("%w: credential file missing required fields", ErrCredentialInvalid)
	}

	return &cred, nil
}

// resolvePrincipal delegates to the PrincipalResolver if set.
// Without a resolver, returns a minimal principal for testing/bootstrap.
func (s *StdioAuth) resolvePrincipal(ctx context.Context, principalID, secret string) (*Principal, error) {
	s.mu.Lock()
	resolver := s.resolver
	s.mu.Unlock()

	if resolver == nil {
		// No resolver wired yet - return a placeholder principal for M1 bootstrap.
		slog.Warn("auth: no PrincipalResolver set, returning unresolved principal", "principal_id", principalID)
		return &Principal{
			ID:        principalID,
			Subject:   principalID,
			Issuer:    "stdio",
			ExpiresAt: time.Now().Add(cacheTTL),
		}, nil
	}

	return resolver.ResolvePrincipal(ctx, principalID, secret)
}

// checkRevocation delegates to the PrincipalResolver if set.
func (s *StdioAuth) checkRevocation(ctx context.Context, principalID string) (bool, error) {
	s.mu.Lock()
	resolver := s.resolver
	s.mu.Unlock()

	if resolver == nil {
		return false, nil
	}

	return resolver.CheckRevocation(ctx, principalID)
}

// isRestrictedPermission checks whether a file permission is 0600 or 0400.
func isRestrictedPermission(mode fs.FileMode) bool {
	return mode == 0o600 || mode == 0o400
}

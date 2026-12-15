package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// ---------------------------------------------------------------------------
// Context helpers
// ---------------------------------------------------------------------------

func TestPrincipalFromContext(t *testing.T) {
	p := &Principal{
		ID:      "test-principal",
		Subject: "sub-1",
		Issuer:  "https://issuer.example.com",
		Scopes:  []string{ScopeCorpusRead},
	}
	ctx := WithPrincipal(context.Background(), p)

	got, ok := PrincipalFromContext(ctx)
	if !ok {
		t.Fatal("expected principal in context")
	}
	if got.ID != p.ID {
		t.Errorf("got ID %q, want %q", got.ID, p.ID)
	}
	if got.Subject != p.Subject {
		t.Errorf("got Subject %q, want %q", got.Subject, p.Subject)
	}
}

func TestPrincipalFromContextMissing(t *testing.T) {
	_, ok := PrincipalFromContext(context.Background())
	if ok {
		t.Fatal("expected no principal in empty context")
	}
}

// ---------------------------------------------------------------------------
// Stdio credential auth
// ---------------------------------------------------------------------------

func writeCredentialFile(t *testing.T, dir string, mode os.FileMode) string {
	t.Helper()
	cred := stdioCredential{
		PrincipalID: "test-principal-01",
		Secret:      "s3cret-value",
		IssuedAt:    time.Now().Format(time.RFC3339),
	}
	data, err := json.Marshal(cred)
	if err != nil {
		t.Fatalf("marshal credential: %v", err)
	}
	path := filepath.Join(dir, "credential.json")
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatalf("write credential file: %v", err)
	}
	return path
}

func TestStdioAuthRejectsNoFile(t *testing.T) {
	_, err := NewStdioAuth("/nonexistent/credential.json")
	if err == nil {
		t.Fatal("expected error for nonexistent file")
	}
	if !IsAuthError(err) {
		t.Errorf("expected auth error, got: %v", err)
	}
}

func TestStdioAuthRejectsWrongPermissions(t *testing.T) {
	dir := t.TempDir()
	path := writeCredentialFile(t, dir, 0o644)

	_, err := NewStdioAuth(path)
	if err == nil {
		t.Fatal("expected error for insecure permissions (0644)")
	}
	if !IsAuthError(err) {
		t.Errorf("expected auth error, got: %v", err)
	}
}

func TestStdioAuthAcceptsRestrictedPermissions(t *testing.T) {
	for _, mode := range []os.FileMode{0o600, 0o400} {
		t.Run(fmt.Sprintf("mode_%04o", mode), func(t *testing.T) {
			dir := t.TempDir()
			path := writeCredentialFile(t, dir, mode)

			sa, err := NewStdioAuth(path)
			if err != nil {
				t.Fatalf("unexpected error for mode %04o: %v", mode, err)
			}
			if sa == nil {
				t.Fatal("expected non-nil StdioAuth")
			}
		})
	}
}

func TestStdioAuthValidateCredentialNoResolver(t *testing.T) {
	dir := t.TempDir()
	path := writeCredentialFile(t, dir, 0o600)

	sa, err := NewStdioAuth(path)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// Without a resolver, returns a bootstrap principal.
	p, err := sa.ValidateCredential(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.ID != "test-principal-01" {
		t.Errorf("got principal ID %q, want %q", p.ID, "test-principal-01")
	}
	if p.Issuer != "stdio" {
		t.Errorf("got issuer %q, want %q", p.Issuer, "stdio")
	}
}

// ---------------------------------------------------------------------------
// OIDC validator
// ---------------------------------------------------------------------------

// buildTestJWT constructs a minimal JWT for testing. This is NOT a secure token;
// it is only for unit-testing claim validation logic.
func buildTestJWT(t *testing.T, header map[string]string, claims map[string]interface{}) string {
	t.Helper()

	headerJSON, err := json.Marshal(header)
	if err != nil {
		t.Fatalf("marshal header: %v", err)
	}
	claimsJSON, err := json.Marshal(claims)
	if err != nil {
		t.Fatalf("marshal claims: %v", err)
	}

	h := base64.RawURLEncoding.EncodeToString(headerJSON)
	c := base64.RawURLEncoding.EncodeToString(claimsJSON)
	// Fake signature - M1 does not verify signatures cryptographically.
	sig := base64.RawURLEncoding.EncodeToString([]byte("fake-signature"))

	return h + "." + c + "." + sig
}

func TestOIDCValidatorRejectsExpiredToken(t *testing.T) {
	v, err := NewOIDCValidator("https://issuer.example.com", "https://api.thirdbrain.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	token := buildTestJWT(t,
		map[string]string{"alg": "RS256", "typ": "JWT"},
		map[string]interface{}{
			"iss": "https://issuer.example.com",
			"aud": "https://api.thirdbrain.local",
			"sub": "user-1",
			"exp": time.Now().Add(-1 * time.Hour).Unix(),
		},
	)

	_, err = v.ValidateToken(context.Background(), token)
	if err == nil {
		t.Fatal("expected error for expired token")
	}
	if !IsAuthError(err) {
		t.Errorf("expected auth error, got: %v", err)
	}
}

func TestOIDCValidatorRejectsWrongIssuer(t *testing.T) {
	v, err := NewOIDCValidator("https://issuer.example.com", "https://api.thirdbrain.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	token := buildTestJWT(t,
		map[string]string{"alg": "RS256", "typ": "JWT"},
		map[string]interface{}{
			"iss": "https://wrong-issuer.example.com",
			"aud": "https://api.thirdbrain.local",
			"sub": "user-1",
			"exp": time.Now().Add(1 * time.Hour).Unix(),
		},
	)

	_, err = v.ValidateToken(context.Background(), token)
	if err == nil {
		t.Fatal("expected error for wrong issuer")
	}
	if !IsAuthError(err) {
		t.Errorf("expected auth error, got: %v", err)
	}
}

func TestOIDCValidatorRejectsWrongAudience(t *testing.T) {
	v, err := NewOIDCValidator("https://issuer.example.com", "https://api.thirdbrain.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	token := buildTestJWT(t,
		map[string]string{"alg": "RS256", "typ": "JWT"},
		map[string]interface{}{
			"iss": "https://issuer.example.com",
			"aud": "https://wrong-audience.example.com",
			"sub": "user-1",
			"exp": time.Now().Add(1 * time.Hour).Unix(),
		},
	)

	_, err = v.ValidateToken(context.Background(), token)
	if err == nil {
		t.Fatal("expected error for wrong audience")
	}
	if !IsAuthError(err) {
		t.Errorf("expected auth error, got: %v", err)
	}
}

func TestOIDCValidatorAcceptsValidToken(t *testing.T) {
	v, err := NewOIDCValidator("https://issuer.example.com", "https://api.thirdbrain.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	token := buildTestJWT(t,
		map[string]string{"alg": "RS256", "typ": "JWT"},
		map[string]interface{}{
			"iss":   "https://issuer.example.com",
			"aud":   "https://api.thirdbrain.local",
			"sub":   "user-42",
			"exp":   time.Now().Add(1 * time.Hour).Unix(),
			"scope": "corpus:read memory:read",
		},
	)

	p, err := v.ValidateToken(context.Background(), token)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if p.Subject != "user-42" {
		t.Errorf("got subject %q, want %q", p.Subject, "user-42")
	}
	if len(p.Scopes) != 2 {
		t.Fatalf("got %d scopes, want 2", len(p.Scopes))
	}
	if p.Scopes[0] != ScopeCorpusRead {
		t.Errorf("got scope[0] %q, want %q", p.Scopes[0], ScopeCorpusRead)
	}
}

func TestOIDCValidatorRejectsMalformedToken(t *testing.T) {
	v, err := NewOIDCValidator("https://issuer.example.com", "https://api.thirdbrain.local")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	_, err = v.ValidateToken(context.Background(), "not.a.valid.jwt.at.all")
	if err == nil {
		t.Fatal("expected error for malformed token")
	}
}

// ---------------------------------------------------------------------------
// HTTP middleware
// ---------------------------------------------------------------------------

// mockAuthenticator implements Authenticator for testing.
type mockAuthenticator struct {
	principal *Principal
	err       error
}

func (m *mockAuthenticator) Authenticate(_ context.Context, _ *http.Request) (*Principal, error) {
	return m.principal, m.err
}

func TestRequireAuthMiddleware(t *testing.T) {
	p := &Principal{
		ID:      "mw-principal",
		Subject: "mw-sub",
		Issuer:  "https://issuer.example.com",
	}
	auth := &mockAuthenticator{principal: p}

	var capturedPrincipal *Principal
	handler := RequireAuth(auth)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cp, ok := PrincipalFromContext(r.Context())
		if ok {
			capturedPrincipal = cp
		}
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Errorf("got status %d, want %d", rec.Code, http.StatusOK)
	}
	if capturedPrincipal == nil {
		t.Fatal("expected principal in request context")
	}
	if capturedPrincipal.ID != "mw-principal" {
		t.Errorf("got principal ID %q, want %q", capturedPrincipal.ID, "mw-principal")
	}
}

func TestRequireAuthMiddlewareNoToken(t *testing.T) {
	auth := &mockAuthenticator{err: ErrUnauthenticated}

	handler := RequireAuth(auth)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/api/test", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Errorf("got status %d, want %d", rec.Code, http.StatusUnauthorized)
	}
}

// ---------------------------------------------------------------------------
// Error helpers
// ---------------------------------------------------------------------------

func TestIsAuthError(t *testing.T) {
	authErrors := []error{
		ErrUnauthenticated,
		ErrTokenExpired,
		ErrInvalidIssuer,
		ErrInvalidAudience,
		ErrInvalidSignature,
		ErrCredentialInvalid,
		ErrCredentialRevoked,
		ErrPermissionDenied,
	}
	for _, e := range authErrors {
		if !IsAuthError(e) {
			t.Errorf("IsAuthError(%v) = false, want true", e)
		}
	}

	if IsAuthError(fmt.Errorf("some other error")) {
		t.Error("IsAuthError should return false for non-auth errors")
	}
}

func TestIsAuthErrorWrapped(t *testing.T) {
	wrapped := fmt.Errorf("outer: %w", ErrTokenExpired)
	if !IsAuthError(wrapped) {
		t.Error("IsAuthError should detect wrapped auth errors")
	}
}

// ---------------------------------------------------------------------------
// Principal methods
// ---------------------------------------------------------------------------

func TestPrincipalHasScope(t *testing.T) {
	p := &Principal{Scopes: []string{ScopeCorpusRead, ScopeMemoryWrite}}

	if !p.HasScope(ScopeCorpusRead) {
		t.Error("expected HasScope to return true for corpus:read")
	}
	if p.HasScope(ScopeAdminAll) {
		t.Error("expected HasScope to return false for admin:all")
	}
}

func TestPrincipalIsExpired(t *testing.T) {
	expired := &Principal{ExpiresAt: time.Now().Add(-1 * time.Hour)}
	if !expired.IsExpired() {
		t.Error("expected IsExpired to return true for past expiry")
	}

	valid := &Principal{ExpiresAt: time.Now().Add(1 * time.Hour)}
	if valid.IsExpired() {
		t.Error("expected IsExpired to return false for future expiry")
	}

	zero := &Principal{}
	if zero.IsExpired() {
		t.Error("expected IsExpired to return false for zero time")
	}
}

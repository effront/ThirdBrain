package auth

import (
	"context"
	"log/slog"
	"net/http"
	"strings"
)

// contextKey is an unexported type for context keys in this package.
type contextKey struct{}

// principalKey is the context key for the authenticated Principal.
var principalKey = contextKey{}

// WithPrincipal returns a new context with the given Principal stored in it.
func WithPrincipal(ctx context.Context, p *Principal) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

// PrincipalFromContext extracts the authenticated Principal from ctx.
// Returns the principal and true if present, nil and false otherwise.
func PrincipalFromContext(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(principalKey).(*Principal)
	return p, ok
}

// Authenticator validates a request and returns the authenticated Principal.
type Authenticator interface {
	Authenticate(ctx context.Context, r *http.Request) (*Principal, error)
}

// OIDCAuthenticator adapts OIDCValidator for HTTP Bearer token authentication.
type OIDCAuthenticator struct {
	validator *OIDCValidator
}

// NewOIDCAuthenticator creates an Authenticator that validates Bearer tokens using OIDC.
func NewOIDCAuthenticator(v *OIDCValidator) *OIDCAuthenticator {
	return &OIDCAuthenticator{validator: v}
}

// Authenticate extracts the Bearer token from the Authorization header
// and validates it using the OIDC validator.
func (a *OIDCAuthenticator) Authenticate(ctx context.Context, r *http.Request) (*Principal, error) {
	authHeader := r.Header.Get("Authorization")
	if authHeader == "" {
		return nil, ErrUnauthenticated
	}

	const bearerPrefix = "Bearer "
	if !strings.HasPrefix(authHeader, bearerPrefix) {
		return nil, ErrUnauthenticated
	}

	token := strings.TrimPrefix(authHeader, bearerPrefix)
	if token == "" {
		return nil, ErrUnauthenticated
	}

	return a.validator.ValidateToken(ctx, token)
}

// StdioAuthenticator adapts StdioAuth for use as an Authenticator.
// In stdio mode the credential comes from the local file, not from the HTTP request.
type StdioAuthenticator struct {
	auth *StdioAuth
}

// NewStdioAuthenticator creates an Authenticator backed by StdioAuth.
func NewStdioAuthenticator(s *StdioAuth) *StdioAuthenticator {
	return &StdioAuthenticator{auth: s}
}

// Authenticate validates the stdio credential.
// The HTTP request is not used; authentication is based on the credential file.
func (a *StdioAuthenticator) Authenticate(ctx context.Context, _ *http.Request) (*Principal, error) {
	return a.auth.ValidateCredential(ctx)
}

// RequireAuth returns HTTP middleware that authenticates requests using the
// given Authenticator. Authenticated principals are stored in the request context.
// Unauthenticated requests receive a 401 response with no body detail
// (per PRD s10, never expose FORBIDDEN - use generic error).
func RequireAuth(auth Authenticator) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			principal, err := auth.Authenticate(r.Context(), r)
			if err != nil {
				slog.Info("auth: request rejected", "error", err.Error(), "path", r.URL.Path)
				http.Error(w, `{"error":"unauthenticated"}`, http.StatusUnauthorized)
				return
			}

			ctx := WithPrincipal(r.Context(), principal)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

package auth

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"time"
)

// OIDCValidator validates OIDC/JWT tokens against configured issuer and audience.
// For M1 this validates JWT structure and claims without full JWKS verification;
// signature verification will be added when the JWKS endpoint is wired.
type OIDCValidator struct {
	issuer   string
	audience string
	jwksURL  string
}

// NewOIDCValidator creates an OIDCValidator for the given issuer and audience.
// The JWKS URL is derived from the issuer's well-known configuration path.
func NewOIDCValidator(issuer, audience string) (*OIDCValidator, error) {
	if issuer == "" {
		return nil, fmt.Errorf("auth: issuer must not be empty")
	}
	if audience == "" {
		return nil, fmt.Errorf("auth: audience must not be empty")
	}
	jwksURL := strings.TrimRight(issuer, "/") + "/.well-known/jwks.json"
	return &OIDCValidator{
		issuer:   issuer,
		audience: audience,
		jwksURL:  jwksURL,
	}, nil
}

// jwtHeader represents the JOSE header of a JWT.
type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
	Kid string `json:"kid"`
}

// jwtClaims represents the standard claims of a JWT relevant for validation.
type jwtClaims struct {
	Issuer    string      `json:"iss"`
	Subject   string      `json:"sub"`
	Audience  jwtAudience `json:"aud"`
	ExpiresAt int64       `json:"exp"`
	IssuedAt  int64       `json:"iat"`
	Scopes    string      `json:"scope"`
}

// jwtAudience handles both string and []string audience claim formats.
type jwtAudience []string

// UnmarshalJSON decodes the audience claim which may be a string or string array.
func (a *jwtAudience) UnmarshalJSON(data []byte) error {
	var single string
	if err := json.Unmarshal(data, &single); err == nil {
		*a = jwtAudience{single}
		return nil
	}
	var multi []string
	if err := json.Unmarshal(data, &multi); err != nil {
		return fmt.Errorf("auth: audience must be string or []string")
	}
	*a = jwtAudience(multi)
	return nil
}

// ValidateToken validates a JWT token string and returns the authenticated Principal.
// For M1, this validates structure, expiry, issuer, and audience claims.
// Signature verification is deferred to M2 when JWKS fetching is implemented.
func (v *OIDCValidator) ValidateToken(ctx context.Context, tokenString string) (*Principal, error) {
	_ = ctx // will be used for JWKS fetch in M2

	parts := strings.Split(tokenString, ".")
	if len(parts) != 3 {
		slog.Warn("auth: malformed JWT - expected 3 parts", "parts", len(parts))
		return nil, fmt.Errorf("%w: malformed token", ErrUnauthenticated)
	}

	// Decode and validate header.
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, fmt.Errorf("%w: invalid header encoding", ErrUnauthenticated)
	}
	var header jwtHeader
	if err := json.Unmarshal(headerBytes, &header); err != nil {
		return nil, fmt.Errorf("%w: invalid header JSON", ErrUnauthenticated)
	}

	// Signature part must be non-empty (presence check; full verification in M2).
	if parts[2] == "" {
		slog.Warn("auth: JWT missing signature")
		return nil, ErrInvalidSignature
	}

	// Decode and validate claims.
	claimsBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, fmt.Errorf("%w: invalid claims encoding", ErrUnauthenticated)
	}
	var claims jwtClaims
	if err := json.Unmarshal(claimsBytes, &claims); err != nil {
		return nil, fmt.Errorf("%w: invalid claims JSON", ErrUnauthenticated)
	}

	// Check expiration.
	if claims.ExpiresAt != 0 && time.Now().Unix() > claims.ExpiresAt {
		slog.Info("auth: token expired", "sub", claims.Subject)
		return nil, ErrTokenExpired
	}

	// Check issuer.
	if claims.Issuer != v.issuer {
		slog.Warn("auth: issuer mismatch", "expected", v.issuer, "got", claims.Issuer)
		return nil, ErrInvalidIssuer
	}

	// Check audience.
	if !audienceContains(claims.Audience, v.audience) {
		slog.Warn("auth: audience mismatch", "expected", v.audience)
		return nil, ErrInvalidAudience
	}

	// Parse scopes from space-delimited scope claim.
	var scopes []string
	if claims.Scopes != "" {
		scopes = strings.Fields(claims.Scopes)
	}

	principal := &Principal{
		ID:      claims.Subject,
		Subject: claims.Subject,
		Issuer:  claims.Issuer,
		Scopes:  scopes,
	}
	if claims.ExpiresAt != 0 {
		principal.ExpiresAt = time.Unix(claims.ExpiresAt, 0)
	}
	return principal, nil
}

// audienceContains checks if the target audience is in the audience list.
func audienceContains(audiences jwtAudience, target string) bool {
	for _, a := range audiences {
		if a == target {
			return true
		}
	}
	return false
}

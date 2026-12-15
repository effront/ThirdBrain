package auth

import "errors"

// Sentinel errors for authentication failures.
// ErrPermissionDenied is internal only - never exposed to clients.
// Policy layers MUST translate it to NOT_FOUND per PRD s10.
var (
	ErrUnauthenticated   = errors.New("auth: unauthenticated")
	ErrTokenExpired      = errors.New("auth: token expired")
	ErrInvalidIssuer     = errors.New("auth: invalid issuer")
	ErrInvalidAudience   = errors.New("auth: invalid audience")
	ErrInvalidSignature  = errors.New("auth: invalid signature")
	ErrCredentialInvalid = errors.New("auth: credential invalid")
	ErrCredentialRevoked = errors.New("auth: credential revoked")
	ErrPermissionDenied  = errors.New("auth: permission denied")
)

// IsAuthError reports whether err is one of the package's sentinel auth errors.
func IsAuthError(err error) bool {
	switch {
	case errors.Is(err, ErrUnauthenticated):
		return true
	case errors.Is(err, ErrTokenExpired):
		return true
	case errors.Is(err, ErrInvalidIssuer):
		return true
	case errors.Is(err, ErrInvalidAudience):
		return true
	case errors.Is(err, ErrInvalidSignature):
		return true
	case errors.Is(err, ErrCredentialInvalid):
		return true
	case errors.Is(err, ErrCredentialRevoked):
		return true
	case errors.Is(err, ErrPermissionDenied):
		return true
	default:
		return false
	}
}

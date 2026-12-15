// Package auth implements authentication and authorization for Third Brain Sec.
//
// It supports two modes:
//   - OIDC: OAuth/OIDC token validation with audience-specific checks for remote access.
//   - stdio: local credential file authentication with restricted permissions,
//     per-call revalidation (cache max 60s), and revocation checking.
//
// Design constraints (PRD s9.1):
//   - Revoked or expired credentials yield UNAUTHENTICATED.
//   - FORBIDDEN is never exposed to clients; policy layers translate to NOT_FOUND (PRD s10).
//   - stdio processes never receive DB DSN or admin credentials.
//   - Credential values are never logged; only principal IDs appear in logs.
package auth

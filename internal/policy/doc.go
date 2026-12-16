// Package policy implements the authorization policy engine for Third Brain Sec.
//
// The engine follows a deny-by-default model: if no rule explicitly allows an
// action, the answer is Deny. Anti-enumeration is enforced at every boundary -
// callers never receive FORBIDDEN; both "object not found" and "object without
// grant" return the same NOT_FOUND error to prevent resource enumeration.
//
// Role hierarchy: admin > analyst > viewer. The agent role is scope-restricted.
// Grants carry workspace_id, role, scopes, expiry, and revoked_at.
package policy

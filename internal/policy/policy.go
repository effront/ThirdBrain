package policy

import (
	"context"
	"log/slog"
)

// Decision represents the outcome of a policy evaluation.
type Decision int

const (
	// Deny is the default decision. If no rule explicitly allows, the answer is Deny.
	Deny Decision = iota
	// Allow means the action is explicitly permitted.
	Allow
)

// String returns a human-readable representation of the decision.
func (d Decision) String() string {
	switch d {
	case Allow:
		return "allow"
	default:
		return "deny"
	}
}

// Action represents an operation that can be performed on a resource.
type Action string

const (
	ActionSearch Action = "search"
	ActionRead   Action = "read"
	ActionWrite  Action = "write"
	ActionDelete Action = "delete"
	ActionAdmin  Action = "admin"
)

// Resource identifies the target of an authorization check.
type Resource struct {
	Kind        string
	WorkspaceID string
	ID          string
}

// PrincipalInfo abstracts the authenticated identity so the policy package
// does not depend on internal/auth directly.
type PrincipalInfo interface {
	GetID() string
	GetWorkspaceID() string
	GetScopes() []string
	GetRole() string
	IsExpired() bool
}

// Enforcer is the core policy engine. It evaluates authorization requests
// using a deny-by-default model.
type Enforcer struct {
	logger *slog.Logger
}

// NewEnforcer creates a new Enforcer. If logger is nil a default no-op logger
// is used.
func NewEnforcer(logger *slog.Logger) *Enforcer {
	if logger == nil {
		logger = slog.Default()
	}
	return &Enforcer{logger: logger}
}

// Evaluate checks whether the principal is allowed to perform the action on
// the resource given a set of grants. Deny-by-default: if nothing explicitly
// allows the action, the result is Deny.
func (e *Enforcer) Evaluate(ctx context.Context, principal PrincipalInfo, action Action, resource Resource, grants []Grant) Decision {
	if principal == nil {
		e.logger.DebugContext(ctx, "policy: nil principal, deny")
		return Deny
	}

	// Expired principal is always denied.
	if principal.IsExpired() {
		e.logger.DebugContext(ctx, "policy: expired principal",
			"principal_id", principal.GetID())
		return Deny
	}

	// Filter to active grants only.
	active := FilterActiveGrants(grants)
	if len(active) == 0 {
		e.logger.DebugContext(ctx, "policy: no active grants",
			"principal_id", principal.GetID())
		return Deny
	}

	// Check workspace match and evaluate each active grant.
	for _, g := range active {
		if g.WorkspaceID != resource.WorkspaceID {
			continue
		}

		// Role hierarchy check.
		if !IsRoleAllowed(g.Role, action) {
			continue
		}

		// Scope restriction: if the principal has scopes, the action must
		// be in those scopes.
		if !isScopeAllowed(principal.GetScopes(), action) {
			continue
		}

		e.logger.DebugContext(ctx, "policy: allow",
			"principal_id", principal.GetID(),
			"action", string(action),
			"resource_id", resource.ID,
			"grant_role", g.Role)
		return Allow
	}

	e.logger.DebugContext(ctx, "policy: deny (no matching grant)",
		"principal_id", principal.GetID(),
		"action", string(action),
		"resource_id", resource.ID)
	return Deny
}

// isScopeAllowed checks whether the action is permitted by the principal's
// scopes. If the principal has no scopes (empty list), all actions are allowed
// (scopes are opt-in restrictions). If scopes are present, the action string
// must appear in the list.
func isScopeAllowed(scopes []string, action Action) bool {
	if len(scopes) == 0 {
		return true
	}
	a := string(action)
	for _, s := range scopes {
		if s == a {
			return true
		}
	}
	return false
}

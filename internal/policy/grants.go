package policy

import (
	"time"
)

// Role constants define the available roles in the system.
const (
	RoleAdmin   = "admin"
	RoleAnalyst = "analyst"
	RoleViewer  = "viewer"
	RoleAgent   = "agent"
)

// roleHierarchy maps roles to the set of actions they can perform.
// admin > analyst > viewer. Agent role is scope-restricted and handled
// separately.
var roleHierarchy = map[string]map[Action]bool{
	RoleAdmin: {
		ActionSearch: true,
		ActionRead:   true,
		ActionWrite:  true,
		ActionDelete: true,
		ActionAdmin:  true,
	},
	RoleAnalyst: {
		ActionSearch: true,
		ActionRead:   true,
		ActionWrite:  true,
	},
	RoleViewer: {
		ActionSearch: true,
		ActionRead:   true,
	},
	RoleAgent: {
		// Agent permissions are determined entirely by scopes,
		// but the base set allows search and read.
		ActionSearch: true,
		ActionRead:   true,
	},
}

// Grant represents an authorization grant as stored in the database.
type Grant struct {
	WorkspaceID string
	Role        string
	Scopes      []string
	Expiry      time.Time
	RevokedAt   *time.Time
}

// IsExpired reports whether the grant has passed its expiry time.
// A zero expiry means the grant never expires.
func (g Grant) IsExpired() bool {
	if g.Expiry.IsZero() {
		return false
	}
	return time.Now().After(g.Expiry)
}

// IsRevoked reports whether the grant has been revoked.
func (g Grant) IsRevoked() bool {
	return g.RevokedAt != nil
}

// IsActive reports whether the grant is neither expired nor revoked.
func (g Grant) IsActive() bool {
	return !g.IsExpired() && !g.IsRevoked()
}

// EvaluateGrants checks whether any of the given grants allow the specified
// action on the resource. Returns Deny if no grant permits the action
// (deny-by-default).
func EvaluateGrants(grants []Grant, action Action, resource Resource) Decision {
	active := FilterActiveGrants(grants)
	for _, g := range active {
		if g.WorkspaceID != resource.WorkspaceID {
			continue
		}
		if IsRoleAllowed(g.Role, action) {
			return Allow
		}
	}
	return Deny
}

// HasActiveGrant reports whether any grant in the list is active and matches
// the given workspace.
func HasActiveGrant(grants []Grant, workspaceID string) bool {
	for _, g := range grants {
		if g.WorkspaceID == workspaceID && g.IsActive() {
			return true
		}
	}
	return false
}

// FilterActiveGrants returns a new slice containing only grants that are
// neither expired nor revoked.
func FilterActiveGrants(grants []Grant) []Grant {
	result := make([]Grant, 0, len(grants))
	for _, g := range grants {
		if g.IsActive() {
			result = append(result, g)
		}
	}
	return result
}

// IsRoleAllowed checks whether the given role permits the given action
// according to the role hierarchy.
func IsRoleAllowed(role string, action Action) bool {
	perms, ok := roleHierarchy[role]
	if !ok {
		return false
	}
	return perms[action]
}

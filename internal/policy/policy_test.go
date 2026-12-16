package policy

import (
	"context"
	"errors"
	"testing"
	"time"
)

// testPrincipal implements PrincipalInfo for testing.
type testPrincipal struct {
	id          string
	workspaceID string
	scopes      []string
	role        string
	expired     bool
}

func (p *testPrincipal) GetID() string          { return p.id }
func (p *testPrincipal) GetWorkspaceID() string { return p.workspaceID }
func (p *testPrincipal) GetScopes() []string    { return p.scopes }
func (p *testPrincipal) GetRole() string        { return p.role }
func (p *testPrincipal) IsExpired() bool        { return p.expired }

func newTestPrincipal(role, workspace string) *testPrincipal {
	return &testPrincipal{
		id:          "principal-1",
		workspaceID: workspace,
		role:        role,
	}
}

func activeGrant(workspace, role string) Grant {
	return Grant{
		WorkspaceID: workspace,
		Role:        role,
	}
}

func expiredGrant(workspace, role string) Grant {
	past := time.Now().Add(-1 * time.Hour)
	return Grant{
		WorkspaceID: workspace,
		Role:        role,
		Expiry:      past,
	}
}

func revokedGrant(workspace, role string) Grant {
	now := time.Now()
	return Grant{
		WorkspaceID: workspace,
		Role:        role,
		RevokedAt:   &now,
	}
}

func testResource(workspace string) Resource {
	return Resource{
		Kind:        "finding",
		WorkspaceID: workspace,
		ID:          "res-1",
	}
}

// TestDenyByDefault verifies that with no grants, the decision is Deny.
func TestDenyByDefault(t *testing.T) {
	enforcer := NewEnforcer(nil)
	principal := newTestPrincipal(RoleAdmin, "ws-1")
	resource := testResource("ws-1")

	decision := enforcer.Evaluate(context.Background(), principal, ActionRead, resource, nil)
	if decision != Deny {
		t.Errorf("expected Deny with no grants, got %s", decision)
	}

	decision = enforcer.Evaluate(context.Background(), principal, ActionRead, resource, []Grant{})
	if decision != Deny {
		t.Errorf("expected Deny with empty grants, got %s", decision)
	}
}

// TestAdminCanDoEverything verifies that the admin role permits all actions.
func TestAdminCanDoEverything(t *testing.T) {
	enforcer := NewEnforcer(nil)
	principal := newTestPrincipal(RoleAdmin, "ws-1")
	resource := testResource("ws-1")
	grants := []Grant{activeGrant("ws-1", RoleAdmin)}

	actions := []Action{ActionSearch, ActionRead, ActionWrite, ActionDelete, ActionAdmin}
	for _, action := range actions {
		decision := enforcer.Evaluate(context.Background(), principal, action, resource, grants)
		if decision != Allow {
			t.Errorf("admin should be allowed %s, got %s", action, decision)
		}
	}
}

// TestViewerCannotWrite verifies that the viewer role cannot write or delete.
func TestViewerCannotWrite(t *testing.T) {
	enforcer := NewEnforcer(nil)
	principal := newTestPrincipal(RoleViewer, "ws-1")
	resource := testResource("ws-1")
	grants := []Grant{activeGrant("ws-1", RoleViewer)}

	// Viewer can search and read.
	for _, action := range []Action{ActionSearch, ActionRead} {
		decision := enforcer.Evaluate(context.Background(), principal, action, resource, grants)
		if decision != Allow {
			t.Errorf("viewer should be allowed %s, got %s", action, decision)
		}
	}

	// Viewer cannot write, delete, or admin.
	for _, action := range []Action{ActionWrite, ActionDelete, ActionAdmin} {
		decision := enforcer.Evaluate(context.Background(), principal, action, resource, grants)
		if decision != Deny {
			t.Errorf("viewer should be denied %s, got %s", action, decision)
		}
	}
}

// TestExpiredGrantDenied verifies that expired grants result in denial.
func TestExpiredGrantDenied(t *testing.T) {
	enforcer := NewEnforcer(nil)
	principal := newTestPrincipal(RoleAdmin, "ws-1")
	resource := testResource("ws-1")
	grants := []Grant{expiredGrant("ws-1", RoleAdmin)}

	decision := enforcer.Evaluate(context.Background(), principal, ActionRead, resource, grants)
	if decision != Deny {
		t.Errorf("expired grant should result in Deny, got %s", decision)
	}
}

// TestRevokedGrantDenied verifies that revoked grants result in denial.
func TestRevokedGrantDenied(t *testing.T) {
	enforcer := NewEnforcer(nil)
	principal := newTestPrincipal(RoleAdmin, "ws-1")
	resource := testResource("ws-1")
	grants := []Grant{revokedGrant("ws-1", RoleAdmin)}

	decision := enforcer.Evaluate(context.Background(), principal, ActionRead, resource, grants)
	if decision != Deny {
		t.Errorf("revoked grant should result in Deny, got %s", decision)
	}
}

// TestAntiEnumeration verifies that authorization failures return NOT_FOUND,
// not FORBIDDEN, and that errors.Is(err, ErrNotFound) works.
func TestAntiEnumeration(t *testing.T) {
	realErr := errors.New("insufficient permissions")
	wrapped := AntiEnumError(realErr)

	// External callers see "not found".
	if wrapped.Error() != "not found" {
		t.Errorf("expected 'not found', got %q", wrapped.Error())
	}

	// errors.Is matches ErrNotFound.
	if !errors.Is(wrapped, ErrNotFound) {
		t.Error("expected errors.Is(wrapped, ErrNotFound) to be true")
	}

	// Internal code can extract the real reason.
	reason := RealReason(wrapped)
	if reason != realErr {
		t.Errorf("expected real reason %v, got %v", realErr, reason)
	}

	// A nil real reason still returns ErrNotFound.
	nilWrapped := AntiEnumError(nil)
	if !errors.Is(nilWrapped, ErrNotFound) {
		t.Error("nil reason should still match ErrNotFound")
	}
}

// TestScopeRestriction verifies that scope-restricted principals can only
// perform actions listed in their scopes.
func TestScopeRestriction(t *testing.T) {
	enforcer := NewEnforcer(nil)
	resource := testResource("ws-1")
	grants := []Grant{activeGrant("ws-1", RoleAdmin)}

	// Principal with limited scopes (only search and read).
	principal := &testPrincipal{
		id:          "agent-1",
		workspaceID: "ws-1",
		role:        RoleAgent,
		scopes:      []string{"search", "read"},
	}

	// Allowed: search, read.
	for _, action := range []Action{ActionSearch, ActionRead} {
		decision := enforcer.Evaluate(context.Background(), principal, action, resource, grants)
		if decision != Allow {
			t.Errorf("scoped principal should be allowed %s, got %s", action, decision)
		}
	}

	// Denied: write (not in scopes).
	decision := enforcer.Evaluate(context.Background(), principal, ActionWrite, resource, grants)
	if decision != Deny {
		t.Errorf("scoped principal should be denied write, got %s", decision)
	}
}

// TestCrossWorkspaceDenied verifies that cross-workspace access is always denied.
func TestCrossWorkspaceDenied(t *testing.T) {
	enforcer := NewEnforcer(nil)
	we := NewWorkspaceEnforcer(enforcer, nil)
	principal := newTestPrincipal(RoleAdmin, "ws-1")

	err := we.CheckCrossWorkspace(context.Background(), principal, "ws-1", "ws-2")
	if err == nil {
		t.Error("cross-workspace access should return an error")
	}
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("cross-workspace error should be ErrNotFound, got %v", err)
	}
}

// TestFilterActiveGrants verifies that expired and revoked grants are removed.
func TestFilterActiveGrants(t *testing.T) {
	grants := []Grant{
		activeGrant("ws-1", RoleAdmin),
		expiredGrant("ws-1", RoleAnalyst),
		revokedGrant("ws-1", RoleViewer),
		activeGrant("ws-2", RoleViewer),
	}

	active := FilterActiveGrants(grants)
	if len(active) != 2 {
		t.Fatalf("expected 2 active grants, got %d", len(active))
	}

	// Verify the active grants are the right ones.
	if active[0].Role != RoleAdmin || active[0].WorkspaceID != "ws-1" {
		t.Errorf("first active grant should be admin/ws-1, got %s/%s",
			active[0].Role, active[0].WorkspaceID)
	}
	if active[1].Role != RoleViewer || active[1].WorkspaceID != "ws-2" {
		t.Errorf("second active grant should be viewer/ws-2, got %s/%s",
			active[1].Role, active[1].WorkspaceID)
	}
}

// TestRoleHierarchy verifies the admin > analyst > viewer hierarchy.
func TestRoleHierarchy(t *testing.T) {
	tests := []struct {
		role   string
		action Action
		want   bool
	}{
		// Admin can do everything.
		{RoleAdmin, ActionSearch, true},
		{RoleAdmin, ActionRead, true},
		{RoleAdmin, ActionWrite, true},
		{RoleAdmin, ActionDelete, true},
		{RoleAdmin, ActionAdmin, true},
		// Analyst can search, read, write but not delete or admin.
		{RoleAnalyst, ActionSearch, true},
		{RoleAnalyst, ActionRead, true},
		{RoleAnalyst, ActionWrite, true},
		{RoleAnalyst, ActionDelete, false},
		{RoleAnalyst, ActionAdmin, false},
		// Viewer can only search and read.
		{RoleViewer, ActionSearch, true},
		{RoleViewer, ActionRead, true},
		{RoleViewer, ActionWrite, false},
		{RoleViewer, ActionDelete, false},
		{RoleViewer, ActionAdmin, false},
		// Agent base permissions: search and read.
		{RoleAgent, ActionSearch, true},
		{RoleAgent, ActionRead, true},
		{RoleAgent, ActionWrite, false},
		{RoleAgent, ActionDelete, false},
		{RoleAgent, ActionAdmin, false},
		// Unknown role is denied everything.
		{"unknown", ActionRead, false},
	}

	for _, tt := range tests {
		got := IsRoleAllowed(tt.role, tt.action)
		if got != tt.want {
			t.Errorf("IsRoleAllowed(%q, %q) = %v, want %v",
				tt.role, tt.action, got, tt.want)
		}
	}
}

// TestNilPrincipalDenied verifies that a nil principal always results in Deny.
func TestNilPrincipalDenied(t *testing.T) {
	enforcer := NewEnforcer(nil)
	resource := testResource("ws-1")
	grants := []Grant{activeGrant("ws-1", RoleAdmin)}

	decision := enforcer.Evaluate(context.Background(), nil, ActionRead, resource, grants)
	if decision != Deny {
		t.Errorf("nil principal should result in Deny, got %s", decision)
	}
}

// TestExpiredPrincipalDenied verifies that an expired principal is denied.
func TestExpiredPrincipalDenied(t *testing.T) {
	enforcer := NewEnforcer(nil)
	principal := &testPrincipal{
		id:          "principal-1",
		workspaceID: "ws-1",
		role:        RoleAdmin,
		expired:     true,
	}
	resource := testResource("ws-1")
	grants := []Grant{activeGrant("ws-1", RoleAdmin)}

	decision := enforcer.Evaluate(context.Background(), principal, ActionRead, resource, grants)
	if decision != Deny {
		t.Errorf("expired principal should result in Deny, got %s", decision)
	}
}

// TestWorkspaceAccessMismatch verifies workspace mismatch returns ErrNotFound.
func TestWorkspaceAccessMismatch(t *testing.T) {
	enforcer := NewEnforcer(nil)
	we := NewWorkspaceEnforcer(enforcer, nil)
	principal := newTestPrincipal(RoleAdmin, "ws-1")
	grants := []Grant{activeGrant("ws-1", RoleAdmin)}

	err := we.CheckWorkspaceAccess(context.Background(), principal, "ws-2", grants)
	if err == nil {
		t.Error("workspace mismatch should return an error")
	}
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("workspace mismatch error should be ErrNotFound, got %v", err)
	}
}

// TestEvaluateGrantsFunction tests the standalone EvaluateGrants function.
func TestEvaluateGrantsFunction(t *testing.T) {
	resource := testResource("ws-1")

	// Active admin grant allows read.
	grants := []Grant{activeGrant("ws-1", RoleAdmin)}
	if EvaluateGrants(grants, ActionRead, resource) != Allow {
		t.Error("active admin grant should allow read")
	}

	// No grants denies.
	if EvaluateGrants(nil, ActionRead, resource) != Deny {
		t.Error("nil grants should deny")
	}

	// Wrong workspace denies.
	grants = []Grant{activeGrant("ws-2", RoleAdmin)}
	if EvaluateGrants(grants, ActionRead, resource) != Deny {
		t.Error("wrong workspace grant should deny")
	}
}

// TestHasActiveGrant verifies the HasActiveGrant helper.
func TestHasActiveGrant(t *testing.T) {
	grants := []Grant{
		expiredGrant("ws-1", RoleAdmin),
		activeGrant("ws-2", RoleViewer),
	}

	if HasActiveGrant(grants, "ws-1") {
		t.Error("expired grant should not count as active")
	}
	if !HasActiveGrant(grants, "ws-2") {
		t.Error("active grant for ws-2 should be found")
	}
	if HasActiveGrant(grants, "ws-3") {
		t.Error("no grant for ws-3 should not be found")
	}
}

// TestDecisionString verifies the String() method on Decision.
func TestDecisionString(t *testing.T) {
	if Allow.String() != "allow" {
		t.Errorf("Allow.String() = %q, want %q", Allow.String(), "allow")
	}
	if Deny.String() != "deny" {
		t.Errorf("Deny.String() = %q, want %q", Deny.String(), "deny")
	}
}

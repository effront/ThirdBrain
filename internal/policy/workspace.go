package policy

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
)

// Workspace-specific error reasons (internal only, never exposed to callers).
var (
	errNoWorkspaceAccess = errors.New("principal has no active grant for workspace")
	errCrossWorkspace    = errors.New("cross-workspace access is not permitted")
	errWorkspaceMismatch = errors.New("principal workspace does not match target")
)

// WorkspaceEnforcer wraps Enforcer for workspace-scoped operations.
type WorkspaceEnforcer struct {
	enforcer *Enforcer
	logger   *slog.Logger
}

// NewWorkspaceEnforcer creates a new WorkspaceEnforcer.
func NewWorkspaceEnforcer(enforcer *Enforcer, logger *slog.Logger) *WorkspaceEnforcer {
	if logger == nil {
		logger = slog.Default()
	}
	return &WorkspaceEnforcer{
		enforcer: enforcer,
		logger:   logger,
	}
}

// CheckWorkspaceAccess verifies that the principal has access to the specified
// workspace. Returns ErrNotFound (via AntiEnumError) if the principal lacks
// access - never FORBIDDEN.
func (we *WorkspaceEnforcer) CheckWorkspaceAccess(ctx context.Context, principal PrincipalInfo, workspaceID string, grants []Grant) error {
	if principal == nil {
		ConstantTimeNotFound(ctx)
		return AntiEnumError(errors.New("nil principal"))
	}

	if principal.IsExpired() {
		ConstantTimeNotFound(ctx)
		return AntiEnumError(errors.New("expired principal"))
	}

	// Check if the principal's workspace matches.
	if principal.GetWorkspaceID() != workspaceID {
		LogDenial(ctx, we.logger, principal.GetID(), "", workspaceID,
			fmt.Errorf("%w: principal=%s target=%s",
				errWorkspaceMismatch, principal.GetWorkspaceID(), workspaceID))
		ConstantTimeNotFound(ctx)
		return AntiEnumError(errWorkspaceMismatch)
	}

	// Check for an active grant.
	if !HasActiveGrant(grants, workspaceID) {
		LogDenial(ctx, we.logger, principal.GetID(), "", workspaceID, errNoWorkspaceAccess)
		ConstantTimeNotFound(ctx)
		return AntiEnumError(errNoWorkspaceAccess)
	}

	return nil
}

// CheckCrossWorkspace checks whether a principal can access resources across
// workspaces. Currently, cross-workspace access is always denied.
func (we *WorkspaceEnforcer) CheckCrossWorkspace(ctx context.Context, principal PrincipalInfo, fromWS, toWS string) error {
	if principal == nil {
		ConstantTimeNotFound(ctx)
		return AntiEnumError(errors.New("nil principal"))
	}

	// Cross-workspace access is unconditionally denied.
	LogDenial(ctx, we.logger, principal.GetID(), "", toWS,
		fmt.Errorf("%w: from=%s to=%s", errCrossWorkspace, fromWS, toWS))
	ConstantTimeNotFound(ctx)
	return AntiEnumError(errCrossWorkspace)
}

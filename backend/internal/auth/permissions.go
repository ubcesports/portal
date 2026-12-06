package auth

import (
	"context"
	"net/http"
	"slices"
	"strings"
)

// Permission keys granted through roles. Keep in sync with the permissions
// migration and seed; TestPermissionsMatchMigrationAndSeed enforces it.
const (
	PermissionUsersView   = "users.view"
	PermissionUsersUpdate = "users.update"
	PermissionUsersExport = "users.export"

	PermissionMembershipsView   = "memberships.view"
	PermissionMembershipsCreate = "memberships.create"
	PermissionMembershipsDelete = "memberships.delete"

	PermissionMembershipInvitationsView   = "membership_invitations.view"
	PermissionMembershipInvitationsCreate = "membership_invitations.create"
	PermissionMembershipInvitationsDelete = "membership_invitations.delete"

	PermissionExecProfilesUpdate = "exec_profiles.update"

	PermissionAuditLogsView   = "audit_logs.view"
	PermissionAuditLogsExport = "audit_logs.export"

	PermissionAnalyticsView   = "analytics.view"
	PermissionAnalyticsExport = "analytics.export"

	PermissionLoungeSessionsCreate   = "lounge_sessions.create"
	PermissionLoungeSessionsCheckout = "lounge_sessions.checkout"
	PermissionLoungeSessionsView     = "lounge_sessions.view"
	PermissionLoungeStationsUpdate   = "lounge_stations.update"
)

// AllPermissions lists every permission key.
var AllPermissions = []string{
	PermissionUsersView,
	PermissionUsersUpdate,
	PermissionUsersExport,
	PermissionMembershipsView,
	PermissionMembershipsCreate,
	PermissionMembershipsDelete,
	PermissionMembershipInvitationsView,
	PermissionMembershipInvitationsCreate,
	PermissionMembershipInvitationsDelete,
	PermissionExecProfilesUpdate,
	PermissionAuditLogsView,
	PermissionAuditLogsExport,
	PermissionAnalyticsView,
	PermissionAnalyticsExport,
	PermissionLoungeSessionsCreate,
	PermissionLoungeSessionsCheckout,
	PermissionLoungeSessionsView,
	PermissionLoungeStationsUpdate,
}

// PermissionDependencies lists, for each permission, the permissions it needs
// to be usable, e.g. editing users needs seeing them. Saving a role stores them
// so the role editor shows what a role really grants, and EffectivePermissions
// adds them again so rows written another way (seeds, SQL) behave the same.
// Keep in sync with PERMISSION_DEPENDENCIES in the frontend
// (TestPermissionDependenciesMatchFrontend).
var PermissionDependencies = map[string][]string{
	PermissionUsersUpdate: {PermissionUsersView},
	PermissionUsersExport: {PermissionUsersView},

	// Memberships are shown on the user detail page.
	PermissionMembershipsView:   {PermissionUsersView},
	PermissionMembershipsCreate: {PermissionMembershipsView},
	PermissionMembershipsDelete: {PermissionMembershipsView},

	PermissionMembershipInvitationsCreate: {PermissionMembershipInvitationsView},
	PermissionMembershipInvitationsDelete: {PermissionMembershipInvitationsView},

	// Exec display settings are shown on the user detail page.
	PermissionExecProfilesUpdate: {PermissionUsersView},

	PermissionAuditLogsExport: {PermissionAuditLogsView},
	PermissionAnalyticsExport: {PermissionAnalyticsView},
}

// WithDependencies returns keys followed by every permission they depend on,
// directly or through another dependency, without duplicates.
func WithDependencies(keys []string) []string {
	result := make([]string, 0, len(keys))
	seen := make(map[string]struct{}, len(keys))
	var add func(key string)
	add = func(key string) {
		if _, ok := seen[key]; ok {
			return
		}
		seen[key] = struct{}{}
		result = append(result, key)
		for _, dependency := range PermissionDependencies[key] {
			add(dependency)
		}
	}
	for _, key := range keys {
		add(key)
	}
	return result
}

type PermissionLoader interface {
	GetPermissionsForUser(ctx context.Context, userID string) ([]string, error)
}

type permissionsKey struct{}

// permissionSet is the caller's permissions for one request. Admins hold all.
type permissionSet struct {
	admin       bool
	permissions map[string]struct{}
}

func (p *permissionSet) has(permission string) bool {
	if p.admin {
		return true
	}
	_, ok := p.permissions[permission]
	return ok
}

// Requires user to hold this permission through any of their roles. Admins
// bypass the check. Permissions are loaded once per request and cached in the
// context for HasPermission. Use after RequireAuth.
// eg. r.With(auth.RequirePermission(roleRepository, auth.PermissionUsersView)).Get(...)
func RequirePermission(loader PermissionLoader, permission string) func(http.Handler) http.Handler {
	return RequireAnyPermission(loader, permission)
}

// RequireAnyPermission is RequirePermission for a route that more than one
// permission may use, e.g. a PATCH whose fields need different permissions.
// The handler must then check each field with HasPermission.
func RequireAnyPermission(loader PermissionLoader, permissions ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, held, ok := loadPermissions(w, r, loader)
			if !ok {
				return
			}
			if !slices.ContainsFunc(permissions, held.has) {
				writeError(w, http.StatusForbidden, "FORBIDDEN", "Forbidden")
				return
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// LoadPermissions loads the caller's permissions for HasPermission without
// requiring any, for routes that decide access in the handler. Use after RequireAuth.
func LoadPermissions(loader PermissionLoader) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, _, ok := loadPermissions(w, r, loader)
			if !ok {
				return
			}
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

// EffectivePermissions is every permission a user holds, the single rule both
// the API checks and GET /profile use: all permissions for admins, otherwise the
// known keys their roles grant plus those keys' dependencies. Sorted, without
// duplicates.
func EffectivePermissions(systemRole string, granted []string) []string {
	if systemRole == SystemRoleAdmin {
		return slices.Clone(AllPermissions)
	}
	known := make([]string, 0, len(granted))
	for _, permission := range granted {
		if slices.Contains(AllPermissions, permission) {
			known = append(known, permission)
		}
	}
	effective := WithDependencies(known)
	slices.Sort(effective)
	return effective
}

// HasPermission reports whether the caller holds the permission. It returns
// false unless RequirePermission ran earlier in the chain.
func HasPermission(ctx context.Context, permission string) bool {
	permissions, _ := ctx.Value(permissionsKey{}).(*permissionSet)
	return permissions != nil && permissions.has(permission)
}

// CanAccessUser reports whether the caller may see data that belongs to the
// target user: admins can see anyone, everyone else only themself. Pair it with
// HasPermission for routes that viewers with a permission may also read.
func CanAccessUser(ctx context.Context, targetUserID string) bool {
	session := SessionFromContext(ctx)
	if session == nil || session.User == nil {
		return false
	}
	actorUserID, _ := session.User.ID.(string)
	return canAccessUser(actorUserID, systemRole(session.User), targetUserID)
}

func canAccessUser(actorUserID string, actorSystemRole string, targetUserID string) bool {
	if actorSystemRole == SystemRoleAdmin {
		return true
	}
	actorUserID = strings.TrimSpace(actorUserID)
	return actorUserID != "" && strings.EqualFold(actorUserID, strings.TrimSpace(targetUserID))
}

// IsSystemAdmin reports whether the caller is a system admin.
func IsSystemAdmin(ctx context.Context) bool {
	session := SessionFromContext(ctx)
	return session != nil && systemRole(session.User) == SystemRoleAdmin
}

// loadPermissions returns the caller's permissions, reusing the cached set. It
// writes the error response and returns ok=false on failure.
func loadPermissions(
	w http.ResponseWriter,
	r *http.Request,
	loader PermissionLoader,
) (context.Context, *permissionSet, bool) {
	ctx := r.Context()
	if cached, ok := ctx.Value(permissionsKey{}).(*permissionSet); ok {
		return ctx, cached, true
	}

	session := SessionFromContext(ctx)
	if session == nil || session.User == nil {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
		return ctx, nil, false
	}
	userID, ok := session.User.ID.(string)
	if !ok || userID == "" {
		writeError(w, http.StatusUnauthorized, "UNAUTHORIZED", "Unauthorized")
		return ctx, nil, false
	}

	permissions, err := buildPermissionSet(ctx, loader, userID, systemRole(session.User))
	if err != nil {
		writeError(w, http.StatusInternalServerError, "INTERNAL_ERROR", "Unable to verify permissions")
		return ctx, nil, false
	}
	return context.WithValue(ctx, permissionsKey{}, permissions), permissions, true
}

// buildPermissionSet skips the lookup for admins.
func buildPermissionSet(
	ctx context.Context,
	loader PermissionLoader,
	userID string,
	systemRole string,
) (*permissionSet, error) {
	if systemRole == SystemRoleAdmin {
		return &permissionSet{admin: true}, nil
	}

	granted, err := loader.GetPermissionsForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	keys := EffectivePermissions(systemRole, granted)
	permissions := make(map[string]struct{}, len(keys))
	for _, key := range keys {
		permissions[key] = struct{}{}
	}
	return &permissionSet{permissions: permissions}, nil
}

package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

type fakePermissionLoader struct {
	permissions []string
	err         error
	calls       int
}

func (f *fakePermissionLoader) GetPermissionsForUser(context.Context, string) ([]string, error) {
	f.calls++
	return f.permissions, f.err
}

// sqlPermissionValue matches one permission row in a VALUES list: ('users.view').
var sqlPermissionValue = regexp.MustCompile(`\('([a-z_.]+)'\)`)

// permissionsAfterMigrations replays the Up sections of every migration in order:
// keys inserted into permissions, minus keys later deleted from it.
func permissionsAfterMigrations(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob("../../sql/migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(paths)

	insert := regexp.MustCompile(`(?s)INSERT INTO permissions \(permission\)\s*VALUES(.*?);`)
	remove := regexp.MustCompile(`DELETE FROM permissions WHERE permission = '([a-z_.]+)'`)

	present := map[string]bool{}
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		up, _, _ := strings.Cut(string(content), "-- +goose Down")
		for _, block := range insert.FindAllStringSubmatch(up, -1) {
			for _, match := range sqlPermissionValue.FindAllStringSubmatch(block[1], -1) {
				present[match[1]] = true
			}
		}
		for _, match := range remove.FindAllStringSubmatch(up, -1) {
			delete(present, match[1])
		}
	}

	keys := make([]string, 0, len(present))
	for key := range present {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func TestPermissionsMatchMigrationAndSeed(t *testing.T) {
	defined := slices.Clone(AllPermissions)
	slices.Sort(defined)

	if migrated := permissionsAfterMigrations(t); !slices.Equal(migrated, defined) {
		t.Fatalf("permission constants and migrations differ:\n migrations: %v\n code:       %v", migrated, defined)
	}

	content, err := os.ReadFile("../../sql/seeds/permissions.sql")
	if err != nil {
		t.Fatal(err)
	}
	var seeded []string
	for _, match := range sqlPermissionValue.FindAllStringSubmatch(string(content), -1) {
		seeded = append(seeded, match[1])
	}
	slices.Sort(seeded)
	if !slices.Equal(seeded, defined) {
		t.Fatalf("permission constants and the seed differ:\n seed: %v\n code: %v", seeded, defined)
	}
}

func TestPermissionDependenciesAreKnownPermissions(t *testing.T) {
	for permission, dependencies := range PermissionDependencies {
		for _, key := range append([]string{permission}, dependencies...) {
			if !slices.Contains(AllPermissions, key) {
				t.Fatalf("dependency entry %q -> %v uses unknown permission %q", permission, dependencies, key)
			}
		}
	}
}

func TestWithDependenciesAddsIndirectDependenciesOnce(t *testing.T) {
	got := WithDependencies([]string{PermissionMembershipsCreate, PermissionUsersView, PermissionMembershipsDelete})
	want := []string{PermissionMembershipsCreate, PermissionMembershipsView, PermissionUsersView, PermissionMembershipsDelete}
	if !slices.Equal(got, want) {
		t.Fatalf("WithDependencies = %v, want %v", got, want)
	}
	if got := WithDependencies(nil); len(got) != 0 {
		t.Fatalf("WithDependencies(nil) = %v, want empty", got)
	}
}

// The backfill migration spells out every direct and indirect dependency.
func TestDependencyBackfillMatchesCode(t *testing.T) {
	content, err := os.ReadFile("../../sql/migrations/20261201000000_permission_dependencies.sql")
	if err != nil {
		t.Fatal(err)
	}
	var found []string
	for _, match := range regexp.MustCompile(`\('([a-z_.]+)', '([a-z_.]+)'\)`).FindAllStringSubmatch(string(content), -1) {
		found = append(found, match[1]+" -> "+match[2])
	}

	var want []string
	for permission := range PermissionDependencies {
		for _, dependency := range WithDependencies([]string{permission})[1:] {
			want = append(want, permission+" -> "+dependency)
		}
	}
	slices.Sort(found)
	slices.Sort(want)
	if !slices.Equal(found, want) {
		t.Fatalf("backfill migration and PermissionDependencies differ:\n migration: %v\n code:      %v", found, want)
	}
}

func TestBuildPermissionSetAdminHasEveryPermission(t *testing.T) {
	loader := &fakePermissionLoader{}
	permissions, err := buildPermissionSet(context.Background(), loader, "user-id", SystemRoleAdmin)
	if err != nil {
		t.Fatal(err)
	}
	if loader.calls != 0 {
		t.Fatal("expected admin to skip the permission lookup")
	}
	for _, permission := range AllPermissions {
		if !permissions.has(permission) {
			t.Fatalf("expected admin to have %s", permission)
		}
	}
}

func TestBuildPermissionSetUsesRolePermissions(t *testing.T) {
	loader := &fakePermissionLoader{permissions: []string{PermissionUsersView, PermissionAuditLogsView}}
	permissions, err := buildPermissionSet(context.Background(), loader, "user-id", "member")
	if err != nil {
		t.Fatal(err)
	}
	if !permissions.has(PermissionUsersView) || !permissions.has(PermissionAuditLogsView) {
		t.Fatal("expected granted permissions to be present")
	}
	if permissions.has(PermissionUsersUpdate) {
		t.Fatal("expected ungranted permission to be absent")
	}
}

func TestBuildPermissionSetReturnsLoaderError(t *testing.T) {
	want := errors.New("database unavailable")
	if _, err := buildPermissionSet(context.Background(), &fakePermissionLoader{err: want}, "user-id", "member"); !errors.Is(err, want) {
		t.Fatalf("expected loader error, got %v", err)
	}
}

func TestHasPermissionWithoutLoadedPermissions(t *testing.T) {
	if HasPermission(context.Background(), PermissionUsersView) {
		t.Fatal("expected no permissions when none were loaded")
	}
}

func TestHasPermissionReadsContext(t *testing.T) {
	ctx := context.WithValue(context.Background(), permissionsKey{}, &permissionSet{
		permissions: map[string]struct{}{PermissionMembershipsDelete: {}},
	})
	if !HasPermission(ctx, PermissionMembershipsDelete) {
		t.Fatal("expected loaded permission to be present")
	}
	if HasPermission(ctx, PermissionUsersUpdate) {
		t.Fatal("expected unloaded permission to be absent")
	}
}

func TestCanAccessUser(t *testing.T) {
	const self = "3c2b1a09-8765-4321-abcd-0123456789ab"
	const other = "8f0f7a4c-1a2b-4c3d-9e5f-6a7b8c9d0e1f"

	for _, tc := range []struct {
		name   string
		actor  string
		role   string
		target string
		want   bool
	}{
		{"admin can see anyone", other, SystemRoleAdmin, self, true},
		{"member can see themself", self, "member", self, true},
		{"member match ignores case and spaces", self, "member", " 3C2B1A09-8765-4321-ABCD-0123456789AB ", true},
		{"member cannot see another user", other, "member", self, false},
		{"missing actor is denied", "", "member", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := canAccessUser(tc.actor, tc.role, tc.target); got != tc.want {
				t.Fatalf("canAccessUser(%q, %q, %q) = %v, want %v", tc.actor, tc.role, tc.target, got, tc.want)
			}
		})
	}
}

func TestCanAccessUserWithoutSession(t *testing.T) {
	if CanAccessUser(context.Background(), "3c2b1a09-8765-4321-abcd-0123456789ab") {
		t.Fatal("expected no access without a session")
	}
}

// readFrontendPermissions returns permission.types.ts and its PERMISSIONS
// object as constant name -> key, e.g. "UsersView" -> "users.view".
func readFrontendPermissions(t *testing.T) (string, map[string]string) {
	t.Helper()
	content, err := os.ReadFile("../../../frontend/src/lib/types/permission.types.ts")
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`(?s)export const PERMISSIONS = \{(.*?)\} as const`).FindStringSubmatch(string(content))
	if block == nil {
		t.Fatal("PERMISSIONS object not found in permission.types.ts")
	}
	keyByName := map[string]string{}
	for _, match := range regexp.MustCompile(`(\w+): "([a-z_.]+)"`).FindAllStringSubmatch(block[1], -1) {
		keyByName[match[1]] = match[2]
	}
	return string(content), keyByName
}

// The frontend keeps its own copy of the keys to label the role editor and
// gate UI, so it must match too.
func TestPermissionsMatchFrontend(t *testing.T) {
	_, keyByName := readFrontendPermissions(t)
	var found []string
	for _, key := range keyByName {
		found = append(found, key)
	}

	defined := slices.Clone(AllPermissions)
	slices.Sort(found)
	slices.Sort(defined)
	if !slices.Equal(found, defined) {
		t.Fatalf("permission constants and the frontend differ:\n frontend: %v\n code:     %v", found, defined)
	}
}

func TestEffectivePermissionsAdminHasEveryPermission(t *testing.T) {
	got := EffectivePermissions(SystemRoleAdmin, nil)
	if !slices.Equal(got, AllPermissions) {
		t.Fatalf("admin permissions = %v, want all", got)
	}
}

func TestEffectivePermissionsMergesRolesAndDropsUnknownKeys(t *testing.T) {
	got := EffectivePermissions("member", []string{
		PermissionUsersView, PermissionAuditLogsView, PermissionUsersView, "not.a_permission",
	})
	want := []string{PermissionAuditLogsView, PermissionUsersView}
	if !slices.Equal(got, want) {
		t.Fatalf("permissions = %v, want %v", got, want)
	}
}

func TestEffectivePermissionsWithoutRolesIsEmptyNotNil(t *testing.T) {
	if got := EffectivePermissions("member", nil); got == nil || len(got) != 0 {
		t.Fatalf("permissions = %#v, want empty slice", got)
	}
}

func TestPermissionMiddlewaresRejectMissingSession(t *testing.T) {
	loader := &fakePermissionLoader{}
	for name, mw := range map[string]func(http.Handler) http.Handler{
		"LoadPermissions":      LoadPermissions(loader),
		"RequireAnyPermission": RequireAnyPermission(loader, PermissionUsersView),
	} {
		t.Run(name, func(t *testing.T) {
			called := false
			handler := mw(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
			if called || rec.Code != http.StatusUnauthorized {
				t.Fatalf("called=%v status=%d, want handler skipped with 401", called, rec.Code)
			}
		})
	}
}

func TestPermissionDependenciesMatchFrontend(t *testing.T) {
	content, keyByName := readFrontendPermissions(t)

	deps := regexp.MustCompile(`(?s)export const PERMISSION_DEPENDENCIES[^=]*= \{(.*?)\};`).FindStringSubmatch(content)
	if deps == nil {
		t.Fatal("PERMISSION_DEPENDENCIES not found in permission.types.ts")
	}
	found := map[string][]string{}
	for _, entry := range regexp.MustCompile(`\[PERMISSIONS\.(\w+)\]:\s*\[([^\]]*)\]`).FindAllStringSubmatch(deps[1], -1) {
		var dependencies []string
		for _, name := range regexp.MustCompile(`PERMISSIONS\.(\w+)`).FindAllStringSubmatch(entry[2], -1) {
			dependencies = append(dependencies, keyByName[name[1]])
		}
		slices.Sort(dependencies)
		found[keyByName[entry[1]]] = dependencies
	}

	want := map[string][]string{}
	for permission, dependencies := range PermissionDependencies {
		sorted := slices.Clone(dependencies)
		slices.Sort(sorted)
		want[permission] = sorted
	}
	if len(found) != len(want) {
		t.Fatalf("frontend dependencies = %v, want %v", found, want)
	}
	for permission, dependencies := range want {
		if !slices.Equal(found[permission], dependencies) {
			t.Fatalf("frontend dependencies = %v, want %v", found, want)
		}
	}
}

func TestEffectivePermissionsAddsDependencies(t *testing.T) {
	got := EffectivePermissions("member", []string{PermissionMembershipsCreate})
	want := []string{PermissionMembershipsCreate, PermissionMembershipsView, PermissionUsersView}
	if !slices.Equal(got, want) {
		t.Fatalf("permissions = %v, want %v", got, want)
	}
}

// Roles written without the save path (seeds, SQL) still grant dependencies.
func TestBuildPermissionSetAddsDependencies(t *testing.T) {
	loader := &fakePermissionLoader{permissions: []string{PermissionUsersExport}}
	permissions, err := buildPermissionSet(context.Background(), loader, "user-id", "member")
	if err != nil {
		t.Fatal(err)
	}
	if !permissions.has(PermissionUsersView) {
		t.Fatal("users.export should include users.view")
	}
}

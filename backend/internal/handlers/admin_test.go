package handlers

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/ubcesports/memberships/internal/auth"
	"github.com/ubcesports/memberships/internal/database/db"
	"github.com/ubcesports/memberships/internal/dto"
)

func TestParseAdminFiltersForExportIgnoresPagination(t *testing.T) {
	req := httptest.NewRequest(
		http.MethodGet,
		"/admin/users/export?full_name=dip&role=member&group=competitive_team&group=member&is_student=false&limit=invalid",
		nil,
	)

	filters, err := parseAdminUserFilters(req, false)
	if err != nil {
		t.Fatalf("expected valid filters, got %v", err)
	}
	if filters.FullName != "dip" || filters.Role != "member" || len(filters.Groups) != 2 || filters.Groups[0] != "competitive_team" || filters.Groups[1] != "member" {
		t.Fatalf("unexpected filters: %#v", filters)
	}
	if filters.IsStudent == nil || *filters.IsStudent {
		t.Fatalf("expected is_student=false, got %#v", filters.IsStudent)
	}
	if filters.Limit != 0 || filters.Offset != 0 {
		t.Fatalf("expected export pagination to be disabled, got limit=%d offset=%d", filters.Limit, filters.Offset)
	}
}

func TestParseAdminFiltersAcceptsRepeatedMembershipTiers(t *testing.T) {
	first := "2d746a56-c977-49e0-a04c-20504cdb07c0"
	second := "3c2b1a09-8765-4321-abcd-0123456789ab"
	req := httptest.NewRequest(http.MethodGet, "/admin/users?membership_tier_id="+first+"&membership_tier_id="+second, nil)

	filters, err := parseAdminUserFilters(req, true)
	if err != nil {
		t.Fatalf("expected valid filters, got %v", err)
	}
	if len(filters.MembershipTierIDs) != 2 || filters.MembershipTierIDs[0] != first || filters.MembershipTierIDs[1] != second {
		t.Fatalf("unexpected tier filters: %#v", filters.MembershipTierIDs)
	}
}

func TestParseAdminFiltersRejectsInvalidMembershipTier(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/users?membership_tier_id=invalid", nil)

	if _, err := parseAdminUserFilters(req, true); err == nil {
		t.Fatal("expected invalid membership tier error")
	}
}

func TestParseAdminFiltersRejectsInvalidGroup(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/users?group=invalid", nil)

	if _, err := parseAdminUserFilters(req, true); err == nil {
		t.Fatal("expected invalid group error")
	}
}

func TestParseAdminAuditLogFilters(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/admin/audit-logs?actor_name=dip&limit=10&offset=20", nil)

	filters, err := parseAdminAuditLogFilters(req)
	if err != nil {
		t.Fatalf("expected valid filters, got %v", err)
	}
	if filters.ActorName != "dip" || filters.Limit != 10 || filters.Offset != 20 {
		t.Fatalf("unexpected filters: %#v", filters)
	}
}

func TestParseAdminAuditLogFiltersRejectsInvalidPagination(t *testing.T) {
	tests := []string{
		"/admin/audit-logs?limit=0",
		"/admin/audit-logs?offset=-1",
	}

	for _, target := range tests {
		req := httptest.NewRequest(http.MethodGet, target, nil)
		if _, err := parseAdminAuditLogFilters(req); err == nil {
			t.Fatalf("expected invalid pagination error for %s", target)
		}
	}
}

func TestBuildUpdateUserRequestMapsBodyToServiceTypes(t *testing.T) {
	studentID := "12345678"
	membershipID := "2d746a56-c977-49e0-a04c-20504cdb07c0"
	isStudent := true
	role := dto.RoleAdmin

	request := buildUpdateUserRequest(dto.AdminUpdateUserRequest{
		StudentID:          &studentID,
		IsStudent:          &isStudent,
		GroupsAdd:          []dto.GroupType{dto.GroupBoard},
		GroupsRemove:       []dto.GroupType{dto.GroupMember, dto.GroupExecutive},
		Role:               &role,
		CancelMembershipId: &membershipID,
	})

	if request.StudentID == nil || *request.StudentID != "12345678" {
		t.Fatalf("expected student ID to be carried over, got %#v", request.StudentID)
	}
	if request.IsStudent == nil || !*request.IsStudent {
		t.Fatalf("expected is_student=true, got %#v", request.IsStudent)
	}
	if request.Role == nil || *request.Role != db.RoleTypeAdmin {
		t.Fatalf("expected admin role, got %#v", request.Role)
	}
	if len(request.GroupsAdd) != 1 || request.GroupsAdd[0] != db.GroupTypeBoard {
		t.Fatalf("unexpected groups to add: %v", request.GroupsAdd)
	}
	if len(request.GroupsRemove) != 2 || request.GroupsRemove[1] != db.GroupTypeExecutive {
		t.Fatalf("unexpected groups to remove: %v", request.GroupsRemove)
	}
	if request.CancelMembershipId == nil || *request.CancelMembershipId != membershipID {
		t.Fatalf("expected membership ID to be carried over, got %#v", request.CancelMembershipId)
	}
}

func TestBuildUpdateUserRequestLeavesAbsentRoleNil(t *testing.T) {
	request := buildUpdateUserRequest(dto.AdminUpdateUserRequest{})

	if request.Role != nil {
		t.Fatalf("expected an absent role to stay nil, got %#v", request.Role)
	}
}

func TestSafeCSVCellEscapesFormulaPrefix(t *testing.T) {
	if got := safeCSVCell("=1+1"); got != "'=1+1" {
		t.Fatalf("expected formula prefix to be escaped, got %q", got)
	}
	if got := safeCSVCell("Sudipto Islam"); got != "Sudipto Islam" {
		t.Fatalf("expected ordinary text to be unchanged, got %q", got)
	}
}

func TestUpdateUserForbiddenReason(t *testing.T) {
	const self = "11111111-1111-1111-1111-111111111111"
	const other = "22222222-2222-2222-2222-222222222222"
	name := "New Name"
	membershipID := "membership-id"
	role := dto.RoleType("admin")
	member := func(granted ...string) updateUserCaller {
		return updateUserCaller{id: self, has: func(permission string) bool { return slices.Contains(granted, permission) }}
	}
	admin := updateUserCaller{id: self, isSystemAdmin: true, has: func(string) bool { return true }}

	tests := []struct {
		name      string
		req       dto.AdminUpdateUserRequest
		caller    updateUserCaller
		target    string
		forbidden bool
	}{
		{"cancel with memberships.delete only", dto.AdminUpdateUserRequest{CancelMembershipId: &membershipID}, member(auth.PermissionMembershipsDelete), other, false},
		{"cancel with users.update only", dto.AdminUpdateUserRequest{CancelMembershipId: &membershipID}, member(auth.PermissionUsersUpdate), other, true},
		{"edit name with users.update", dto.AdminUpdateUserRequest{FullName: &name}, member(auth.PermissionUsersUpdate), other, false},
		{"edit own name with users.update", dto.AdminUpdateUserRequest{FullName: &name}, member(auth.PermissionUsersUpdate), self, false},
		{"edit name with memberships.delete only", dto.AdminUpdateUserRequest{FullName: &name}, member(auth.PermissionMembershipsDelete), other, true},
		{"add group with memberships.delete only", dto.AdminUpdateUserRequest{GroupsAdd: []dto.GroupType{dto.GroupCompetitiveTeam}}, member(auth.PermissionMembershipsDelete), other, true},
		{"add competitive team to another user", dto.AdminUpdateUserRequest{GroupsAdd: []dto.GroupType{dto.GroupCompetitiveTeam}}, member(auth.PermissionUsersUpdate), other, false},
		{"add own competitive team", dto.AdminUpdateUserRequest{GroupsAdd: []dto.GroupType{dto.GroupCompetitiveTeam}}, member(auth.PermissionUsersUpdate), self, true},
		{"own id differs only in case", dto.AdminUpdateUserRequest{GroupsAdd: []dto.GroupType{dto.GroupCompetitiveTeam}}, updateUserCaller{id: "AAAAAAAA-1111-1111-1111-111111111111", has: func(string) bool { return true }}, "aaaaaaaa-1111-1111-1111-111111111111", true},
		{"add executive to another user", dto.AdminUpdateUserRequest{GroupsAdd: []dto.GroupType{dto.GroupExecutive}}, member(auth.AllPermissions...), other, true},
		{"add own executive", dto.AdminUpdateUserRequest{GroupsAdd: []dto.GroupType{dto.GroupExecutive}}, member(auth.AllPermissions...), self, true},
		{"remove board from another user", dto.AdminUpdateUserRequest{GroupsRemove: []dto.GroupType{dto.GroupBoard}}, member(auth.AllPermissions...), other, true},
		{"admin adds director", dto.AdminUpdateUserRequest{GroupsAdd: []dto.GroupType{dto.GroupDirector}}, admin, other, false},
		{"admin changes own groups", dto.AdminUpdateUserRequest{GroupsAdd: []dto.GroupType{dto.GroupExecutive}}, admin, self, false},
		{"role change by non-admin", dto.AdminUpdateUserRequest{Role: &role}, member(auth.AllPermissions...), other, true},
		{"role change by admin", dto.AdminUpdateUserRequest{Role: &role}, admin, other, false},
		{"name and cancel need both", dto.AdminUpdateUserRequest{FullName: &name, CancelMembershipId: &membershipID}, member(auth.PermissionUsersUpdate), other, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := updateUserForbiddenReason(tt.req, tt.caller, tt.target)
			if (got != "") != tt.forbidden {
				t.Fatalf("forbidden reason = %q, want forbidden=%v", got, tt.forbidden)
			}
		})
	}
}

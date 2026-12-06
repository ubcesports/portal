import type { RedirectUrlResponse } from "./api.types";
import type { PermissionKey } from "./permission.types";
import type { UserRole } from "./role.types";

export type RoleType = "member" | "admin";

export type GroupType = "member" | "competitive_team" | "executive" | "director" | "board";

/* Groups that unlock exec routes and the public roster. Only system admins may
   add or remove them. Keep in sync with dto.ExecGroups in the backend. */
export const EXEC_GROUPS: readonly GroupType[] = ["executive", "director", "board"];

export type User = {
  id: string;
  email: string;
  student_id: string | null;
  role: RoleType;
  created_at: string;
  updated_at: string;
  full_name: string;
  email_verified_at: string | null;
  is_student: boolean;
  onboarding_completed_at: string | null;
  avatar_url: string | null;
  groups: GroupType[];
};

/* GET /profile also returns the caller's custom roles and every permission they
   hold (all for admins). */
export type SessionResponse = {
  user?: User & { roles?: UserRole[]; permissions?: PermissionKey[] };
};

export type OAuthAuthorizeResponse = RedirectUrlResponse;

export type CompleteOnboardingPayload = (
  { is_student: true; student_id: string } | { is_student: false }
) & { full_name: string; invite_code?: string };

export type StudentStatus = "student" | "not_student";

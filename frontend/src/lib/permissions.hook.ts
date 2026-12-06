/*
  The one place the UI decides what the current user may see.

  The server sends the user's effective permissions on GET /profile (every
  permission for system admins), so this file never needs role names. Hiding
  UI is only for usability: the API enforces every permission on its own.

  - useCan(): check permissions inside a component.
  - useRequirePermission(): guard a page; redirects to /403 without access.
  - hasPermission(): the same check for code holding a profile already.
  - lockedReason(): explains a locked control. <PermissionButton> uses it.

  Show data to anyone who may view it, and lock (disable) the controls that
  change it rather than hiding the whole section.
*/
import { useRouter } from "next/navigation";
import { useEffect } from "react";
import { useProfile } from "./profile.hook";
import { getPermissionLabel, type PermissionKey } from "./types/permission.types";
import type { RoleType } from "./types/user.types";

/* Requirement for a page or link: a permission, or system admin for the few
   admin-only areas (role management, changing a user's system role). */
export type AccessRequirement = PermissionKey | "system_admin";

export type PermissionHolder = { role: RoleType; permissions: ReadonlySet<PermissionKey> };

export function hasPermission(
  profile: PermissionHolder | null | undefined,
  requirement: AccessRequirement,
): boolean {
  if (!profile) {
    return false;
  }
  if (requirement === "system_admin") {
    return profile.role === "admin";
  }
  return profile.permissions.has(requirement);
}

/* Explains why a control is locked, e.g. on a disabled button's title. */
export function lockedReason(requirement: AccessRequirement): string {
  return requirement === "system_admin"
    ? "Only admins can do this"
    : `Requires the "${getPermissionLabel(requirement)}" permission`;
}

export function useCan() {
  const { data: profile, isPending } = useProfile();
  return {
    can: (requirement: AccessRequirement) => hasPermission(profile, requirement),
    isPending,
    isLoaded: profile != null,
    viewerId: profile?.id,
  };
}

/* Redirects to /403 once the profile loads without `requirement`. Gate the
   page's queries on `isAllowed` so they never fire just to be refused. */
export function useRequirePermission(requirement: AccessRequirement) {
  const router = useRouter();
  const { can, isPending, isLoaded } = useCan();
  const isAllowed = can(requirement);

  useEffect(() => {
    if (isLoaded && !isAllowed) {
      router.replace("/403");
    }
  }, [isLoaded, isAllowed, router]);

  return { isAllowed, isProfilePending: isPending, can };
}

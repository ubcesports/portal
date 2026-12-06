import { RoleBadge } from "@/components/admin/roles/role-badge";
import { getPermissionLabel } from "@/lib/types/permission.types";
import type { UserRole } from "@/lib/types/role.types";

/* Lists the custom roles a user holds and what each one lets them do. */
export function ProfileRoles({ roles }: { roles: UserRole[] }) {
  if (roles.length === 0) {
    return "No roles assigned";
  }

  return (
    <ul className="grid gap-3">
      {roles.map((role) => (
        <li key={role.id} className="grid gap-1">
          <div>
            <RoleBadge name={role.name} color={role.color} />
          </div>
          <p className="text-xs text-brand-text-subtle">
            {role.permission_keys.length > 0
              ? role.permission_keys.map(getPermissionLabel).join(", ")
              : "No permissions"}
          </p>
        </li>
      ))}
    </ul>
  );
}

"use client";

import { Lock } from "lucide-react";
import { ActionButton, type ActionButtonProps } from "@/components/action-button";
import { lockedReason, useCan, type AccessRequirement } from "@/lib/permissions.hook";

type PermissionButtonProps = ActionButtonProps & {
  /* Without it the button stays visible but locked, with a tooltip saying why. */
  requires: AccessRequirement;
};

/* An ActionButton for an action that needs a permission. */
export function PermissionButton({
  requires,
  disabled,
  title,
  icon,
  ...props
}: PermissionButtonProps) {
  const { can } = useCan();
  const isAllowed = can(requires);

  return (
    <ActionButton
      {...props}
      disabled={disabled || !isAllowed}
      title={isAllowed ? title : lockedReason(requires)}
      icon={isAllowed ? icon : <Lock aria-hidden="true" className="size-4" />}
    />
  );
}

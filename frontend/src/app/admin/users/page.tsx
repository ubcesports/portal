"use client";

import { useMutation } from "@tanstack/react-query";
import { useMemo, useState } from "react";
import { toast } from "sonner";
import { UsersTable } from "@/components/admin/users/users-table";
import { UsersToolbar } from "@/components/admin/users/users-toolbar";
import { downloadCSVBlob, exportUsersCSV } from "@/lib/admin/admin.api";
import { useAdminMembershipTierOptions, useUsers } from "@/lib/admin/admin.hook";
import type { AdminUserFilters, AppliedSearch, SearchMode } from "@/lib/types/admin.types";
import type { GroupType, RoleType } from "@/lib/types/user.types";
import type { IsStudentFilter } from "@/lib/types/admin.types";
import { DEFAULT_PAGE_SIZE } from "@/lib/types/admin.types";
import { useDebouncedValue } from "@/lib/use-debounced-value.hook";
import { AdminTablePagination } from "@/components/admin/admin-table-pagination";
import { AdminTablePage } from "../admin-table-page";
import { useRequirePermission } from "@/lib/permissions.hook";
import { PERMISSIONS } from "@/lib/types/permission.types";
import { usePagination } from "@/lib/utils/pagination.hook";

export default function UsersPage() {
  const { isAllowed, isProfilePending } = useRequirePermission(PERMISSIONS.UsersView);

  const [searchMode, setSearchMode] = useState<SearchMode>("full_name");
  const [searchInput, setSearchInput] = useState("");
  const debouncedSearch = useDebouncedValue(searchInput.trim(), 300);
  const appliedSearch = useMemo<AppliedSearch>(
    () => (debouncedSearch ? { mode: searchMode, value: debouncedSearch } : null),
    [debouncedSearch, searchMode],
  );
  const [filters, setFilters] = useState<AdminUserFilters>({});

  const searchAnchor = `${searchMode}|${debouncedSearch}`;
  const { offset, limit, setOffset, changeLimit, resetOffset } = usePagination(
    searchAnchor,
    DEFAULT_PAGE_SIZE,
  );

  const { data, isPending, isFetching, isPlaceholderData } = useUsers(
    appliedSearch,
    filters,
    { limit, offset },
    {
      enabled: isAllowed,
    },
  );
  const { data: membershipTierOptions = [] } = useAdminMembershipTierOptions({
    enabled: isAllowed,
  });

  const { mutate: exportUsers, isPending: isExporting } = useMutation({
    mutationFn: () => exportUsersCSV(appliedSearch, filters),
    onSuccess: (blob) => {
      downloadCSVBlob(blob);
      toast.success("Users exported");
    },
  });

  const handleRoleChange = (role: RoleType | undefined) => {
    setFilters((current) => ({ ...current, role }));
    resetOffset();
  };

  const handleGroupChange = (groups: GroupType[]) => {
    setFilters((current) => ({ ...current, groups: groups.length > 0 ? groups : undefined }));
    resetOffset();
  };

  const handleMembershipTierChange = (membershipTierIds: string[]) => {
    setFilters((current) => ({
      ...current,
      membershipTierIds: membershipTierIds.length > 0 ? membershipTierIds : undefined,
    }));
    resetOffset();
  };

  const handleIsStudentChange = (value: IsStudentFilter) => {
    setFilters((current) => ({
      ...current,
      isStudent: value === "all" ? undefined : value === "yes",
    }));
    resetOffset();
  };

  const handleResetFilters = () => {
    setFilters({});
    resetOffset();
  };

  const users = data?.users ?? [];
  const total = data?.total ?? 0;

  return (
    <AdminTablePage
      title="Users"
      description="Search, filter, and export member records."
      isLoading={isProfilePending || (isAllowed && isPending && !isPlaceholderData)}
      loadingLabel="Loading users"
      toolbar={
        <UsersToolbar
          searchMode={searchMode}
          searchInput={searchInput}
          filters={filters}
          total={total}
          membershipTierOptions={membershipTierOptions}
          isExporting={isExporting}
          onSearchModeChange={setSearchMode}
          onSearchInputChange={setSearchInput}
          onResetSearch={() => setSearchInput("")}
          onRoleChange={handleRoleChange}
          onGroupChange={handleGroupChange}
          onMembershipTierChange={handleMembershipTierChange}
          onIsStudentChange={handleIsStudentChange}
          onResetFilters={handleResetFilters}
          onExport={() => exportUsers()}
        />
      }
      table={
        <UsersTable
          users={users}
          isLoading={isPending && !isPlaceholderData}
          isFetching={isFetching}
        />
      }
      pagination={
        <AdminTablePagination
          offset={offset}
          limit={limit}
          total={total}
          itemsCount={users.length}
          itemsName="Users"
          onOffsetChange={setOffset}
          onLimitChange={changeLimit}
        />
      }
    />
  );
}

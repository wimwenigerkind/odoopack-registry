import { useMemo } from "react"
import { Link } from "react-router"
import { createColumnHelper } from "@tanstack/react-table"
import { Badge, Button, ConfirmDialog } from "@/components/ui"
import { DataTable } from "@/components/data-table/data-table"
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header"
import type { Features } from "@/components/data-table/features"
import { PageHeader } from "@/components/page-header"
import { useSetAdmin, useUsers } from "@/hooks/admin/use-users"
import { useMe } from "@/hooks/auth/use-me"
import type { AdminUser } from "@/lib/types"

const helper = createColumnHelper<Features, AdminUser>()

export default function AdminUsersPage() {
  const { data: users, isLoading, error, refetch } = useUsers()
  const { data: me } = useMe()
  const setAdmin = useSetAdmin()

  const columns = useMemo(
    () =>
      helper.columns([
        helper.accessor("email", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Email" />,
          meta: { className: "font-medium" },
        }),
        helper.accessor("username", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Username" />,
          meta: { className: "text-muted-foreground" },
          cell: ({ getValue }) => getValue() || "-",
        }),
        helper.display({
          id: "groups",
          header: "Groups",
          cell: ({ row: { original: u } }) =>
            u.groups.length === 0 ? (
              <span className="text-muted-foreground">-</span>
            ) : (
              <div className="flex flex-wrap gap-1">
                {u.groups.map((g) => (
                  <Badge
                    key={g.id}
                    variant="secondary"
                    render={<Link to={`/admin/groups/${g.id}`} />}
                  >
                    {g.name}
                  </Badge>
                ))}
              </div>
            ),
        }),
        helper.display({
          id: "role",
          header: "Role",
          cell: ({ row: { original: u } }) =>
            u.is_admin ? (
              <Badge variant="accent">admin</Badge>
            ) : (
              <span className="text-muted-foreground">user</span>
            ),
        }),
        helper.display({
          id: "actions",
          header: () => <span className="sr-only">Actions</span>,
          meta: { className: "text-right" },
          cell: ({ row: { original: u } }) =>
            u.id === me?.id ? (
              <span className="inline-flex h-7 items-center text-xs text-muted-foreground">you</span>
            ) : (
              <ConfirmDialog
                trigger={
                  <Button
                    loading={setAdmin.isPending && setAdmin.variables?.id === u.id}
                    variant="ghost"
                    size="sm"
                    aria-label={`${u.is_admin ? "Remove admin" : "Make admin"}: ${u.email}`}
                  >
                    {u.is_admin ? "Remove admin" : "Make admin"}
                  </Button>
                }
                title={
                  u.is_admin
                    ? `Remove the admin role of ${u.email}?`
                    : `Make ${u.email} an admin?`
                }
                description={
                  u.is_admin
                    ? undefined
                    : "Admins can read and change every addon, repository and group."
                }
                confirmLabel={u.is_admin ? "Remove admin" : "Make admin"}
                destructive={u.is_admin}
                onConfirm={() =>
                  setAdmin.mutate({ id: u.id, is_admin: !u.is_admin })
                }
              />
            ),
        }),
      ]),
    [me?.id, setAdmin],
  )

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Users"
        description="Everyone who has signed in. A user gets addon access through the groups they are in."
        breadcrumbs={[{ label: "Administration" }, { label: "Users" }]}
      />
      <DataTable
        columns={columns}
        data={users}
        getRowId={(u) => u.id}
        isLoading={isLoading}
        error={error}
        what="users"
        onRetry={refetch}
        empty="No users yet."
        searchPlaceholder="Search users"
      />
    </div>
  )
}

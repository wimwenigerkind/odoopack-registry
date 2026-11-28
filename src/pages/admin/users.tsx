import { useMemo } from "react"
import { Link } from "react-router"
import { createColumnHelper } from "@tanstack/react-table"
import { Badge, Button, ConfirmDialog } from "@/components/ui"
import { DataTable } from "@/components/data-table/data-table"
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header"
import type { Features } from "@/components/data-table/features"
import { PageHeader } from "@/components/page-header"
import { useDisableUser, useEnableUser, useSetAdmin, useUsers } from "@/hooks/admin/use-users"
import { useMe } from "@/hooks/auth/use-me"
import type { AdminUser } from "@/lib/types"

const helper = createColumnHelper<Features, AdminUser>()

export default function AdminUsersPage() {
  const { data: users, isLoading, error, refetch } = useUsers()
  const { data: me } = useMe()
  const setAdmin = useSetAdmin()
  const disableUser = useDisableUser()
  const enableUser = useEnableUser()

  const columns = useMemo(
    () =>
      helper.columns([
        helper.accessor("email", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Email" />,
          meta: { className: "font-medium" },
          cell: ({ row: { original: u } }) => (
            <span className="inline-flex items-center gap-2">
              {u.email}
              {u.disabled_at && <Badge variant="destructive">Disabled</Badge>}
            </span>
          ),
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
              <div className="flex justify-end gap-1">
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
                {u.disabled_at ? (
                  <Button
                    loading={enableUser.isPending && enableUser.variables === u.id}
                    variant="ghost"
                    size="sm"
                    aria-label={`Enable: ${u.email}`}
                    onClick={() => enableUser.mutate(u.id)}
                  >
                    Enable
                  </Button>
                ) : (
                  <ConfirmDialog
                    trigger={
                      <Button
                        loading={disableUser.isPending && disableUser.variables === u.id}
                        variant="destructive-ghost"
                        size="sm"
                        aria-label={`Disable: ${u.email}`}
                      >
                        Disable
                      </Button>
                    }
                    title={`Disable ${u.email}?`}
                    description="Their sessions end and their API tokens are revoked at once, and they can no longer sign in with any of their accounts. Enabling them again lets them sign in, but the revoked tokens stay revoked."
                    confirmLabel="Disable"
                    destructive
                    onConfirm={() => disableUser.mutate(u.id)}
                  />
                )}
              </div>
            ),
        }),
      ]),
    [me?.id, setAdmin, disableUser, enableUser],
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

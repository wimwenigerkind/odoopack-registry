import { Link } from "react-router"
import {
  Badge,
  Button,
  ConfirmDialog,
  EmptyRow,
  SkeletonRows,
  Table,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui"
import { PageHeader } from "@/components/page-header"
import { QueryError } from "@/components/query-error"
import { useSetAdmin, useUsers } from "@/hooks/admin/use-users"
import { useMe } from "@/hooks/auth/use-me"

export default function AdminUsersPage() {
  const { data: users, isLoading, error, refetch } = useUsers()
  const { data: me } = useMe()
  const setAdmin = useSetAdmin()

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Users"
        description="Everyone who has signed in. A user gets addon access through the groups they are in."
        breadcrumbs={[{ label: "Administration" }, { label: "Users" }]}
      />
      {error ? (
        <QueryError error={error} what="users" onRetry={refetch} />
      ) : (
        <Table>
          <THead>
            <TR>
              <TH>Email</TH>
              <TH>Username</TH>
              <TH>Groups</TH>
              <TH>Role</TH>
              <TH>
                <span className="sr-only">Actions</span>
              </TH>
            </TR>
          </THead>
          <TBody>
            {isLoading ? (
              <SkeletonRows columns={5} />
            ) : (users ?? []).length === 0 ? (
              <EmptyRow columns={5}>No users yet.</EmptyRow>
            ) : (
              (users ?? []).map((u) => (
                <TR key={u.id}>
                  <TD className="font-medium">{u.email}</TD>
                  <TD className="text-muted-foreground">{u.username || "-"}</TD>
                  <TD>
                    {u.groups.length === 0 ? (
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
                    )}
                  </TD>
                  <TD>
                    {u.is_admin ? (
                      <Badge variant="accent">admin</Badge>
                    ) : (
                      <span className="text-muted-foreground">user</span>
                    )}
                  </TD>
                  <TD className="text-right">
                    {u.id === me?.id ? (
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
                    )}
                  </TD>
                </TR>
              ))
            )}
          </TBody>
        </Table>
      )}
    </div>
  )
}

import { Link } from "react-router"
import { PageHeader } from "@/components/page-header"
import {
  Badge,
  Button,
  ConfirmDialog,
  Spinner,
  Table,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui"
import { useSetAdmin, useUsers } from "@/hooks/admin/use-users"
import { useMe } from "@/hooks/auth/use-me"

export default function AdminUsersPage() {
  const { data: users, isLoading, isError } = useUsers()
  const { data: me } = useMe()
  const setAdmin = useSetAdmin()

  if (isLoading)
    return (
      <div className="flex justify-center py-8">
        <Spinner className="size-6" />
      </div>
    )
  if (isError) return <p className="text-destructive">Could not load users.</p>

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Users"
        description="Manage registered users and their roles."
        breadcrumbs={[{ label: "Administration" }, { label: "Users" }]}
      />
      <Table>
        <THead>
          <TR>
            <TH>Email</TH>
            <TH>Username</TH>
            <TH>Groups</TH>
            <TH>Role</TH>
            <TH></TH>
          </TR>
        </THead>
        <TBody>
          {(users ?? []).map((u) => (
            <TR key={u.id}>
              <TD className="font-medium">{u.email}</TD>
              <TD className="text-muted-foreground">{u.username || "-"}</TD>
              <TD>
                {u.groups.length === 0 ? (
                  <span className="text-muted-foreground">-</span>
                ) : (
                  <div className="flex flex-wrap gap-1">
                    {u.groups.map((g) => (
                      <Link key={g.id} to={`/admin/groups/${g.id}`}>
                        <Badge variant="neutral" className="hover:bg-foreground/10">
                          {g.name}
                        </Badge>
                      </Link>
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
                  <span className="text-xs text-muted-foreground">you</span>
                ) : (
                  <ConfirmDialog
                    trigger={
                      <Button variant="ghost" size="sm">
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
                        : "Admins can read and change every addon, repo and group."
                    }
                    confirmLabel={u.is_admin ? "Remove admin" : "Make admin"}
                    destructive={u.is_admin}
                    loading={setAdmin.isPending}
                    onConfirm={() =>
                      setAdmin.mutate({ id: u.id, is_admin: !u.is_admin })
                    }
                  />
                )}
              </TD>
            </TR>
          ))}
        </TBody>
      </Table>
    </div>
  )
}

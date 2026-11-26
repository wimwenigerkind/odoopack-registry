import { useMemo, useState } from "react"
import type { FormEvent } from "react"
import { Package, Users } from "lucide-react"
import { Link, Outlet, useParams } from "react-router"
import { PageHeader } from "@/components/page-header"
import {
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  Select,
  Spinner,
  Table,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui"
import { TabNav } from "@/components/tab-nav"
import { useAddonOptions } from "@/hooks/addons/use-addons"
import {
  useGrantGroupAddon,
  useGroupAddons,
  useRevokeGroupAddon,
} from "@/hooks/admin/use-group-addons"
import {
  useAddGroupMember,
  useGroupMembers,
  useRemoveGroupMember,
} from "@/hooks/admin/use-group-members"
import { useGroup } from "@/hooks/admin/use-group"
import { useUsers } from "@/hooks/admin/use-users"
import type { Addon, AddonRole, User } from "@/lib/types"

const dangerGhost = "text-destructive hover:bg-destructive/10 hover:text-destructive"

export default function AdminGroupDetailPage() {
  const { id = "" } = useParams()
  const { data: group, isLoading, isError } = useGroup(id)
  const { data: members } = useGroupMembers(id)
  const { data: addonAccess } = useGroupAddons(id)

  if (isLoading)
    return (
      <div className="flex justify-center py-16">
        <Spinner className="size-6" />
      </div>
    )
  if (isError) return <p className="text-destructive">Could not load group.</p>
  if (!group) return <p>Group not found.</p>

  const base = `/admin/groups/${group.id}`
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={group.name}
        breadcrumbs={[
          { label: "Administration" },
          { label: "Groups", to: "/admin/groups" },
          { label: group.name },
        ]}
      />
      <TabNav
        className="-mt-2 border-b border-border"
        tabs={[
          { label: "Members", to: base, count: members?.length, icon: Users },
          { label: "Addon access", to: `${base}/addons`, count: addonAccess?.length, icon: Package },
        ]}
      />
      <Outlet />
    </div>
  )
}

export function GroupMembersTab() {
  const { id = "" } = useParams()
  const { data: members } = useGroupMembers(id)
  const { data: users } = useUsers()
  const addMember = useAddGroupMember(id)
  const removeMember = useRemoveGroupMember(id)
  const [memberToAdd, setMemberToAdd] = useState("")

  const usersByID = useMemo(
    () => new Map<string, User>((users ?? []).map((u) => [u.id, u])),
    [users],
  )
  const memberIDs = new Set((members ?? []).map((m) => m.user_id))
  const availableUsers = (users ?? []).filter((u) => !memberIDs.has(u.id))

  const handleAddMember = (e: FormEvent) => {
    e.preventDefault()
    if (!memberToAdd) return
    addMember.mutate(
      { user_id: memberToAdd },
      { onSuccess: () => setMemberToAdd("") },
    )
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Members</CardTitle>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        <form onSubmit={handleAddMember} className="flex gap-2">
          <Select
            value={memberToAdd}
            onChange={(e) => setMemberToAdd(e.target.value)}
            className="flex-1"
          >
            <option value="">Select a user</option>
            {availableUsers.map((u) => (
              <option key={u.id} value={u.id}>
                {u.email} {u.username ? `(${u.username})` : ""}
              </option>
            ))}
          </Select>
          <Button
            type="submit"
            disabled={!memberToAdd}
            loading={addMember.isPending}
          >
            Add
          </Button>
        </form>

        {(members ?? []).length === 0 ? (
          <p className="text-sm text-muted-foreground">No members.</p>
        ) : (
          <Table>
            <THead>
              <TR>
                <TH>User</TH>
                <TH>Joined</TH>
                <TH></TH>
              </TR>
            </THead>
            <TBody>
              {(members ?? []).map((m) => {
                const u = usersByID.get(m.user_id)
                return (
                  <TR key={m.user_id}>
                    <TD className="font-medium">
                      {u ? (
                        <>
                          {u.email}
                          {u.username && (
                            <span className="text-muted-foreground">
                              {" "}
                              ({u.username})
                            </span>
                          )}
                        </>
                      ) : (
                        <code className="text-xs">{m.user_id}</code>
                      )}
                    </TD>
                    <TD className="text-muted-foreground">
                      {new Date(m.created_at).toLocaleDateString()}
                    </TD>
                    <TD className="text-right">
                      <Button
                        variant="ghost"
                        size="sm"
                        className={dangerGhost}
                        disabled={removeMember.isPending}
                        onClick={() => removeMember.mutate(m.user_id)}
                      >
                        Remove
                      </Button>
                    </TD>
                  </TR>
                )
              })}
            </TBody>
          </Table>
        )}
      </CardContent>
    </Card>
  )
}

export function GroupAddonsTab() {
  const { id = "" } = useParams()
  const { data: addonAccess } = useGroupAddons(id)
  const { data: addonsResponse } = useAddonOptions()
  const addons = addonsResponse?.data
  const grantAddon = useGrantGroupAddon(id)
  const revokeAddon = useRevokeGroupAddon(id)
  const [addonToAdd, setAddonToAdd] = useState("")
  const [roleToAdd, setRoleToAdd] = useState<AddonRole>("read")

  const addonsByID = useMemo(
    () => new Map<string, Addon>((addons ?? []).map((a) => [a.id, a])),
    [addons],
  )
  const accessAddonIDs = new Set((addonAccess ?? []).map((a) => a.addon_id))
  const availableAddons = (addons ?? []).filter((a) => !accessAddonIDs.has(a.id))

  const handleGrantAddon = (e: FormEvent) => {
    e.preventDefault()
    if (!addonToAdd) return
    grantAddon.mutate(
      { addon_id: addonToAdd, role: roleToAdd },
      { onSuccess: () => setAddonToAdd("") },
    )
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle>Addon access</CardTitle>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        <form onSubmit={handleGrantAddon} className="flex gap-2">
          <Select
            value={addonToAdd}
            onChange={(e) => setAddonToAdd(e.target.value)}
            className="flex-1"
          >
            <option value="">Select an addon</option>
            {availableAddons.map((a) => (
              <option key={a.id} value={a.id}>
                {a.name} ({a.visibility})
              </option>
            ))}
          </Select>
          <Select
            aria-label="Role"
            value={roleToAdd}
            onChange={(e) => setRoleToAdd(e.target.value as AddonRole)}
            className="w-auto"
          >
            <RoleOptions />
          </Select>
          <Button
            type="submit"
            disabled={!addonToAdd}
            loading={grantAddon.isPending}
          >
            Grant
          </Button>
        </form>

        {(addonAccess ?? []).length === 0 ? (
          <p className="text-sm text-muted-foreground">No addon access granted.</p>
        ) : (
          <Table>
            <THead>
              <TR>
                <TH>Addon</TH>
                <TH>Visibility</TH>
                <TH>Role</TH>
                <TH>Granted</TH>
                <TH></TH>
              </TR>
            </THead>
            <TBody>
              {(addonAccess ?? []).map((a) => {
                const addon = addonsByID.get(a.addon_id)
                return (
                  <TR key={a.addon_id}>
                    <TD className="font-medium">
                      {addon ? (
                        <Link
                          to={`/addons/${addon.id}`}
                          className="hover:text-primary"
                        >
                          {addon.name}
                        </Link>
                      ) : (
                        <code className="text-xs">{a.addon_id}</code>
                      )}
                    </TD>
                    <TD>
                      {addon ? (
                        <Badge
                          variant={
                            addon.visibility === "public"
                              ? "neutral"
                              : "warning"
                          }
                        >
                          {addon.visibility}
                        </Badge>
                      ) : (
                        "-"
                      )}
                    </TD>
                    <TD>
                      <Select
                        aria-label={`Role of ${addon?.name ?? a.addon_id}`}
                        value={a.role}
                        disabled={grantAddon.isPending}
                        onChange={(e) =>
                          grantAddon.mutate({
                            addon_id: a.addon_id,
                            role: e.target.value as AddonRole,
                          })
                        }
                        className="w-auto"
                      >
                        <RoleOptions />
                      </Select>
                    </TD>
                    <TD className="text-muted-foreground">
                      {new Date(a.created_at).toLocaleDateString()}
                    </TD>
                    <TD className="text-right">
                      <Button
                        variant="ghost"
                        size="sm"
                        className={dangerGhost}
                        disabled={revokeAddon.isPending}
                        onClick={() => revokeAddon.mutate(a.addon_id)}
                      >
                        Revoke
                      </Button>
                    </TD>
                  </TR>
                )
              })}
            </TBody>
          </Table>
        )}
      </CardContent>
    </Card>
  )
}

// write adds syncing and building to read; settings and deletion stay with
// the repository owner.
function RoleOptions() {
  return (
    <>
      <option value="read">Read</option>
      <option value="write">Read and sync</option>
    </>
  )
}

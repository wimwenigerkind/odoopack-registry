import { useMemo, useState } from "react"
import type { FormEvent } from "react"
import { useParams } from "react-router"
import { createColumnHelper } from "@tanstack/react-table"
import {
  Button,
  ConfirmDialog,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui"
import { DataTable } from "@/components/data-table/data-table"
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header"
import type { Features } from "@/components/data-table/features"
import { Section } from "@/components/section"
import { useAddGroupMember, useGroupMembers, useRemoveGroupMember } from "@/hooks/admin/use-group-members"
import { useUsers } from "@/hooks/admin/use-users"
import type { GroupMembership, User } from "@/lib/types"
import { formatDate } from "@/lib/utils"

const helper = createColumnHelper<Features, GroupMembership>()

export function GroupMembersTab() {
  const { id = "" } = useParams()
  const { data: members, isLoading, error, refetch } = useGroupMembers(id)
  const { data: users } = useUsers()
  const addMember = useAddGroupMember(id)
  const removeMember = useRemoveGroupMember(id)
  const [memberToAdd, setMemberToAdd] = useState("")

  const usersByID = useMemo(
    () => new Map<string, User>((users ?? []).map((u) => [u.id, u])),
    [users],
  )
  const memberIDs = new Set((members ?? []).map((m) => m.user_id))
  const userItems = (users ?? [])
    .filter((u) => !memberIDs.has(u.id))
    .map((u) => ({
      label: u.username ? `${u.email} (${u.username})` : u.email,
      value: u.id,
    }))

  const columns = useMemo(
    () =>
      helper.columns([
        helper.accessor((m) => usersByID.get(m.user_id)?.email ?? m.user_id, {
          id: "user",
          header: ({ column }) => <DataTableColumnHeader column={column} title="User" />,
          meta: { className: "font-medium" },
          cell: ({ row: { original: m } }) => {
            const u = usersByID.get(m.user_id)
            return u ? (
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
            )
          },
        }),
        helper.accessor("created_at", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Joined" />,
          sortDescFirst: true,
          meta: { className: "text-muted-foreground" },
          cell: ({ getValue }) => formatDate(getValue()),
        }),
        helper.display({
          id: "actions",
          header: () => <span className="sr-only">Actions</span>,
          meta: { className: "text-right" },
          cell: ({ row: { original: m } }) => {
            const name = usersByID.get(m.user_id)?.email ?? m.user_id
            return (
              <ConfirmDialog
                trigger={
                  <Button
                    loading={removeMember.isPending && removeMember.variables === m.user_id}
                    variant="destructive-ghost"
                    size="sm"
                    aria-label={`Remove ${name}`}
                  >
                    Remove
                  </Button>
                }
                title={`Remove ${name} from this group?`}
                description="They lose the addon access of this group."
                confirmLabel="Remove"
                destructive
                onConfirm={() => removeMember.mutate(m.user_id)}
              />
            )
          },
        }),
      ]),
    [usersByID, removeMember],
  )

  const handleAddMember = (e: FormEvent) => {
    e.preventDefault()
    if (!memberToAdd) return
    addMember.mutate(
      { user_id: memberToAdd },
      { onSuccess: () => setMemberToAdd("") },
    )
  }

  return (
    <Section
      title="Members"
      description="Members may do what the addon access of this group allows."
    >
      <form onSubmit={handleAddMember} className="flex gap-2">
        <Select
          items={userItems}
          value={memberToAdd || null}
          onValueChange={(v) => setMemberToAdd(v ?? "")}
        >
          <SelectTrigger aria-label="User" className="flex-1">
            <SelectValue placeholder="Select a user" />
          </SelectTrigger>
          <SelectContent>
            {userItems.map((item) => (
              <SelectItem key={item.value} value={item.value}>
                {item.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Button
          type="submit"
          disabled={!memberToAdd}
          loading={addMember.isPending}
        >
          Add
        </Button>
      </form>
      <DataTable
        columns={columns}
        data={members}
        getRowId={(m) => m.user_id}
        isLoading={isLoading}
        error={error}
        what="members"
        onRetry={refetch}
        empty="No members yet."
        searchPlaceholder="Search members"
      />
    </Section>
  )
}

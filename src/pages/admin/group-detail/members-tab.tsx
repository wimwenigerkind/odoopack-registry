import { useMemo, useState } from "react"
import type { FormEvent } from "react"
import { useParams } from "react-router"
import {
  Button,
  ConfirmDialog,
  EmptyRow,
  Select,
  SkeletonRows,
  Table,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui"
import { QueryError } from "@/components/query-error"
import { Section } from "@/components/section"
import { useAddGroupMember, useGroupMembers, useRemoveGroupMember } from "@/hooks/admin/use-group-members"
import { useUsers } from "@/hooks/admin/use-users"
import type { User } from "@/lib/types"
import { formatDate } from "@/lib/utils"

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
    <Section
      title="Members"
      description="Members may do what the addon access of this group allows."
    >
      <form onSubmit={handleAddMember} className="flex gap-2">
        <Select
          aria-label="User"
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
      {error ? (
        <QueryError error={error} what="members" onRetry={refetch} />
      ) : (
        <Table>
          <THead>
            <TR>
              <TH>User</TH>
              <TH>Joined</TH>
              <TH>
                <span className="sr-only">Actions</span>
              </TH>
            </TR>
          </THead>
          <TBody>
            {isLoading ? (
              <SkeletonRows columns={3} />
            ) : (members ?? []).length === 0 ? (
              <EmptyRow columns={3}>No members yet.</EmptyRow>
            ) : (
              (members ?? []).map((m) => {
                const u = usersByID.get(m.user_id)
                const name = u?.email ?? m.user_id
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
                      {formatDate(m.created_at)}
                    </TD>
                    <TD className="text-right">
                      <ConfirmDialog
                        trigger={
                          <Button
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
                        loading={removeMember.isPending}
                        onConfirm={() => removeMember.mutate(m.user_id)}
                      />
                    </TD>
                  </TR>
                )
              })
            )}
          </TBody>
        </Table>
      )}
    </Section>
  )
}

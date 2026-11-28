import { useMemo, useState } from "react"
import type { FormEvent } from "react"
import { Link, useOutletContext } from "react-router"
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
import { useGroups } from "@/hooks/admin/use-groups"
import {
  useAddServiceAccountToGroup,
  useRemoveServiceAccountFromGroup,
} from "@/hooks/admin/use-service-accounts"
import type { Group, ServiceAccountSummary } from "@/lib/types"

const helper = createColumnHelper<Features, Group>()

export function ServiceAccountGroupsTab() {
  const account = useOutletContext<ServiceAccountSummary>()
  const { data: groups } = useGroups()
  const add = useAddServiceAccountToGroup()
  const remove = useRemoveServiceAccountFromGroup()
  const [groupToAdd, setGroupToAdd] = useState("")

  const joined = new Set(account.groups.map((g) => g.id))
  const groupItems = (groups ?? [])
    .filter((g) => !joined.has(g.id))
    .map((g) => ({ label: g.name, value: g.id }))

  const columns = useMemo(
    () =>
      helper.columns([
        helper.accessor("name", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Group" />,
          meta: { className: "font-medium" },
          cell: ({ row: { original: g } }) => (
            <Link to={`/admin/groups/${g.id}/addons`} className="hover:text-primary">
              {g.name}
            </Link>
          ),
        }),
        helper.display({
          id: "actions",
          header: () => <span className="sr-only">Actions</span>,
          meta: { className: "text-right" },
          cell: ({ row: { original: g } }) => (
            <ConfirmDialog
              trigger={
                <Button
                  loading={remove.isPending && remove.variables?.groupID === g.id}
                  variant="destructive-ghost"
                  size="sm"
                  aria-label={`Remove from ${g.name}`}
                >
                  Remove
                </Button>
              }
              title={`Remove ${account.name} from ${g.name}?`}
              description="It loses the addon access of this group."
              confirmLabel="Remove"
              destructive
              onConfirm={() => remove.mutate({ groupID: g.id, serviceAccountID: account.id })}
            />
          ),
        }),
      ]),
    [account, remove],
  )

  const handleAdd = (e: FormEvent) => {
    e.preventDefault()
    if (!groupToAdd) return
    add.mutate(
      { groupID: groupToAdd, serviceAccountID: account.id },
      { onSuccess: () => setGroupToAdd("") },
    )
  }

  return (
    <Section
      title="Groups"
      description="The service account may do what the addon access of any of these groups allows."
    >
      <form onSubmit={handleAdd} className="flex gap-2">
        <Select
          items={groupItems}
          value={groupToAdd || null}
          onValueChange={(v) => setGroupToAdd(v ?? "")}
        >
          <SelectTrigger aria-label="Group" className="flex-1">
            <SelectValue placeholder="Select a group" />
          </SelectTrigger>
          <SelectContent>
            {groupItems.map((item) => (
              <SelectItem key={item.value} value={item.value}>
                {item.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Button type="submit" disabled={!groupToAdd} loading={add.isPending}>
          Add
        </Button>
      </form>
      <DataTable
        columns={columns}
        data={account.groups}
        getRowId={(g) => g.id}
        empty="Not in any group yet. Without one it may do nothing."
      />
    </Section>
  )
}

import { useMemo, useState } from "react"
import type { FormEvent } from "react"
import { Link, useParams } from "react-router"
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
import {
  useAddServiceAccountToGroup,
  useAllServiceAccounts,
  useGroupServiceAccounts,
  useRemoveServiceAccountFromGroup,
} from "@/hooks/admin/use-service-accounts"
import type { GroupServiceAccount } from "@/lib/types"
import { formatDate } from "@/lib/utils"

const helper = createColumnHelper<Features, GroupServiceAccount>()

export function GroupServiceAccountsTab() {
  const { id = "" } = useParams()
  const { data: accounts, isLoading, error, refetch } = useGroupServiceAccounts(id)
  const { data: allAccounts } = useAllServiceAccounts()
  const add = useAddServiceAccountToGroup()
  const remove = useRemoveServiceAccountFromGroup()
  const [accountToAdd, setAccountToAdd] = useState("")

  const inGroup = new Set((accounts ?? []).map((a) => a.id))
  const accountItems = (allAccounts ?? [])
    .filter((a) => !inGroup.has(a.id))
    .map((a) => ({ label: a.name, value: a.id }))

  const columns = useMemo(
    () =>
      helper.columns([
        helper.accessor("name", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Name" />,
          meta: { className: "font-medium" },
          cell: ({ row: { original: a } }) => (
            <Link to={`/admin/service-accounts/${a.id}`} className="hover:text-primary">
              {a.name}
            </Link>
          ),
        }),
        helper.accessor("added_at", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Added" />,
          sortDescFirst: true,
          meta: { className: "text-muted-foreground" },
          cell: ({ getValue }) => formatDate(getValue()),
        }),
        helper.display({
          id: "actions",
          header: () => <span className="sr-only">Actions</span>,
          meta: { className: "text-right" },
          cell: ({ row: { original: a } }) => (
            <ConfirmDialog
              trigger={
                <Button
                  loading={remove.isPending && remove.variables?.serviceAccountID === a.id}
                  variant="destructive-ghost"
                  size="sm"
                  aria-label={`Remove ${a.name}`}
                >
                  Remove
                </Button>
              }
              title={`Remove ${a.name} from this group?`}
              description="It loses the addon access of this group. Its tokens keep working for its other groups."
              confirmLabel="Remove"
              destructive
              onConfirm={() => remove.mutate({ groupID: id, serviceAccountID: a.id })}
            />
          ),
        }),
      ]),
    [id, remove],
  )

  const handleAdd = (e: FormEvent) => {
    e.preventDefault()
    if (!accountToAdd) return
    add.mutate(
      { groupID: id, serviceAccountID: accountToAdd },
      { onSuccess: () => setAccountToAdd("") },
    )
  }

  return (
    <Section
      title="Service accounts"
      description={
        <>
          Service accounts in this group may do what its addon access allows. Create them under{" "}
          <Link to="/admin/service-accounts" className="underline hover:text-foreground">
            Service accounts
          </Link>
          .
        </>
      }
    >
      <form onSubmit={handleAdd} className="flex gap-2">
        <Select
          items={accountItems}
          value={accountToAdd || null}
          onValueChange={(v) => setAccountToAdd(v ?? "")}
        >
          <SelectTrigger aria-label="Service account" className="flex-1">
            <SelectValue placeholder="Select a service account" />
          </SelectTrigger>
          <SelectContent>
            {accountItems.map((item) => (
              <SelectItem key={item.value} value={item.value}>
                {item.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <Button type="submit" disabled={!accountToAdd} loading={add.isPending}>
          Add
        </Button>
      </form>
      <DataTable
        columns={columns}
        data={accounts}
        getRowId={(a) => a.id}
        isLoading={isLoading}
        error={error}
        what="service accounts"
        onRetry={refetch}
        empty="No service accounts in this group yet."
        searchPlaceholder="Search service accounts"
      />
    </Section>
  )
}

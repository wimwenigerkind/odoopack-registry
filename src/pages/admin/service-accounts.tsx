import { Plus, Trash2 } from "lucide-react"
import { useMemo, useState } from "react"
import type { FormEvent } from "react"
import { Link, useNavigate } from "react-router"
import { createColumnHelper } from "@tanstack/react-table"
import { Badge, Button, ConfirmDialog, Input } from "@/components/ui"
import { DataTable } from "@/components/data-table/data-table"
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header"
import type { Features } from "@/components/data-table/features"
import { FormError } from "@/components/form-error"
import { PageHeader } from "@/components/page-header"
import { SuspendServiceAccount } from "@/components/suspend-service-account"
import {
  useAllServiceAccounts,
  useCreateServiceAccount,
  useDeleteServiceAccount,
} from "@/hooks/admin/use-service-accounts"
import type { ServiceAccountSummary } from "@/lib/types"
import { formatDate, formatDateTime } from "@/lib/utils"

const helper = createColumnHelper<Features, ServiceAccountSummary>()

export default function AdminServiceAccountsPage() {
  const { data: accounts, isLoading, error, refetch } = useAllServiceAccounts()
  const createAccount = useCreateServiceAccount()
  const deleteAccount = useDeleteServiceAccount()
  const navigate = useNavigate()
  const [name, setName] = useState("")

  const columns = useMemo(
    () =>
      helper.columns([
        helper.accessor("name", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Name" />,
          meta: { className: "font-medium" },
          cell: ({ row: { original: a } }) => (
            <span className="inline-flex items-center gap-2">
              <Link to={`/admin/service-accounts/${a.id}`} className="hover:text-primary">
                {a.name}
              </Link>
              {a.suspended_at && <Badge variant="warning">Suspended</Badge>}
            </span>
          ),
        }),
        helper.accessor((a) => a.groups.map((g) => g.name).join(" "), {
          id: "groups",
          header: "Groups",
          enableSorting: false,
          cell: ({ row: { original: a } }) =>
            a.groups.length === 0 ? (
              <span className="text-muted-foreground">-</span>
            ) : (
              <div className="flex flex-wrap gap-1">
                {a.groups.map((g) => (
                  <Badge
                    key={g.id}
                    variant="secondary"
                    render={<Link to={`/admin/groups/${g.id}/service-accounts`} />}
                  >
                    {g.name}
                  </Badge>
                ))}
              </div>
            ),
        }),
        helper.accessor("token_count", {
          header: "Tokens",
          enableSorting: false,
          meta: { className: "tabular-nums" },
        }),
        helper.accessor("last_used_at", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Last used" />,
          sortDescFirst: true,
          meta: { className: "text-muted-foreground" },
          cell: ({ getValue }) => {
            const lastUsed = getValue()
            return lastUsed ? formatDateTime(lastUsed) : "never"
          },
        }),
        helper.accessor("created_at", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Created" />,
          sortDescFirst: true,
          meta: { className: "text-muted-foreground" },
          cell: ({ getValue }) => formatDate(getValue()),
        }),
        helper.display({
          id: "actions",
          header: () => <span className="sr-only">Actions</span>,
          meta: { className: "text-right" },
          cell: ({ row: { original: a } }) => (
            <div className="flex justify-end gap-1">
              <SuspendServiceAccount account={a} variant="ghost" />
              <ConfirmDialog
                trigger={
                  <Button
                    loading={deleteAccount.isPending && deleteAccount.variables === a.id}
                    variant="destructive-ghost"
                    size="sm"
                    aria-label={`Delete service account ${a.name}`}
                  >
                    <Trash2 className="size-4" />
                  </Button>
                }
                title={`Delete service account ${a.name}?`}
                description="Its tokens stop working at once."
                confirmLabel="Delete"
                destructive
                onConfirm={() => deleteAccount.mutate(a.id)}
              />
            </div>
          ),
        }),
      ]),
    [deleteAccount],
  )

  const handleCreate = (e: FormEvent) => {
    e.preventDefault()
    if (!name.trim()) return
    createAccount.mutate(
      { name: name.trim() },
      { onSuccess: (account) => navigate(`/admin/service-accounts/${account.id}`) },
    )
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Service accounts"
        description="For machines such as CI jobs. A service account may do what its groups allow, and keeps working when people leave."
        breadcrumbs={[{ label: "Administration" }, { label: "Service accounts" }]}
      />
      <form onSubmit={handleCreate} className="flex gap-2">
        <Input
          aria-label="Service account name"
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="deploy"
          className="flex-1"
        />
        <Button type="submit" loading={createAccount.isPending}>
          <Plus className="size-4" />
          Create
        </Button>
      </form>
      <FormError error={createAccount.error} />
      <DataTable
        columns={columns}
        data={accounts}
        getRowId={(a) => a.id}
        isLoading={isLoading}
        error={error}
        what="service accounts"
        onRetry={refetch}
        empty="No service accounts yet."
        searchPlaceholder="Search service accounts"
      />
    </div>
  )
}

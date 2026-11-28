import { Plus, Trash2 } from "lucide-react"
import { useMemo, useState } from "react"
import type { FormEvent } from "react"
import { Link } from "react-router"
import { createColumnHelper } from "@tanstack/react-table"
import { Button, ConfirmDialog, Input } from "@/components/ui"
import { DataTable } from "@/components/data-table/data-table"
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header"
import type { Features } from "@/components/data-table/features"
import { FormError } from "@/components/form-error"
import { PageHeader } from "@/components/page-header"
import {
  useCreateGroup,
  useDeleteGroup,
  useGroups,
} from "@/hooks/admin/use-groups"
import type { Group } from "@/lib/types"
import { formatDate } from "@/lib/utils"

const helper = createColumnHelper<Features, Group>()

export default function AdminGroupsPage() {
  const { data: groups, isLoading, error, refetch } = useGroups()
  const createGroup = useCreateGroup()
  const deleteGroup = useDeleteGroup()
  const [name, setName] = useState("")

  const columns = useMemo(
    () =>
      helper.columns([
        helper.accessor("name", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Name" />,
          meta: { className: "font-medium" },
          cell: ({ row: { original: g } }) => (
            <Link
              to={`/admin/groups/${g.id}`}
              className="hover:text-primary"
            >
              {g.name}
            </Link>
          ),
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
          cell: ({ row: { original: g } }) => (
            <ConfirmDialog
              trigger={
                <Button
                  loading={deleteGroup.isPending && deleteGroup.variables === g.id}
                  variant="destructive-ghost"
                  size="sm"
                  aria-label={`Delete group ${g.name}`}
                >
                  <Trash2 className="size-4" />
                </Button>
              }
              title={`Delete group ${g.name}?`}
              confirmLabel="Delete"
              destructive
              onConfirm={() => deleteGroup.mutate(g.id)}
            />
          ),
        }),
      ]),
    [deleteGroup],
  )

  const handleCreate = (e: FormEvent) => {
    e.preventDefault()
    if (!name.trim()) return
    createGroup.mutate({ name: name.trim() }, { onSuccess: () => setName("") })
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Groups"
        description="A group grants its members and service accounts access to addons."
        breadcrumbs={[{ label: "Administration" }, { label: "Groups" }]}
      />
      <form onSubmit={handleCreate} className="flex gap-2">
        <Input
          aria-label="Group name"
          required
          value={name}
          onChange={(e) => setName(e.target.value)}
          placeholder="Group name"
          className="flex-1"
        />
        <Button type="submit" loading={createGroup.isPending}>
          <Plus className="size-4" />
          Create
        </Button>
      </form>
      <FormError error={createGroup.error} />
      <DataTable
        columns={columns}
        data={groups}
        getRowId={(g) => g.id}
        isLoading={isLoading}
        error={error}
        what="groups"
        onRetry={refetch}
        empty="No groups yet."
        searchPlaceholder="Search groups"
      />
    </div>
  )
}

import { Plus, Trash2 } from "lucide-react"
import { useState } from "react"
import type { FormEvent } from "react"
import { Link } from "react-router"
import {
  Button,
  ConfirmDialog,
  EmptyRow,
  Input,
  SkeletonRows,
  Table,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui"
import { FormError } from "@/components/form-error"
import { PageHeader } from "@/components/page-header"
import { QueryError } from "@/components/query-error"
import {
  useCreateGroup,
  useDeleteGroup,
  useGroups,
} from "@/hooks/admin/use-groups"
import { formatDate } from "@/lib/utils"

export default function AdminGroupsPage() {
  const { data: groups, isLoading, error, refetch } = useGroups()
  const createGroup = useCreateGroup()
  const deleteGroup = useDeleteGroup()
  const [name, setName] = useState("")

  const handleCreate = (e: FormEvent) => {
    e.preventDefault()
    if (!name.trim()) return
    createGroup.mutate({ name: name.trim() }, { onSuccess: () => setName("") })
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Groups"
        description="A group grants its members access to addons."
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
      {error ? (
        <QueryError error={error} what="groups" onRetry={refetch} />
      ) : (
        <Table>
          <THead>
            <TR>
              <TH>Name</TH>
              <TH>Created</TH>
              <TH>
                <span className="sr-only">Actions</span>
              </TH>
            </TR>
          </THead>
          <TBody>
            {isLoading ? (
              <SkeletonRows columns={3} />
            ) : (groups ?? []).length === 0 ? (
              <EmptyRow columns={3}>No groups yet.</EmptyRow>
            ) : (
              (groups ?? []).map((g) => (
                <TR key={g.id}>
                  <TD className="font-medium">
                    <Link
                      to={`/admin/groups/${g.id}`}
                      className="hover:text-primary"
                    >
                      {g.name}
                    </Link>
                  </TD>
                  <TD className="text-muted-foreground">
                    {formatDate(g.created_at)}
                  </TD>
                  <TD className="text-right">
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

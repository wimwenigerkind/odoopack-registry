import { useDeferredValue, useMemo, useState } from "react"
import type { FormEvent } from "react"
import { Link, useParams } from "react-router"
import { createColumnHelper } from "@tanstack/react-table"
import {
  Button,
  ConfirmDialog,
  Input,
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
import { VisibilityBadge } from "@/components/visibility-badge"
import { useAddonOptions } from "@/hooks/addons/use-addons"
import { useGrantGroupAddon, useGroupAddons, useRevokeGroupAddon } from "@/hooks/admin/use-group-addons"
import type { AddonRole, GroupAddonAccess } from "@/lib/types"
import { formatDate } from "@/lib/utils"

const helper = createColumnHelper<Features, GroupAddonAccess>()

export function GroupAddonsTab() {
  const { id = "" } = useParams()
  const { data: addonAccess, isLoading, error, refetch } = useGroupAddons(id)
  const [search, setSearch] = useState("")
  const { data: addonsResponse } = useAddonOptions(
    useDeferredValue(search.trim()),
  )
  const addons = addonsResponse?.data
  const grantAddon = useGrantGroupAddon(id)
  const revokeAddon = useRevokeGroupAddon(id)
  const [addonToAdd, setAddonToAdd] = useState("")
  const [roleToAdd, setRoleToAdd] = useState<AddonRole>("read")

  const accessAddonIDs = new Set((addonAccess ?? []).map((a) => a.addon_id))
  const addonItems = (addons ?? [])
    .filter((a) => !accessAddonIDs.has(a.id))
    .map((a) => ({ label: `${a.name} (${a.visibility})`, value: a.id }))

  const columns = useMemo(
    () =>
      helper.columns([
        helper.accessor("addon_name", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Addon" />,
          meta: { className: "font-medium" },
          cell: ({ row: { original: a } }) => (
            <Link
              to={`/addons/${a.addon_id}`}
              className="hover:text-primary"
            >
              {a.addon_name}
            </Link>
          ),
        }),
        helper.display({
          id: "visibility",
          header: "Visibility",
          cell: ({ row: { original: a } }) => <VisibilityBadge visibility={a.visibility} />,
        }),
        helper.display({
          id: "role",
          header: "Role",
          cell: ({ row: { original: a } }) => (
            <RoleSelect
              label={`Role of ${a.addon_name}`}
              value={a.role}
              disabled={grantAddon.isPending && grantAddon.variables?.addon_id === a.addon_id}
              onChange={(role) =>
                grantAddon.mutate({ addon_id: a.addon_id, role })
              }
            />
          ),
        }),
        helper.accessor("created_at", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Granted" />,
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
                  loading={revokeAddon.isPending && revokeAddon.variables === a.addon_id}
                  variant="destructive-ghost"
                  size="sm"
                  aria-label={`Revoke access to ${a.addon_name}`}
                >
                  Revoke
                </Button>
              }
              title={`Revoke access to ${a.addon_name}?`}
              description="Members and service accounts of this group lose what this grant allowed."
              confirmLabel="Revoke"
              destructive
              onConfirm={() => revokeAddon.mutate(a.addon_id)}
            />
          ),
        }),
      ]),
    [grantAddon, revokeAddon],
  )

  const handleGrantAddon = (e: FormEvent) => {
    e.preventDefault()
    if (!addonToAdd) return
    grantAddon.mutate(
      { addon_id: addonToAdd, role: roleToAdd },
      { onSuccess: () => setAddonToAdd("") },
    )
  }

  return (
    <Section
      title="Addon access"
      description="What the members and service accounts of this group may read and sync."
    >
      <form onSubmit={handleGrantAddon} className="flex gap-2">
        <Input
          type="search"
          aria-label="Search addons"
          placeholder="Search addons"
          value={search}
          onChange={(e) => {
            setSearch(e.target.value)
            setAddonToAdd("")
          }}
          className="w-48"
        />
        <Select
          items={addonItems}
          value={addonToAdd || null}
          onValueChange={(v) => setAddonToAdd(v ?? "")}
        >
          <SelectTrigger aria-label="Addon" className="flex-1">
            <SelectValue placeholder="Select an addon" />
          </SelectTrigger>
          <SelectContent>
            {addonItems.map((item) => (
              <SelectItem key={item.value} value={item.value}>
                {item.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        <RoleSelect label="Role" value={roleToAdd} onChange={setRoleToAdd} />
        <Button
          type="submit"
          disabled={!addonToAdd}
          loading={grantAddon.isPending}
        >
          Grant
        </Button>
      </form>
      <DataTable
        columns={columns}
        data={addonAccess}
        getRowId={(a) => a.addon_id}
        isLoading={isLoading}
        error={error}
        what="addon access"
        onRetry={refetch}
        empty="No addon access granted yet."
        searchPlaceholder="Filter granted addons"
      />
    </Section>
  )
}

// write adds syncing and building to read; settings and deletion stay with
// the repository owner.
const roleItems: { label: string; value: AddonRole }[] = [
  { label: "Read", value: "read" },
  { label: "Read and sync", value: "write" },
]

function RoleSelect({
  label,
  value,
  disabled,
  onChange,
}: {
  label: string
  value: AddonRole
  disabled?: boolean
  onChange: (role: AddonRole) => void
}) {
  return (
    <Select
      items={roleItems}
      value={value}
      disabled={disabled}
      onValueChange={(v) => v && onChange(v)}
    >
      <SelectTrigger aria-label={label}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent>
        {roleItems.map((item) => (
          <SelectItem key={item.value} value={item.value}>
            {item.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

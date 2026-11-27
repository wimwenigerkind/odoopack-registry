import { useDeferredValue, useState } from "react"
import type { FormEvent } from "react"
import { Link, useParams } from "react-router"
import {
  Button,
  ConfirmDialog,
  EmptyRow,
  Input,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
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
import { VisibilityBadge } from "@/components/visibility-badge"
import { useAddonOptions } from "@/hooks/addons/use-addons"
import { useGrantGroupAddon, useGroupAddons, useRevokeGroupAddon } from "@/hooks/admin/use-group-addons"
import type { AddonRole } from "@/lib/types"
import { formatDate } from "@/lib/utils"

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
      description="What the members of this group may read and sync."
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
      {error ? (
        <QueryError error={error} what="addon access" onRetry={refetch} />
      ) : (
        <Table>
          <THead>
            <TR>
              <TH>Addon</TH>
              <TH>Visibility</TH>
              <TH>Role</TH>
              <TH>Granted</TH>
              <TH>
                <span className="sr-only">Actions</span>
              </TH>
            </TR>
          </THead>
          <TBody>
            {isLoading ? (
              <SkeletonRows columns={5} />
            ) : (addonAccess ?? []).length === 0 ? (
              <EmptyRow columns={5}>No addon access granted yet.</EmptyRow>
            ) : (
              (addonAccess ?? []).map((a) => (
                <TR key={a.addon_id}>
                  <TD className="font-medium">
                    <Link
                      to={`/addons/${a.addon_id}`}
                      className="hover:text-primary"
                    >
                      {a.addon_name}
                    </Link>
                  </TD>
                  <TD>
                    <VisibilityBadge visibility={a.visibility} />
                  </TD>
                  <TD>
                    <RoleSelect
                      label={`Role of ${a.addon_name}`}
                      value={a.role}
                      disabled={grantAddon.isPending && grantAddon.variables?.addon_id === a.addon_id}
                      onChange={(role) =>
                        grantAddon.mutate({ addon_id: a.addon_id, role })
                      }
                    />
                  </TD>
                  <TD className="text-muted-foreground">
                    {formatDate(a.created_at)}
                  </TD>
                  <TD className="text-right">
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
                      description="Members of this group lose what this grant allowed."
                      confirmLabel="Revoke"
                      destructive
                      onConfirm={() => revokeAddon.mutate(a.addon_id)}
                    />
                  </TD>
                </TR>
              ))
            )}
          </TBody>
        </Table>
      )}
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

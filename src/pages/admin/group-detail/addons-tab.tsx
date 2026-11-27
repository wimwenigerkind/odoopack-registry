import { useDeferredValue, useState } from "react"
import type { FormEvent } from "react"
import { Link, useParams } from "react-router"
import {
  Badge,
  Button,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  Input,
  PageSpinner,
  Select,
  Table,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui"
import { QueryError } from "@/components/query-error"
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
            aria-label="Addon"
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

        {isLoading ? (
          <PageSpinner />
        ) : error ? (
          <QueryError error={error} what="addon access" onRetry={refetch} />
        ) : (addonAccess ?? []).length === 0 ? (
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
                return (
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
                      <Badge
                        variant={
                          a.visibility === "public" ? "neutral" : "warning"
                        }
                      >
                        {a.visibility}
                      </Badge>
                    </TD>
                    <TD>
                      <Select
                        aria-label={`Role of ${a.addon_name}`}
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
                      {formatDate(a.created_at)}
                    </TD>
                    <TD className="text-right">
                      <Button
                        variant="destructive-ghost"
                        size="sm"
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

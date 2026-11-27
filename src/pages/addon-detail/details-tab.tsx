import { Boxes, Trash2 } from "lucide-react"
import { Link, useNavigate, useOutletContext } from "react-router"
import { Badge, Button, Card, ConfirmDialog } from "@/components/ui"
import { Detail } from "@/components/meta"
import { DangerZone } from "@/components/danger-zone"
import { useDeleteAddon } from "@/hooks/addons/use-delete-addon"
import type { AddonDetail, AddonVersion } from "@/lib/types"
import { latestVersion } from "@/lib/versions"
import { integrationLabel } from "@/lib/utils"

export function AddonDetailsTab() {
  const addon = useOutletContext<AddonDetail>()
  const deleteAddon = useDeleteAddon()
  const navigate = useNavigate()
  const versions = addon.versions ?? []
  const integration = addon.repo?.integration
  const latest = latestVersion(versions)
  return (
    <div className="flex flex-col gap-6">
      <Card className="p-5">
        <dl className="grid grid-cols-1 gap-x-8 gap-y-4 text-sm sm:grid-cols-2">
          <Detail label="Repository">
            {addon.repo ? (
              <Link
                to={`/repos/${addon.repo.id}`}
                className="break-all text-primary"
              >
                <code>{addon.repo.git_url}</code>
              </Link>
            ) : (
              "-"
            )}
          </Detail>
          <Detail label="Subpath">
            {addon.subpath ? (
              <code>{addon.subpath}</code>
            ) : (
              <span className="text-muted-foreground">(repo root)</span>
            )}
          </Detail>
          <Detail label="Default branch">
            <code>{addon.repo?.default_branch ?? "-"}</code>
          </Detail>
          <Detail label="Integration">
            {integration ? (
              <span>{integrationLabel(integration)}</span>
            ) : (
              <span className="text-muted-foreground">none (anonymous clone)</span>
            )}
          </Detail>
          {latest?.license && (
            <Detail label="License">
              <code>{latest.license}</code>
            </Detail>
          )}
          {latest?.category && (
            <Detail label="Category">{latest.category}</Detail>
          )}
          {latest?.author && <Detail label="Author">{latest.author}</Detail>}
          {latest?.website && (
            <Detail label="Website">
              <a
                href={latest.website}
                target="_blank"
                rel="noreferrer"
                className="break-all text-primary"
              >
                {latest.website}
              </a>
            </Detail>
          )}
        </dl>
      </Card>
      <RequiresSection versions={versions} />
      {addon.can_manage && (
        <DangerZone
          description="Removes the addon, all its versions, and built zipballs. The underlying repo stays."
        >
          <ConfirmDialog
            trigger={
              <Button variant="destructive" loading={deleteAddon.isPending}>
                <Trash2 className="size-4" />
                Delete addon
              </Button>
            }
            title={`Delete addon ${addon.name}?`}
            description="This cannot be undone."
            confirmLabel="Delete addon"
            destructive
            loading={deleteAddon.isPending}
            onConfirm={() =>
              deleteAddon.mutate(addon.id, {
                onSuccess: () => navigate("/"),
              })
            }
          />
        </DangerZone>
      )}
    </div>
  )
}

function RequiresSection({ versions }: { versions: AddonVersion[] }) {
  const target =
    versions.find((v) => v.is_latest) ??
    versions.find((v) => v.status === "ready") ??
    versions[0]
  const deps = target?.depends_resolved ?? []
  if (deps.length === 0) return null

  return (
    <Card>
      <div className="flex items-center gap-2 border-b border-border p-4 font-medium">
        <Boxes className="size-4 text-muted-foreground" />
        Requires
        <span className="font-normal text-muted-foreground">({deps.length})</span>
        {target?.version && (
          <span className="ml-auto text-xs font-normal text-muted-foreground">
            for {target.version}
          </span>
        )}
      </div>
      <ul className="divide-y divide-border">
        {deps.map((dep) => (
          <li
            key={dep.module}
            className="flex items-center justify-between gap-3 px-4 py-2.5 text-sm"
          >
            {dep.addon_id ? (
              <Link
                to={`/addons/${dep.addon_id}`}
                className="font-mono text-primary"
              >
                {dep.module}
              </Link>
            ) : (
              <code className="font-mono text-muted-foreground">{dep.module}</code>
            )}
            {dep.access === "external" && (
              <Badge variant="neutral">external</Badge>
            )}
            {dep.access === "forbidden" && (
              <Badge variant="warning">private</Badge>
            )}
          </li>
        ))}
      </ul>
    </Card>
  )
}

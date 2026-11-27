import { Trash2 } from "lucide-react"
import { Link, useNavigate, useOutletContext } from "react-router"
import { createColumnHelper } from "@tanstack/react-table"
import {
  Badge,
  Button,
  ConfirmDialog,
  Separator,
} from "@/components/ui"
import { DataTable } from "@/components/data-table/data-table"
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header"
import type { Features } from "@/components/data-table/features"
import { Detail } from "@/components/meta"
import { DangerZone } from "@/components/danger-zone"
import { Section } from "@/components/section"
import { useDeleteAddon } from "@/hooks/addons/use-delete-addon"
import type { AddonDetail, AddonVersion, ResolvedDep } from "@/lib/types"
import { latestVersion } from "@/lib/versions"
import { integrationLabel } from "@/lib/utils"

const helper = createColumnHelper<Features, ResolvedDep>()

const requiresColumns = helper.columns([
  helper.accessor("module", {
    header: ({ column }) => <DataTableColumnHeader column={column} title="Module" />,
    cell: ({ row: { original: dep } }) =>
      dep.addon_id ? (
        <Link
          to={`/addons/${dep.addon_id}`}
          className="font-mono text-primary"
        >
          {dep.module}
        </Link>
      ) : (
        <code className="font-mono text-muted-foreground">{dep.module}</code>
      ),
  }),
  helper.display({
    id: "access",
    header: "Access",
    cell: ({ row: { original: dep } }) =>
      dep.access === "external" ? (
        <Badge variant="secondary">external</Badge>
      ) : dep.access === "forbidden" ? (
        <Badge variant="warning">private</Badge>
      ) : (
        <span className="text-muted-foreground">-</span>
      ),
  }),
])

export function AddonDetailsTab() {
  const addon = useOutletContext<AddonDetail>()
  const deleteAddon = useDeleteAddon()
  const navigate = useNavigate()
  const versions = addon.versions ?? []
  const integration = addon.repo?.integration
  const latest = latestVersion(versions)
  return (
    <div className="flex flex-col gap-6">
      <Section title="Details">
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
              <span className="text-muted-foreground">(repository root)</span>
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
      </Section>
      <RequiresSection versions={versions} />
      {addon.can_manage && (
        <>
          <Separator />
          <DangerZone
            title="Delete this addon"
            description="Removes the addon, all its versions, and built zipballs. The underlying repository stays."
          >
            <ConfirmDialog
              trigger={
                <Button variant="destructive-outline" size="sm" loading={deleteAddon.isPending}>
                  <Trash2 className="size-4" />
                  Delete addon
                </Button>
              }
              title={`Delete addon ${addon.name}?`}
              description="This cannot be undone."
              confirmLabel="Delete addon"
              destructive
              onConfirm={() =>
                deleteAddon.mutate(addon.id, {
                  onSuccess: () => navigate("/"),
                })
              }
            />
          </DangerZone>
        </>
      )}
    </div>
  )
}

function RequiresSection({ versions }: { versions: AddonVersion[] }) {
  const target = latestVersion(versions)
  const deps = target?.depends_resolved ?? []
  if (deps.length === 0) return null

  return (
    <>
      <Separator />
      <Section
        title={`Requires (${deps.length})`}
        description={target?.version && `Dependencies of ${target.version}.`}
      >
        <DataTable
          columns={requiresColumns}
          data={deps}
          getRowId={(dep) => dep.module}
          empty="No dependencies."
        />
      </Section>
    </>
  )
}

import { Trash2 } from "lucide-react"
import { Link, useNavigate, useOutletContext } from "react-router"
import {
  Badge,
  Button,
  ConfirmDialog,
  Separator,
  Table,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui"
import { Detail } from "@/components/meta"
import { DangerZone } from "@/components/danger-zone"
import { Section } from "@/components/section"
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
      </Section>
      <RequiresSection versions={versions} />
      {addon.can_manage && (
        <>
          <Separator />
          <DangerZone
            title="Delete this addon"
            description="Removes the addon, all its versions, and built zipballs. The underlying repo stays."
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
              loading={deleteAddon.isPending}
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
  const target =
    versions.find((v) => v.is_latest) ??
    versions.find((v) => v.status === "ready") ??
    versions[0]
  const deps = target?.depends_resolved ?? []
  if (deps.length === 0) return null

  return (
    <>
      <Separator />
      <Section
        title={`Requires (${deps.length})`}
        description={target?.version && `Dependencies of ${target.version}.`}
      >
        <Table>
          <THead>
            <TR>
              <TH>Module</TH>
              <TH>Access</TH>
            </TR>
          </THead>
          <TBody>
            {deps.map((dep) => (
              <TR key={dep.module}>
                <TD>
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
                </TD>
                <TD>
                  {dep.access === "external" ? (
                    <Badge variant="secondary">external</Badge>
                  ) : dep.access === "forbidden" ? (
                    <Badge variant="warning">private</Badge>
                  ) : (
                    <span className="text-muted-foreground">-</span>
                  )}
                </TD>
              </TR>
            ))}
          </TBody>
        </Table>
      </Section>
    </>
  )
}

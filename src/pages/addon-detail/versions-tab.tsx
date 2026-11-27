import { Download, Trash2 } from "lucide-react"
import { useOutletContext } from "react-router"
import {
  Badge,
  Button,
  ConfirmDialog,
  EmptyRow,
  Table,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui"
import { Section } from "@/components/section"
import { StatusBadge } from "@/components/status-badge"
import { useDeleteVersion } from "@/hooks/addons/use-delete-version"
import { BACKEND_BASE } from "@/lib/api"
import type { AddonDetail } from "@/lib/types"
import { formatDate } from "@/lib/utils"

export function AddonVersionsTab() {
  const addon = useOutletContext<AddonDetail>()
  const deleteVersion = useDeleteVersion(addon.id)
  const versions = addon.versions ?? []
  return (
    <Section
      title="Versions"
      description="One version per tag or branch the last sync found."
    >
      <Table>
        <THead>
          <TR>
            <TH>Version</TH>
            <TH>Ref</TH>
            <TH>Status</TH>
            <TH>Size</TH>
            <TH>Built</TH>
            <TH>
              <span className="sr-only">Download</span>
            </TH>
            {addon.can_manage && (
              <TH>
                <span className="sr-only">Actions</span>
              </TH>
            )}
          </TR>
        </THead>
        <TBody>
          {versions.length === 0 ? (
            <EmptyRow columns={addon.can_manage ? 7 : 6}>
              No versions yet. Sync the addon to discover tags and branches.
            </EmptyRow>
          ) : (
            versions.map((v) => (
              <TR key={v.id}>
                <TD className="font-medium">
                  <span className="inline-flex items-center gap-2">
                    {v.version}
                    {v.is_latest && <Badge variant="success">latest</Badge>}
                  </span>
                </TD>
                <TD className="text-muted-foreground">
                  <span className="text-xs">{v.ref_type}</span>{" "}
                  <code className="text-xs">{v.ref_value.slice(0, 8)}</code>
                </TD>
                <TD>
                  <StatusBadge status={v.status} />
                </TD>
                <TD className="text-muted-foreground">{formatSize(v.size_bytes)}</TD>
                <TD className="text-muted-foreground">
                  {v.built_at
                    ? formatDate(v.built_at)
                    : "-"}
                </TD>
                <TD>
                  {v.status === "ready" ? (
                    <a
                      href={`${BACKEND_BASE}/api/v1/addons/${addon.id}/versions/${encodeURIComponent(v.version)}/download`}
                      className="inline-flex items-center gap-1 text-primary"
                    >
                      <Download className="size-4" />
                      Download
                    </a>
                  ) : (
                    <span className="text-muted-foreground">-</span>
                  )}
                </TD>
                {addon.can_manage && (
                  <TD className="text-right">
                    <ConfirmDialog
                      trigger={
                        <Button
                          loading={deleteVersion.isPending && deleteVersion.variables === v.version}
                          variant="destructive-ghost"
                          size="sm"
                          aria-label={`Delete version ${v.version}`}
                        >
                          <Trash2 className="size-4" />
                        </Button>
                      }
                      title={`Delete version ${v.version}?`}
                      description="This removes the version and its built zipball."
                      confirmLabel="Delete"
                      destructive
                      onConfirm={() => deleteVersion.mutate(v.version)}
                    />
                  </TD>
                )}
              </TR>
            ))
          )}
        </TBody>
      </Table>
    </Section>
  )
}

function formatSize(bytes?: number): string {
  if (!bytes) return "-"
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

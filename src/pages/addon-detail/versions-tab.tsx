import { Download, Trash2 } from "lucide-react"
import { useMemo } from "react"
import { useOutletContext } from "react-router"
import { createColumnHelper } from "@tanstack/react-table"
import {
  Badge,
  Button,
  ConfirmDialog,
} from "@/components/ui"
import { DataTable } from "@/components/data-table/data-table"
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header"
import type { Features } from "@/components/data-table/features"
import { Section } from "@/components/section"
import { StatusBadge } from "@/components/status-badge"
import { useDeleteVersion } from "@/hooks/addons/use-delete-version"
import { BACKEND_BASE } from "@/lib/api"
import type { AddonDetail, AddonVersion } from "@/lib/types"
import { formatDate } from "@/lib/utils"

const helper = createColumnHelper<Features, AddonVersion>()

export function AddonVersionsTab() {
  const addon = useOutletContext<AddonDetail>()
  const deleteVersion = useDeleteVersion(addon.id)

  const columns = useMemo(
    () =>
      helper.columns([
        helper.accessor("version", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Version" />,
          meta: { className: "font-medium" },
          cell: ({ row: { original: v } }) => (
            <span className="inline-flex items-center gap-2">
              {v.version}
              {v.is_latest && <Badge variant="success">latest</Badge>}
            </span>
          ),
        }),
        helper.display({
          id: "ref",
          header: "Ref",
          meta: { className: "text-muted-foreground" },
          cell: ({ row: { original: v } }) => (
            <>
              <span className="text-xs">{v.ref_type}</span>{" "}
              <code className="text-xs">{v.ref_value.slice(0, 8)}</code>
            </>
          ),
        }),
        helper.display({
          id: "status",
          header: "Status",
          cell: ({ row: { original: v } }) => <StatusBadge status={v.status} />,
        }),
        helper.display({
          id: "size",
          header: "Size",
          meta: { className: "text-muted-foreground" },
          cell: ({ row: { original: v } }) => formatSize(v.size_bytes),
        }),
        helper.accessor("built_at", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Built" />,
          sortDescFirst: true,
          meta: { className: "text-muted-foreground" },
          cell: ({ getValue }) => {
            const builtAt = getValue()
            return builtAt ? formatDate(builtAt) : "-"
          },
        }),
        helper.display({
          id: "download",
          header: () => <span className="sr-only">Download</span>,
          cell: ({ row: { original: v } }) =>
            v.status === "ready" ? (
              <a
                href={`${BACKEND_BASE}/api/v1/addons/${addon.id}/versions/${encodeURIComponent(v.version)}/download`}
                className="inline-flex items-center gap-1 text-primary"
              >
                <Download className="size-4" />
                Download
              </a>
            ) : (
              <span className="text-muted-foreground">-</span>
            ),
        }),
        ...(addon.can_manage
          ? [
              helper.display({
                id: "actions",
                header: () => <span className="sr-only">Actions</span>,
                meta: { className: "text-right" },
                cell: ({ row: { original: v } }) => (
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
                ),
              }),
            ]
          : []),
      ]),
    [addon.id, addon.can_manage, deleteVersion],
  )

  return (
    <Section
      title="Versions"
      description="One version per tag or branch the last sync found."
    >
      <DataTable
        columns={columns}
        data={addon.versions}
        getRowId={(v) => v.id}
        empty="No versions yet. Sync the addon to discover tags and branches."
        searchPlaceholder="Search versions"
      />
    </Section>
  )
}

function formatSize(bytes?: number): string {
  if (!bytes) return "-"
  if (bytes < 1024) return `${bytes} B`
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`
  return `${(bytes / 1024 / 1024).toFixed(1)} MB`
}

import { useMemo } from "react"
import { createColumnHelper } from "@tanstack/react-table"
import {
  Button,
  buttonVariants,
  ConfirmDialog,
} from "@/components/ui"
import { DataTable } from "@/components/data-table/data-table"
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header"
import type { Features } from "@/components/data-table/features"
import { Section } from "@/components/section"
import {
  useDeleteIntegration,
  useIntegrationProviders,
  useIntegrations,
} from "@/hooks/integrations/use-integrations"
import { BACKEND_BASE } from "@/lib/api"
import type { OAuthIntegration } from "@/lib/types"
import { cn, formatDate, integrationLabel } from "@/lib/utils"

const helper = createColumnHelper<Features, OAuthIntegration>()

export function ProfileIntegrationsTab() {
  const { data: integrations, isLoading, error, refetch } = useIntegrations()
  const { data: providersData, error: providersError } = useIntegrationProviders()
  const deleteIntegration = useDeleteIntegration()

  const providers = providersData?.providers ?? []
  const connectHref = (provider: string) =>
    `${BACKEND_BASE}/integrations/${provider}/connect?return_to=${encodeURIComponent("/profile/integrations")}`

  const columns = useMemo(
    () =>
      helper.columns([
        helper.accessor("provider", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Provider" />,
          meta: { className: "font-medium capitalize" },
        }),
        helper.accessor("account_name", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Account" />,
          meta: { className: "text-muted-foreground" },
          cell: ({ getValue }) => getValue() || "-",
        }),
        helper.accessor("created_at", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Connected" />,
          sortDescFirst: true,
          meta: { className: "text-muted-foreground" },
          cell: ({ getValue }) => formatDate(getValue()),
        }),
        helper.display({
          id: "actions",
          header: () => <span className="sr-only">Actions</span>,
          meta: { className: "text-right" },
          cell: ({ row: { original: i } }) => (
            <ConfirmDialog
              trigger={
                <Button
                  loading={deleteIntegration.isPending && deleteIntegration.variables === i.id}
                  variant="destructive-ghost"
                  size="sm"
                  aria-label={`Disconnect ${integrationLabel(i)}`}
                >
                  Disconnect
                </Button>
              }
              title={`Disconnect ${i.provider}?`}
              description={i.account_name || undefined}
              confirmLabel="Disconnect"
              destructive
              onConfirm={() => deleteIntegration.mutate(i.id)}
            />
          ),
        }),
      ]),
    [deleteIntegration],
  )

  return (
    <Section
      title="Git integrations"
      description="Connect a git provider so the registry can clone your private repositories when syncing addons."
      actions={
        providersError ? (
          <span className="text-sm text-destructive">
            Could not load providers: {providersError.message}
          </span>
        ) : (
          providers.map((p) => (
            <a
              key={p.name}
              href={connectHref(p.name)}
              className={cn(
                buttonVariants({ variant: "outline", size: "sm" }),
                "capitalize",
              )}
            >
              Connect {p.name}
            </a>
          ))
        )
      }
    >
      <DataTable
        columns={columns}
        data={integrations}
        getRowId={(i) => i.id}
        isLoading={isLoading}
        error={error}
        what="integrations"
        onRetry={refetch}
        empty={
          providersData && providers.length === 0
            ? "No integration providers configured on this server."
            : "No integrations connected."
        }
      />
    </Section>
  )
}

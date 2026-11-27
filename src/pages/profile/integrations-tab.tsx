import {
  Button,
  buttonVariants,
  ConfirmDialog,
  EmptyRow,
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
import {
  useDeleteIntegration,
  useIntegrationProviders,
  useIntegrations,
} from "@/hooks/integrations/use-integrations"
import { BACKEND_BASE } from "@/lib/api"
import { cn, formatDate, integrationLabel } from "@/lib/utils"

export function ProfileIntegrationsTab() {
  const { data: integrations, isLoading, error, refetch } = useIntegrations()
  const { data: providersData, error: providersError } = useIntegrationProviders()
  const deleteIntegration = useDeleteIntegration()

  const providers = providersData?.providers ?? []
  const connectHref = (provider: string) =>
    `${BACKEND_BASE}/integrations/${provider}/connect?return_to=${encodeURIComponent("/profile/integrations")}`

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
      {error ? (
        <QueryError error={error} what="integrations" onRetry={refetch} />
      ) : (
        <Table>
          <THead>
            <TR>
              <TH>Provider</TH>
              <TH>Account</TH>
              <TH>Connected</TH>
              <TH>
                <span className="sr-only">Actions</span>
              </TH>
            </TR>
          </THead>
          <TBody>
            {isLoading ? (
              <SkeletonRows columns={4} />
            ) : !integrations || integrations.length === 0 ? (
              <EmptyRow columns={4}>
                {providersData && providers.length === 0
                  ? "No integration providers configured on this server."
                  : "No integrations connected."}
              </EmptyRow>
            ) : (
              integrations.map((i) => (
                <TR key={i.id}>
                  <TD className="font-medium capitalize">{i.provider}</TD>
                  <TD className="text-muted-foreground">
                    {i.account_name || "-"}
                  </TD>
                  <TD className="text-muted-foreground">
                    {formatDate(i.created_at)}
                  </TD>
                  <TD className="text-right">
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

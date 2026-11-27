import { Plug, Trash2 } from "lucide-react"
import {
  Badge,
  Button,
  buttonVariants,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  CardDescription,
  ConfirmDialog,
  Spinner,
} from "@/components/ui"
import {
  useDeleteIntegration,
  useIntegrationProviders,
  useIntegrations,
} from "@/hooks/integrations/use-integrations"
import { BACKEND_BASE } from "@/lib/api"
import { cn } from "@/lib/utils"
import type { OAuthIntegration } from "@/lib/types"

export function ProfileIntegrationsTab() {
  const { data: integrations, isLoading, isError } = useIntegrations()
  const {
    data: providersData,
    isLoading: providersLoading,
    isError: providersError,
    error: providersErr,
  } = useIntegrationProviders()
  const deleteIntegration = useDeleteIntegration()

  const providers = providersData?.providers ?? []
  const connectHref = (provider: string) =>
    `${BACKEND_BASE}/integrations/${provider}/connect?return_to=${encodeURIComponent("/profile/integrations")}`

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <Plug className="size-4 text-muted-foreground" />
          Git integrations
        </CardTitle>
        <CardDescription>
          Connect a git provider so the registry can clone your private repos
          when syncing addons.
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        {providersLoading ? (
          <div className="flex justify-center py-2">
            <Spinner />
          </div>
        ) : providersError ? (
          <p className="text-sm text-destructive">
            Could not load providers: {providersErr?.message}
          </p>
        ) : providers.length === 0 ? (
          <p className="text-sm text-muted-foreground">
            No integration providers configured on this server.
          </p>
        ) : (
          <div className="flex flex-wrap items-center gap-2">
            <span className="text-sm text-muted-foreground">Connect:</span>
            {providers.map((p) => (
              <a
                key={p.name}
                href={connectHref(p.name)}
                className={cn(
                  buttonVariants({ variant: "secondary", size: "sm" }),
                  "capitalize",
                )}
              >
                {p.name}
              </a>
            ))}
          </div>
        )}

        {isLoading ? (
          <div className="flex justify-center py-4">
            <Spinner />
          </div>
        ) : isError ? (
          <p className="text-sm text-destructive">Could not load integrations.</p>
        ) : !integrations || integrations.length === 0 ? (
          <p className="text-sm text-muted-foreground">No integrations connected.</p>
        ) : (
          <div className="flex flex-col gap-3">
            {integrations.map((i) => (
              <IntegrationPanel
                key={i.id}
                integration={i}
                onDisconnect={() => deleteIntegration.mutate(i.id)}
                disconnectPending={deleteIntegration.isPending}
              />
            ))}
          </div>
        )}
      </CardContent>
    </Card>
  )
}

function IntegrationPanel({
  integration: i,
  onDisconnect,
  disconnectPending,
}: {
  integration: OAuthIntegration
  onDisconnect: () => void
  disconnectPending: boolean
}) {
  return (
    <div className="flex items-center justify-between gap-2 rounded-lg border border-border p-4">
      <div className="flex flex-wrap items-center gap-2">
        <span className="font-medium capitalize">{i.provider}</span>
        {i.account_name && <Badge variant="accent">{i.account_name}</Badge>}
        <span className="text-xs text-muted-foreground">
          connected {new Date(i.created_at).toLocaleDateString()}
        </span>
      </div>
      <ConfirmDialog
        trigger={
          <Button variant="ghost" size="sm">
            <Trash2 className="size-4" />
            Disconnect
          </Button>
        }
        title={`Disconnect ${i.provider}?`}
        description={i.account_name || undefined}
        confirmLabel="Disconnect"
        destructive
        loading={disconnectPending}
        onConfirm={onDisconnect}
      />
    </div>
  )
}

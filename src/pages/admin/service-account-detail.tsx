import { KeyRound, UsersRound, Workflow } from "lucide-react"
import { Outlet, useParams } from "react-router"
import { DangerZone } from "@/components/danger-zone"
import { PageHeader } from "@/components/page-header"
import { SuspendServiceAccount } from "@/components/suspend-service-account"
import { Badge, PageSpinner } from "@/components/ui"
import { TabNav } from "@/components/tab-nav"
import { QueryError } from "@/components/query-error"
import { useServiceAccount, useServiceAccountTokens } from "@/hooks/admin/use-service-accounts"
import { useWorkloadIdentityBindings } from "@/hooks/admin/use-workload-identity"
import { formatDateTime } from "@/lib/utils"

export default function AdminServiceAccountDetailPage() {
  const { id = "" } = useParams()
  const { data: account, isLoading, error, refetch } = useServiceAccount(id)
  const { data: tokens } = useServiceAccountTokens(id)
  const { data: bindings } = useWorkloadIdentityBindings(id)

  if (isLoading) return <PageSpinner />
  if (!account) return <QueryError error={error} what="service account" onRetry={refetch} />

  const base = `/admin/service-accounts/${account.id}`
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={
          <span className="inline-flex items-center gap-2">
            {account.name}
            {account.suspended_at && <Badge variant="warning">Suspended</Badge>}
          </span>
        }
        breadcrumbs={[
          { label: "Administration" },
          { label: "Service accounts", to: "/admin/service-accounts" },
          { label: account.name },
        ]}
      />
      <TabNav
        label="Service account"
        className="-mt-2 border-b border-border"
        tabs={[
          { label: "Tokens", to: base, count: tokens?.length, icon: KeyRound },
          { label: "Groups", to: `${base}/groups`, count: account.groups.length, icon: UsersRound },
          {
            label: "Workload identity",
            to: `${base}/workload-identity`,
            count: bindings?.length,
            icon: Workflow,
          },
        ]}
      />
      <Outlet context={account} />
      <DangerZone
        title={account.suspended_at ? "Resume this service account" : "Suspend this service account"}
        description={
          account.suspended_at
            ? `Suspended since ${formatDateTime(account.suspended_at)}. Resuming makes its tokens work again.`
            : "Refuses every token of this service account at once, including those of running CI jobs, until it is resumed."
        }
      >
        <SuspendServiceAccount account={account} variant="outline" />
      </DangerZone>
    </div>
  )
}

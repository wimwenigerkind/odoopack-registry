import { Bot, Package, Users } from "lucide-react"
import { Outlet, useParams } from "react-router"
import { PageHeader } from "@/components/page-header"
import { PageSpinner } from "@/components/ui"
import { TabNav } from "@/components/tab-nav"
import { QueryError } from "@/components/query-error"
import { useGroupAddons } from "@/hooks/admin/use-group-addons"
import { useGroupMembers } from "@/hooks/admin/use-group-members"
import { useGroup } from "@/hooks/admin/use-group"
import { useGroupServiceAccounts } from "@/hooks/admin/use-service-accounts"

export default function AdminGroupDetailPage() {
  const { id = "" } = useParams()
  const { data: group, isLoading, error, refetch } = useGroup(id)
  const { data: members } = useGroupMembers(id)
  const { data: addonAccess } = useGroupAddons(id)
  const { data: accounts } = useGroupServiceAccounts(id)

  if (isLoading)
    return <PageSpinner />
  if (!group) return <QueryError error={error} what="group" onRetry={refetch} />

  const base = `/admin/groups/${group.id}`
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={group.name}
        breadcrumbs={[
          { label: "Administration" },
          { label: "Groups", to: "/admin/groups" },
          { label: group.name },
        ]}
      />
      <TabNav
        label="Group"
        className="-mt-2 border-b border-border"
        tabs={[
          { label: "Members", to: base, count: members?.length, icon: Users },
          { label: "Addon access", to: `${base}/addons`, count: addonAccess?.length, icon: Package },
          { label: "Service accounts", to: `${base}/service-accounts`, count: accounts?.length, icon: Bot },
        ]}
      />
      <Outlet />
    </div>
  )
}

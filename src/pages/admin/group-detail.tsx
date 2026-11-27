import { Package, Users } from "lucide-react"
import { Outlet, useParams } from "react-router"
import { PageHeader } from "@/components/page-header"
import { Spinner } from "@/components/ui"
import { TabNav } from "@/components/tab-nav"
import { useGroupAddons } from "@/hooks/admin/use-group-addons"
import { useGroupMembers } from "@/hooks/admin/use-group-members"
import { useGroup } from "@/hooks/admin/use-group"

export const dangerGhost = "text-destructive hover:bg-destructive/10 hover:text-destructive"

export default function AdminGroupDetailPage() {
  const { id = "" } = useParams()
  const { data: group, isLoading, isError } = useGroup(id)
  const { data: members } = useGroupMembers(id)
  const { data: addonAccess } = useGroupAddons(id)

  if (isLoading)
    return (
      <div className="flex justify-center py-16">
        <Spinner className="size-6" />
      </div>
    )
  if (isError) return <p className="text-destructive">Could not load group.</p>
  if (!group) return <p>Group not found.</p>

  const base = `/admin/groups/${group.id}`
  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={group.name}
        breadcrumbs={[
          { label: "Administration" },
          { label: "Users and groups", to: "/admin/groups" },
          { label: group.name },
        ]}
      />
      <TabNav
        className="-mt-2 border-b border-border"
        tabs={[
          { label: "Members", to: base, count: members?.length, icon: Users },
          { label: "Addon access", to: `${base}/addons`, count: addonAccess?.length, icon: Package },
        ]}
      />
      <Outlet />
    </div>
  )
}

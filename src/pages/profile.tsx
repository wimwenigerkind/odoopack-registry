import { FolderGit2, KeyRound, Link2, Plug } from "lucide-react"
import { Navigate, Outlet, useLocation } from "react-router"
import { PageHeader } from "@/components/page-header"
import { QueryError } from "@/components/query-error"
import { UserAvatar } from "@/components/user-avatar"
import { TabNav } from "@/components/tab-nav"
import type { Tab } from "@/components/tab-nav"
import { Badge, PageSpinner } from "@/components/ui"
import { useMe } from "@/hooks/auth/use-me"
import { useIntegrations } from "@/hooks/integrations/use-integrations"
import { useMyRepos } from "@/hooks/repos/use-my-repos"
import { useTokens } from "@/hooks/tokens/use-tokens"
import { formatDate } from "@/lib/utils"

export default function ProfilePage() {
  const { data: user, isLoading, error, refetch } = useMe()
  const { data: repos } = useMyRepos()
  const { data: tokens } = useTokens()
  const { data: integrations } = useIntegrations()
  const location = useLocation()

  if (isLoading) return <PageSpinner />
  if (error) return <QueryError error={error} what="profile" onRetry={refetch} />
  if (!user) {
    const returnTo = location.pathname + location.search
    return <Navigate to={`/login?return_to=${encodeURIComponent(returnTo)}`} replace />
  }

  const name = user.username || user.email || "Profile"
  const tabs: Tab[] = [
    { label: "Repositories", to: "/profile", count: repos?.length, icon: FolderGit2 },
    { label: "API tokens", to: "/profile/tokens", count: tokens?.length, icon: KeyRound },
    { label: "Accounts", to: "/profile/accounts", count: user.identities?.length, icon: Link2 },
    { label: "Integrations", to: "/profile/integrations", count: integrations?.length, icon: Plug },
  ]

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title={
          <span className="flex items-center gap-3">
            <UserAvatar hash={user.gravatar_hash} name={name} pixels={40} className="size-10" />
            {name}
          </span>
        }
        description={user.email}
        breadcrumbs={[{ label: "Profile" }]}
        actions={
          <>
            {user.is_admin && <Badge variant="accent">admin</Badge>}
            <Badge variant="secondary">Since {formatDate(user.created_at)}</Badge>
          </>
        }
      />
      <TabNav label="Profile" className="-mt-2 border-b border-border" tabs={tabs} />
      <Outlet />
    </div>
  )
}

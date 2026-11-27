import { FolderGit2, KeyRound, Link2, Plug } from "lucide-react"
import { Outlet } from "react-router"
import { Avatar } from "@/components/avatar"
import { TabNav } from "@/components/tab-nav"
import type { Tab } from "@/components/tab-nav"
import { Badge, Card, Spinner } from "@/components/ui"
import { useMe } from "@/hooks/auth/use-me"
import { useIntegrations } from "@/hooks/integrations/use-integrations"
import { useMyRepos } from "@/hooks/repos/use-my-repos"
import { useTokens } from "@/hooks/tokens/use-tokens"

export default function ProfilePage() {
  const { data: user, isLoading, isError } = useMe()
  const { data: repos } = useMyRepos()
  const { data: tokens } = useTokens()
  const { data: integrations } = useIntegrations()

  if (isLoading)
    return (
      <div className="flex justify-center py-16">
        <Spinner className="size-6" />
      </div>
    )
  if (isError) return <p className="text-destructive">Could not load profile.</p>
  if (!user) return <p>You must be logged in.</p>

  const tabs: Tab[] = [
    { label: "Repositories", to: "/profile", count: repos?.length, icon: FolderGit2 },
    { label: "API tokens", to: "/profile/tokens", count: tokens?.length, icon: KeyRound },
    { label: "Accounts", to: "/profile/accounts", count: user.identities?.length, icon: Link2 },
    { label: "Integrations", to: "/profile/integrations", count: integrations?.length, icon: Plug },
  ]

  return (
    <div className="flex flex-col gap-6">
      <Card className="overflow-hidden p-0">
        <div className="h-24 bg-gradient-to-r from-primary/25 via-primary/10 to-transparent" />
        <div className="-mt-10 flex flex-wrap items-end gap-4 px-6 pb-4">
          <div className="overflow-hidden rounded-2xl bg-card ring-4 ring-card">
            <Avatar hash={user.gravatar_hash} size={80} />
          </div>
          <div className="min-w-0 flex-1 pb-1">
            <h1 className="truncate text-2xl font-semibold tracking-tight">
              {user.username || user.email}
            </h1>
            <p className="truncate text-sm text-muted-foreground">{user.email}</p>
          </div>
          <div className="flex flex-wrap items-center gap-2 pb-1">
            {user.is_admin && <Badge variant="accent">admin</Badge>}
            <Badge variant="neutral">
              Since {new Date(user.created_at).toLocaleDateString()}
            </Badge>
          </div>
        </div>
        <TabNav className="border-t border-border px-4" tabs={tabs} />
      </Card>

      <Outlet />
    </div>
  )
}

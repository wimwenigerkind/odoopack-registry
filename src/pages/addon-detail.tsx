import { Boxes, FileText, Info, Pencil, RefreshCw } from "lucide-react"
import { Link, Outlet, useParams } from "react-router"
import { UserAvatar } from "@/components/user-avatar"
import { PageHeader } from "@/components/page-header"
import { MetaCell } from "@/components/meta"
import { TabNav } from "@/components/tab-nav"
import { Button, buttonVariants, Card, CopyButton, Skeleton } from "@/components/ui"
import { useAddon } from "@/hooks/addons/use-addon"
import { useSyncAddon } from "@/hooks/addons/use-sync-addon"
import { latestVersion } from "@/lib/versions"
import { VisibilityBadge } from "@/components/visibility-badge"
import { QueryError } from "@/components/query-error"

export default function AddonDetailPage() {
  const { id = "" } = useParams()
  const { data: addon, isLoading, error, refetch } = useAddon(id)
  const sync = useSyncAddon(id)

  if (isLoading) return <DetailSkeleton />
  if (!addon) return <QueryError error={error} what="addon" onRetry={refetch} />

  const base = `/addons/${addon.id}`
  const versions = addon.versions ?? []
  const latest = latestVersion(versions)
  const seriesList = Array.from(
    new Set(
      versions
        .filter((v) => v.status === "ready")
        .map((v) => v.series)
        .filter((s): s is string => Boolean(s)),
    ),
  )

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        breadcrumbs={[
          { label: "Addons", to: "/" },
          { label: addon.name },
        ]}
        title={
          <span className="flex items-center gap-3">
            {addon.name}
            <VisibilityBadge visibility={addon.visibility} />
          </span>
        }
        description={latest?.summary || undefined}
        actions={
          addon.can_write || addon.can_manage ? (
            <>
              {addon.can_write && (
                <Button
                  variant="secondary"
                  loading={sync.isPending}
                  onClick={() => sync.mutate()}
                >
                  {!sync.isPending && <RefreshCw className="size-4" />}
                  Sync
                </Button>
              )}
              {addon.can_manage && (
                <Link
                  to={`/addons/${addon.id}/edit`}
                  className={buttonVariants({ variant: "secondary" })}
                >
                  <Pencil className="size-4" />
                  Edit
                </Link>
              )}
            </>
          ) : undefined
        }
      />

      <div className="flex items-center gap-2 text-sm text-muted-foreground">
        <UserAvatar
          hash={addon.repo?.owner?.gravatar_hash}
          name={addon.repo?.owner?.username ?? "?"}
          pixels={20}
          className="size-5"
        />
        {addon.repo?.owner?.username ?? "-"}
      </div>

      <Card className="gap-0 divide-y divide-border py-0 sm:flex-row sm:divide-x sm:divide-y-0">
        <MetaCell label="Latest version" value={latest?.version ?? "-"} />
        <MetaCell
          label="Series"
          value={seriesList.length ? seriesList.join(", ") : "-"}
        />
        <MetaCell label="License" value={latest?.license ?? "-"} />
        <MetaCell label="Versions" value={String(versions.length)} />
      </Card>

      <InstallSnippet name={addon.name} />

      <TabNav
        label="Addon"
        className="border-b border-border"
        tabs={[
          { label: "Readme", to: base, icon: FileText },
          { label: "Versions", to: `${base}/versions`, count: versions.length, icon: Boxes },
          { label: "Details", to: `${base}/details`, icon: Info },
        ]}
      />
      <Outlet context={addon} />
    </div>
  )
}

function InstallSnippet({ name }: { name: string }) {
  const cmd = `odoopack add ${name}`
  return (
    <div className="flex items-center gap-2 rounded-lg border border-border bg-card px-3 py-1.5 font-mono text-sm">
      <span className="select-none text-muted-foreground">$</span>
      <code className="flex-1 truncate">{cmd}</code>
      <CopyButton value={cmd} />
    </div>
  )
}

function DetailSkeleton() {
  return (
    <div className="flex flex-col gap-6">
      <Skeleton className="h-4 w-16" />
      <div className="flex flex-col gap-2">
        <Skeleton className="h-8 w-64" />
        <Skeleton className="h-4 w-40" />
      </div>
      <Skeleton className="h-10 w-full" />
      <Skeleton className="h-48 w-full rounded-xl" />
      <Skeleton className="h-32 w-full rounded-xl" />
    </div>
  )
}

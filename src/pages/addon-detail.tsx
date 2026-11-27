import { Boxes, FileText, Info, Pencil, RefreshCw } from "lucide-react"
import { Link, Outlet, useParams } from "react-router"
import { Avatar } from "@/components/avatar"
import { PageHeader } from "@/components/page-header"
import { TabNav } from "@/components/tab-nav"
import { Badge, Button, buttonVariants, Card, CopyButton, Skeleton } from "@/components/ui"
import { useAddon } from "@/hooks/addons/use-addon"
import { useSyncAddon } from "@/hooks/addons/use-sync-addon"
import { latestVersion } from "@/lib/versions"

export default function AddonDetailPage() {
  const { id = "" } = useParams()
  const { data: addon, isLoading, isError } = useAddon(id)
  const sync = useSyncAddon(id)

  if (isLoading) return <DetailSkeleton />
  if (isError) return <p className="text-destructive">Could not load addon.</p>
  if (!addon) return <p>Addon not found.</p>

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
            <Badge
              variant={addon.visibility === "public" ? "neutral" : "warning"}
            >
              {addon.visibility}
            </Badge>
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
        <Avatar hash={addon.repo?.owner?.gravatar_hash} size={20} />
        {addon.repo?.owner?.username ?? "-"}
      </div>

      <Card className="divide-y divide-border sm:flex sm:divide-x sm:divide-y-0">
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

function MetaCell({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0 flex-1 p-4">
      <div className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
        {label}
      </div>
      <div className="mt-1 truncate font-medium" title={value}>
        {value}
      </div>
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

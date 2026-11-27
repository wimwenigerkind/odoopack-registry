import { Package, Plus } from "lucide-react"
import { Link, useSearchParams } from "react-router"
import {
  Badge,
  Button,
  buttonVariants,
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardFooter,
  CardHeader,
  CardTitle,
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Skeleton,
} from "@/components/ui"
import { PageHeader } from "@/components/page-header"
import { useAddons } from "@/hooks/addons/use-addons"
import { useSeries } from "@/hooks/addons/use-series"
import { useMe } from "@/hooks/auth/use-me"
import type { Addon } from "@/lib/types"
import { latestVersion } from "@/lib/versions"
import { formatDate } from "@/lib/utils"
import { VisibilityBadge } from "@/components/visibility-badge"
import { QueryError } from "@/components/query-error"

export default function HomePage() {
  const { data: user } = useMe()
  const { data: seriesOptions } = useSeries()
  const [params, setParams] = useSearchParams()

  const q = params.get("q")?.trim() ?? ""
  const series = params.get("series") ?? ""

  const seriesFilterOptions =
    series && !(seriesOptions ?? []).includes(series)
      ? [series, ...(seriesOptions ?? [])]
      : (seriesOptions ?? [])
  const seriesItems = [
    { label: "All series", value: null },
    ...seriesFilterOptions.map((s) => ({ label: s, value: s })),
  ]

  const {
    data,
    isLoading,
    error,
    refetch,
    fetchNextPage,
    hasNextPage,
    isFetchingNextPage,
  } = useAddons({ q, series })
  const addons = data?.pages.flatMap((p) => p.data) ?? []

  const setParam = (key: string, value: string) => {
    const next = new URLSearchParams(params)
    if (value) next.set(key, value)
    else next.delete(key)
    setParams(next)
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Addons"
        description="Browse and install Odoo addons."
        breadcrumbs={[{ label: "Addons" }]}
        actions={
          user ? (
            <Link to="/addons/new" className={buttonVariants()}>
              <Plus className="size-4" />
              Register addon
            </Link>
          ) : undefined
        }
      />

      <div className="flex flex-wrap items-center justify-between gap-3">
        <Select
          items={seriesItems}
          value={series || null}
          onValueChange={(v) => setParam("series", v ?? "")}
        >
          <SelectTrigger aria-label="Odoo series">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {seriesItems.map((item) => (
              <SelectItem key={item.value ?? "none"} value={item.value}>
                {item.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
        {!isLoading && addons.length > 0 && (
          <span className="text-sm text-muted-foreground">
            {addons.length}
            {hasNextPage ? "+" : ""} addon{addons.length === 1 ? "" : "s"}
          </span>
        )}
      </div>

      {isLoading ? (
        <LoadingGrid />
      ) : error && addons.length === 0 ? (
        <QueryError error={error} what="addons" onRetry={refetch} />
      ) : addons.length === 0 ? (
        <Empty className="border">
          <EmptyHeader>
            <EmptyMedia variant="icon">
              <Package />
            </EmptyMedia>
            <EmptyTitle>{q ? `No addons match "${q}"` : "No addons yet"}</EmptyTitle>
            <EmptyDescription>
              {q || series
                ? "Try a different search term or filter."
                : user
                  ? "Register your first addon to get started."
                  : "Nothing to browse yet."}
            </EmptyDescription>
          </EmptyHeader>
          {!q && !series && user && (
            <EmptyContent>
              <Link to="/addons/new" className={buttonVariants()}>
                <Plus className="size-4" />
                Register addon
              </Link>
            </EmptyContent>
          )}
        </Empty>
      ) : (
        <>
          <div className="grid auto-rows-fr gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5">
            {addons.map((addon) => (
              <AddonCard key={addon.id} addon={addon} />
            ))}
          </div>
          {hasNextPage && (
            <div className="flex justify-center">
              <Button
                variant="secondary"
                loading={isFetchingNextPage}
                onClick={() => fetchNextPage()}
              >
                Load more
              </Button>
            </div>
          )}
        </>
      )}
    </div>
  )
}

function AddonCard({ addon }: { addon: Addon }) {
  const versions = addon.versions ?? []
  const count = versions.length
  const ready = versions.filter((v) => v.status === "ready")
  const latest = latestVersion(versions)
  const seriesList = Array.from(
    new Set(ready.map((v) => v.series).filter((s): s is string => Boolean(s))),
  ).slice(0, 4)

  return (
    <Link to={`/addons/${addon.id}`} className="group block h-full">
      <Card className="h-full transition-colors group-hover:ring-primary/50">
        <CardHeader>
          <CardTitle className="truncate group-hover:text-primary">{addon.name}</CardTitle>
          {latest?.summary && (
            <CardDescription className="line-clamp-2">{latest.summary}</CardDescription>
          )}
          <CardAction>
            <VisibilityBadge visibility={addon.visibility} />
          </CardAction>
        </CardHeader>
        {seriesList.length > 0 && (
          <CardContent className="flex flex-wrap gap-1">
            {seriesList.map((s) => (
              <Badge key={s} variant="accent">
                {s}
              </Badge>
            ))}
          </CardContent>
        )}
        <CardFooter className="mt-auto justify-between gap-2 text-xs text-muted-foreground">
          <span className="truncate">
            {latest?.version && `v${latest.version} · `}
            {count} version{count === 1 ? "" : "s"}
          </span>
          <span className="shrink-0">{formatDate(addon.updated_at)}</span>
        </CardFooter>
      </Card>
    </Link>
  )
}

function LoadingGrid() {
  return (
    <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4 2xl:grid-cols-5">
      {Array.from({ length: 10 }).map((_, i) => (
        <Skeleton key={i} className="h-44 rounded-xl" />
      ))}
    </div>
  )
}

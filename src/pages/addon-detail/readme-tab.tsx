import { useMemo, useState } from "react"
import { useOutletContext } from "react-router"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Skeleton,
} from "@/components/ui"
import { QueryError } from "@/components/query-error"
import { Section } from "@/components/section"
import { useAddonReadme } from "@/hooks/addons/use-addon-readme"
import type { AddonDetail, AddonVersion } from "@/lib/types"

export function AddonReadmeTab() {
  const addon = useOutletContext<AddonDetail>()
  const readable = useMemo(() => latestFirst(addon.versions ?? []), [addon.versions])
  const [selected, setSelected] = useState("")
  const defaultVersion =
    readable.find((v) => v.is_latest)?.version ?? readable[0]?.version ?? ""
  const version = selected || defaultVersion
  const { data, isLoading, error, refetch } = useAddonReadme(addon.id, version)

  return (
    <Section
      title="README"
      actions={
        readable.length > 0 && (
          <Select value={version} onValueChange={(v) => v && setSelected(v)}>
            <SelectTrigger aria-label="Version">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {readable.map((v) => (
                <SelectItem key={v.id} value={v.version}>
                  {v.version}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        )
      }
    >
      {readable.length === 0 ? (
        <p className="text-sm text-muted-foreground">
          The README shows once a version of this addon is built.
        </p>
      ) : isLoading ? (
        <div className="flex flex-col gap-3">
          <Skeleton className="h-6 w-1/3" />
          <Skeleton className="h-4 w-full" />
          <Skeleton className="h-4 w-5/6" />
          <Skeleton className="h-4 w-2/3" />
        </div>
      ) : error ? (
        <QueryError error={error} what="README" onRetry={refetch} />
      ) : !data ? (
        <p className="text-sm text-muted-foreground">No README for this version.</p>
      ) : (
        <div
          className="prose prose-sm max-w-none dark:prose-invert"
          dangerouslySetInnerHTML={{ __html: data.html }}
        />
      )}
    </Section>
  )
}

function latestFirst(versions: AddonVersion[]): AddonVersion[] {
  return versions
    .filter((v) => v.status === "ready")
    .sort((a, b) => {
      const ta = a.built_at ? Date.parse(a.built_at) : 0
      const tb = b.built_at ? Date.parse(b.built_at) : 0
      return tb - ta
    })
}

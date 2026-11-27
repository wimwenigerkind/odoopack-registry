import { FileText } from "lucide-react"
import { useMemo, useState } from "react"
import { useOutletContext } from "react-router"
import { Card, EmptyState, Select, Spinner } from "@/components/ui"
import { useAddonReadme } from "@/hooks/addons/use-addon-readme"
import type { AddonDetail, AddonVersion } from "@/lib/types"

export function AddonReadmeTab() {
  const addon = useOutletContext<AddonDetail>()
  return <ReadmeSection addonId={addon.id} versions={addon.versions ?? []} />
}

function ReadmeSection({
  addonId,
  versions,
}: {
  addonId: string
  versions: AddonVersion[]
}) {
  const readable = useMemo(() => latestFirst(versions), [versions])
  const [selected, setSelected] = useState("")
  const defaultVersion =
    readable.find((v) => v.is_latest)?.version ?? readable[0]?.version ?? ""
  const version = selected || defaultVersion
  const { data, isLoading, isError } = useAddonReadme(addonId, version)

  if (readable.length === 0)
    return (
      <EmptyState
        icon={FileText}
        title="No README yet"
        description="It shows once a version of this addon is built."
      />
    )

  return (
    <Card>
      <div className="flex items-center justify-between gap-3 border-b border-border p-4">
        <div className="flex items-center gap-2 font-medium">
          <FileText className="size-4 text-muted-foreground" />
          README
        </div>
        <Select
          value={version}
          onChange={(e) => setSelected(e.target.value)}
          className="h-8 w-auto py-1 text-sm"
        >
          {readable.map((v) => (
            <option key={v.id} value={v.version}>
              {v.version}
            </option>
          ))}
        </Select>
      </div>
      <div className="p-5">
        {isLoading ? (
          <div className="flex justify-center py-6">
            <Spinner />
          </div>
        ) : isError ? (
          <p className="text-sm text-destructive">Could not load README.</p>
        ) : !data ? (
          <p className="text-sm text-muted-foreground">No README for this version.</p>
        ) : (
          <div
            className="prose prose-sm max-w-none dark:prose-invert"
            dangerouslySetInnerHTML={{ __html: data.html }}
          />
        )}
      </div>
    </Card>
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

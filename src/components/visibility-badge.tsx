import { Globe, Lock } from "lucide-react"
import { Badge } from "@/components/ui"
import type { Visibility } from "@/lib/types"

export function VisibilityBadge({ visibility }: { visibility: Visibility }) {
  const Icon = visibility === "public" ? Globe : Lock
  return (
    <Badge variant={visibility === "public" ? "secondary" : "outline"}>
      <Icon data-icon="inline-start" />
      {visibility}
    </Badge>
  )
}

import { Badge } from "@/components/ui"
import type { Visibility } from "@/lib/types"

export function VisibilityBadge({ visibility }: { visibility: Visibility }) {
  return <Badge variant={visibility === "public" ? "neutral" : "warning"}>{visibility}</Badge>
}

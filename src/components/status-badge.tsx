import { Badge } from "@/components/ui"
import type { badgeVariants } from "@/components/ui"
import type { VariantProps } from "class-variance-authority"
import type { VersionStatus } from "@/lib/types"

const variants: Record<VersionStatus, VariantProps<typeof badgeVariants>["variant"]> = {
  pending: "secondary",
  building: "info",
  ready: "success",
  failed: "destructive",
}

export function StatusBadge({ status }: { status: VersionStatus }) {
  return <Badge variant={variants[status]}>{status}</Badge>
}

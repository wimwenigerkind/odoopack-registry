import type { ReactNode } from "react"
import { Card } from "@/components/ui"

export function DangerZone({
  description,
  children,
}: {
  description: string
  children: ReactNode
}) {
  return (
    <Card className="border-destructive/30 p-5">
      <h2 className="text-base font-semibold text-destructive">Danger zone</h2>
      <p className="mt-1 text-sm text-muted-foreground">{description}</p>
      <div className="mt-4">{children}</div>
    </Card>
  )
}

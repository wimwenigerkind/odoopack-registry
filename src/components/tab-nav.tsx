import type { ComponentType } from "react"
import { NavLink } from "react-router"
import { cn } from "@/lib/utils"

export type Tab = {
  label: string
  to: string
  count?: number
  icon: ComponentType<{ className?: string }>
}

// TabNav gives each tab a URL of its own, so that a tab can be linked and
// the back button returns to it.
export function TabNav({
  label,
  tabs,
  className,
}: {
  label: string
  tabs: Tab[]
  className?: string
}) {
  return (
    <nav aria-label={label} className={cn("flex gap-1 overflow-x-auto", className)}>
      {tabs.map((t) => (
        <NavLink
          key={t.to}
          to={t.to}
          end
          className={({ isActive }) =>
            cn(
              "-mb-px flex shrink-0 items-center gap-2 border-b-2 px-3 py-3 text-sm font-medium transition-colors",
              isActive
                ? "border-primary text-foreground"
                : "border-transparent text-muted-foreground hover:text-foreground",
            )
          }
        >
          <t.icon className="size-4" />
          {t.label}
          {t.count !== undefined && (
            <span className="rounded-full bg-foreground/5 px-1.5 text-xs tabular-nums text-muted-foreground">
              {t.count}
            </span>
          )}
        </NavLink>
      ))}
    </nav>
  )
}

import type { ReactNode } from "react"

export function MetaRow({ children }: { children: ReactNode }) {
  return <div className="flex flex-wrap gap-x-10 gap-y-4">{children}</div>
}

export function MetaCell({ label, value }: { label: string; value: string }) {
  return (
    <div className="min-w-0">
      <div className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
        {label}
      </div>
      <div className="mt-1 truncate font-medium" title={value}>
        {value}
      </div>
    </div>
  )
}

// Detail is one term and its value inside a <dl>.
export function Detail({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1">
      <dt className="text-xs font-medium uppercase tracking-wide text-muted-foreground">
        {label}
      </dt>
      <dd>{children}</dd>
    </div>
  )
}

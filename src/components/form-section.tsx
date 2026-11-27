import type { ReactNode } from "react"

// FormSection puts the title beside the fields, so a form uses the width of
// the page while each field stays a full line.
export function FormSection({
  title,
  description,
  actions,
  children,
}: {
  title: ReactNode
  description?: ReactNode
  actions?: ReactNode
  children: ReactNode
}) {
  return (
    <section className="grid gap-x-10 gap-y-4 md:grid-cols-3">
      <div className="flex flex-col gap-1">
        <h2 className="text-base font-semibold">{title}</h2>
        {description && (
          <p className="text-sm text-muted-foreground">{description}</p>
        )}
        {actions && <div className="mt-3 flex flex-wrap gap-2">{actions}</div>}
      </div>
      <div className="flex min-w-0 flex-col gap-4 md:col-span-2">{children}</div>
    </section>
  )
}

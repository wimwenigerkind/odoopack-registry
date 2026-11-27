import { forwardRef } from "react"
import type { ReactNode, SelectHTMLAttributes } from "react"
import { cn } from "@/lib/utils"

export const Select = forwardRef<
  HTMLSelectElement,
  SelectHTMLAttributes<HTMLSelectElement>
>(({ className, ...props }, ref) => (
  <select
    ref={ref}
    className={cn("h-8 w-full cursor-pointer rounded-lg border border-input bg-transparent px-2.5 text-sm outline-none focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/50 disabled:opacity-50 dark:bg-input/30", className)}
    {...props}
  />
))
Select.displayName = "Select"

export function Field({
  label,
  htmlFor,
  error,
  hint,
  children,
}: {
  label?: string
  htmlFor?: string
  error?: string
  hint?: string
  children: ReactNode
}) {
  return (
    <div className="flex flex-col gap-1.5">
      {label && (
        <label htmlFor={htmlFor} className="text-sm font-medium">
          {label}
        </label>
      )}
      {children}
      {hint && !error && <p className="text-xs text-muted-foreground">{hint}</p>}
      {error && <p className="text-xs text-destructive">{error}</p>}
    </div>
  )
}

// FormError shows the error of a form's mutation in place of the toast.
export function FormError({ error, className }: { error: Error | null; className?: string }) {
  if (!error) return null
  return (
    <p role="alert" className={cn("text-sm text-destructive", className)}>
      {error.message}
    </p>
  )
}

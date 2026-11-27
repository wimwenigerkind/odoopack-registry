import { FieldError } from "@/components/ui"

// FormError shows the error of a form's mutation in place of the toast.
export function FormError({ error, className }: { error: Error | null; className?: string }) {
  if (!error) return null
  return <FieldError className={className}>{error.message}</FieldError>
}

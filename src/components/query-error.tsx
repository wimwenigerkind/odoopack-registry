import { AlertTriangle, SearchX } from "lucide-react"
import { Button, EmptyState } from "@/components/ui"
import { ApiError } from "@/lib/api-error"

// QueryError tells a missing resource from one that failed to load; the api
// answers 404 also for what the caller may not see.
export function QueryError({
  error,
  what,
  onRetry,
}: {
  error: Error | null
  what: string
  onRetry?: () => void
}) {
  if (error instanceof ApiError && error.status === 404) {
    return (
      <EmptyState
        icon={SearchX}
        title={`${what[0].toUpperCase()}${what.slice(1)} not found`}
        description="It does not exist, or you are not allowed to see it."
      />
    )
  }
  return (
    <EmptyState
      icon={AlertTriangle}
      title={`Could not load ${what}`}
      description={error?.message}
      action={
        onRetry && (
          <Button variant="outline" size="sm" onClick={onRetry}>
            Try again
          </Button>
        )
      }
    />
  )
}

import { AlertTriangle, SearchX } from "lucide-react"
import {
  Button,
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
} from "@/components/ui"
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
  const notFound = error instanceof ApiError && error.status === 404
  return (
    <Empty className="border">
      <EmptyHeader>
        <EmptyMedia variant="icon">
          {notFound ? <SearchX /> : <AlertTriangle />}
        </EmptyMedia>
        <EmptyTitle>
          {notFound
            ? `${what[0].toUpperCase()}${what.slice(1)} not found`
            : `Could not load ${what}`}
        </EmptyTitle>
        <EmptyDescription>
          {notFound
            ? "It does not exist, or you are not allowed to see it."
            : error?.message}
        </EmptyDescription>
      </EmptyHeader>
      {!notFound && onRetry && (
        <EmptyContent>
          <Button variant="outline" size="sm" onClick={onRetry}>
            Try again
          </Button>
        </EmptyContent>
      )}
    </Empty>
  )
}

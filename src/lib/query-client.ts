import { MutationCache, QueryClient } from "@tanstack/react-query"
import { toast } from "sonner"
import { ApiError } from "@/lib/api-error"

declare module "@tanstack/react-query" {
  interface Register {
    mutationMeta: { successMessage?: string; inlineError?: boolean }
  }
}

export const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      // A 4xx answers the same on a retry.
      retry: (failures, error) =>
        !(error instanceof ApiError && error.status < 500) && failures < 3,
    },
  },
  mutationCache: new MutationCache({
    // A form shows its own error inline, every other action as a toast.
    onError: (error, _variables, _context, mutation) => {
      if (mutation.meta?.inlineError) return
      toast.error(error instanceof Error ? error.message : "Something went wrong")
    },
    onSuccess: (_data, _variables, _context, mutation) => {
      const message = mutation.meta?.successMessage
      if (message) toast.success(message)
    },
  }),
})

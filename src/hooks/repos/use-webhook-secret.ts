import { useMutation, useQueryClient } from "@tanstack/react-query"
import { api } from "@/lib/api"
import { queryKeys } from "@/lib/query-keys"
import type { WebhookSecret } from "@/lib/types"

export function useRotateWebhookSecret(id: string) {
  const qc = useQueryClient()

  return useMutation<WebhookSecret, Error, void>({
    meta: { inlineError: true },
    mutationFn: () =>
      api<WebhookSecret>(`/api/v1/repos/${id}/webhook-secret`, {
        method: "POST",
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: queryKeys.repo(id) })
    },
  })
}

export function useDeleteWebhookSecret(id: string) {
  const qc = useQueryClient()

  return useMutation<void, Error, void>({
    meta: { successMessage: "Webhook secret removed", inlineError: true },
    mutationFn: () =>
      api<void>(`/api/v1/repos/${id}/webhook-secret`, {
        method: "DELETE",
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: queryKeys.repo(id) })
    },
  })
}

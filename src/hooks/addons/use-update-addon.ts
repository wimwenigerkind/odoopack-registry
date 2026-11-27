import { useMutation, useQueryClient } from "@tanstack/react-query"
import { api } from "@/lib/api"
import { queryKeys } from "@/lib/query-keys"
import type { Addon, UpdateAddonRequest } from "@/lib/types"

export function useUpdateAddon(id: string) {
  const qc = useQueryClient()

  return useMutation<Addon, Error, UpdateAddonRequest>({
    meta: { successMessage: "Changes saved", inlineError: true },
    mutationFn: (req) =>
      api<Addon>(`/api/v1/addons/${id}`, {
        method: "PATCH",
        body: JSON.stringify(req),
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: queryKeys.addon(id) })
      qc.invalidateQueries({ queryKey: queryKeys.addons() })
    },
  })
}

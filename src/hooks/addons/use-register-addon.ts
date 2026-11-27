import { useMutation, useQueryClient } from "@tanstack/react-query"
import { api } from "@/lib/api"
import { queryKeys } from "@/lib/query-keys"
import type { Addon, RegisterAddonRequest } from "@/lib/types"

export function useRegisterAddon() {
  const qc = useQueryClient()

  return useMutation<Addon, Error, RegisterAddonRequest>({
    meta: { inlineError: true },
    mutationFn: (req) =>
      api<Addon>("/api/v1/addons", {
        method: "POST",
        body: JSON.stringify(req),
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: queryKeys.addons() })
    },
  })
}

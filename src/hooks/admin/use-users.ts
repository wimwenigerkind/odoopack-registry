import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useApiClient } from "@/lib/api"
import { queryKeys } from "@/lib/query-keys"
import type { AdminUser } from "@/lib/types"

export function useUsers() {
  const api = useApiClient()
  return useQuery<AdminUser[]>({
    queryKey: queryKeys.users(),
    queryFn: () => api<AdminUser[]>("/api/v1/users"),
  })
}

export function useSetAdmin() {
  const api = useApiClient()
  const qc = useQueryClient()
  return useMutation<void, Error, { id: string; is_admin: boolean }>({
    meta: { successMessage: "Role changed" },
    mutationFn: ({ id, is_admin }) =>
      api<void>(`/api/v1/users/${id}`, {
        method: "PATCH",
        body: JSON.stringify({ is_admin }),
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: queryKeys.users() })
    },
  })
}

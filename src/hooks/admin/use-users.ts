import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { api } from "@/lib/api"
import { queryKeys } from "@/lib/query-keys"
import type { AdminUser } from "@/lib/types"

export function useUsers() {
  return useQuery<AdminUser[]>({
    queryKey: queryKeys.users(),
    queryFn: () => api<AdminUser[]>("/api/v1/users"),
  })
}

export function useSetAdmin() {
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

// Disabling ends the user's sessions and revokes their tokens on the server.
export function useDisableUser() {
  const qc = useQueryClient()
  return useMutation<void, Error, string>({
    meta: { successMessage: "User disabled" },
    mutationFn: (id) => api<void>(`/api/v1/users/${id}/disable`, { method: "POST" }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: queryKeys.users() })
    },
  })
}

export function useEnableUser() {
  const qc = useQueryClient()
  return useMutation<void, Error, string>({
    meta: { successMessage: "User enabled" },
    mutationFn: (id) => api<void>(`/api/v1/users/${id}/enable`, { method: "POST" }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: queryKeys.users() })
    },
  })
}

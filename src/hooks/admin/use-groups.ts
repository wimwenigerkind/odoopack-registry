import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { api } from "@/lib/api"
import { queryKeys } from "@/lib/query-keys"
import type { Group } from "@/lib/types"

export function useGroups() {
  return useQuery<Group[]>({
    queryKey: queryKeys.groups(),
    queryFn: () => api<Group[]>("/api/v1/groups"),
  })
}

export function useCreateGroup() {
  const qc = useQueryClient()
  return useMutation<Group, Error, { name: string }>({
    meta: { successMessage: "Group created", inlineError: true },
    mutationFn: (req) =>
      api<Group>("/api/v1/groups", {
        method: "POST",
        body: JSON.stringify(req),
      }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: queryKeys.groups() })
      qc.invalidateQueries({ queryKey: queryKeys.users() })
    },
  })
}

export function useDeleteGroup() {
  const qc = useQueryClient()
  return useMutation<void, Error, string>({
    meta: { successMessage: "Group deleted" },
    mutationFn: (id) =>
      api<void>(`/api/v1/groups/${id}`, { method: "DELETE" }),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: queryKeys.groups() })
      qc.invalidateQueries({ queryKey: queryKeys.users() })
    },
  })
}

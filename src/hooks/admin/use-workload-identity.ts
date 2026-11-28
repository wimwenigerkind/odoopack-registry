import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { api } from "@/lib/api"
import { queryKeys } from "@/lib/query-keys"
import type { WorkloadIdentityBinding, WorkloadIdentityProvider } from "@/lib/types"

export function useWorkloadIdentityProviders() {
  return useQuery<WorkloadIdentityProvider[]>({
    queryKey: queryKeys.workloadIdentityProviders(),
    queryFn: () => api<WorkloadIdentityProvider[]>("/api/v1/workload-identity/providers"),
  })
}

export function useWorkloadIdentityBindings(serviceAccountID: string) {
  return useQuery<WorkloadIdentityBinding[]>({
    queryKey: queryKeys.serviceAccountBindings(serviceAccountID),
    queryFn: () =>
      api<WorkloadIdentityBinding[]>(
        `/api/v1/service-accounts/${serviceAccountID}/workload-identity-bindings`,
      ),
    enabled: !!serviceAccountID,
  })
}

export function useCreateWorkloadIdentityBinding(serviceAccountID: string) {
  const qc = useQueryClient()
  return useMutation<
    WorkloadIdentityBinding,
    Error,
    { provider: string; subject: string }
  >({
    meta: { successMessage: "Binding added", inlineError: true },
    mutationFn: (req) =>
      api<WorkloadIdentityBinding>(
        `/api/v1/service-accounts/${serviceAccountID}/workload-identity-bindings`,
        { method: "POST", body: JSON.stringify(req) },
      ),
    onSuccess: () =>
      qc.invalidateQueries({ queryKey: queryKeys.serviceAccountBindings(serviceAccountID) }),
  })
}

export function useDeleteWorkloadIdentityBinding(serviceAccountID: string) {
  const qc = useQueryClient()
  return useMutation<void, Error, string>({
    meta: { successMessage: "Binding removed" },
    mutationFn: (bindingID) =>
      api<void>(
        `/api/v1/service-accounts/${serviceAccountID}/workload-identity-bindings/${bindingID}`,
        { method: "DELETE" },
      ),
    onSuccess: () =>
      qc.invalidateQueries({ queryKey: queryKeys.serviceAccountBindings(serviceAccountID) }),
  })
}

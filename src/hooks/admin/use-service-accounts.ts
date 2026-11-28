import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { api } from "@/lib/api"
import { queryKeys } from "@/lib/query-keys"
import type {
  ApiToken,
  CreateTokenRequest,
  CreatedApiToken,
  GroupServiceAccount,
  ServiceAccount,
  ServiceAccountSummary,
} from "@/lib/types"

export function useAllServiceAccounts() {
  return useQuery<ServiceAccountSummary[]>({
    queryKey: queryKeys.allServiceAccounts(),
    queryFn: () => api<ServiceAccountSummary[]>("/api/v1/service-accounts"),
  })
}

export function useServiceAccount(id: string) {
  return useQuery<ServiceAccountSummary>({
    queryKey: queryKeys.serviceAccount(id),
    queryFn: () => api<ServiceAccountSummary>(`/api/v1/service-accounts/${id}`),
    enabled: !!id,
  })
}

export function useGroupServiceAccounts(groupID: string) {
  return useQuery<GroupServiceAccount[]>({
    queryKey: queryKeys.groupServiceAccounts(groupID),
    queryFn: () =>
      api<GroupServiceAccount[]>(`/api/v1/groups/${groupID}/service-accounts`),
    enabled: !!groupID,
  })
}

// A service account shows on its own pages and on those of its groups, so a
// change refreshes both.
function useRefreshServiceAccounts() {
  const qc = useQueryClient()
  return (groupID?: string) => {
    qc.invalidateQueries({ queryKey: queryKeys.allServiceAccounts() })
    if (groupID) {
      qc.invalidateQueries({ queryKey: queryKeys.groupServiceAccounts(groupID) })
    } else {
      qc.invalidateQueries({ queryKey: queryKeys.groups() })
    }
  }
}

export function useCreateServiceAccount() {
  const refresh = useRefreshServiceAccounts()
  return useMutation<ServiceAccount, Error, { name: string }>({
    meta: { successMessage: "Service account created", inlineError: true },
    mutationFn: (req) =>
      api<ServiceAccount>("/api/v1/service-accounts", {
        method: "POST",
        body: JSON.stringify(req),
      }),
    onSuccess: () => refresh(),
  })
}

export function useDeleteServiceAccount() {
  const refresh = useRefreshServiceAccounts()
  return useMutation<void, Error, string>({
    meta: { successMessage: "Service account deleted" },
    mutationFn: (id) =>
      api<void>(`/api/v1/service-accounts/${id}`, { method: "DELETE" }),
    onSuccess: () => refresh(),
  })
}

// The overview's key is a prefix of the detail's, so refresh covers both.
export function useSuspendServiceAccount() {
  const refresh = useRefreshServiceAccounts()
  return useMutation<void, Error, string>({
    meta: { successMessage: "Service account suspended" },
    mutationFn: (id) =>
      api<void>(`/api/v1/service-accounts/${id}/suspend`, { method: "POST" }),
    onSuccess: () => refresh(),
  })
}

export function useResumeServiceAccount() {
  const refresh = useRefreshServiceAccounts()
  return useMutation<void, Error, string>({
    meta: { successMessage: "Service account resumed" },
    mutationFn: (id) =>
      api<void>(`/api/v1/service-accounts/${id}/resume`, { method: "POST" }),
    onSuccess: () => refresh(),
  })
}

export type GroupPlace = { groupID: string; serviceAccountID: string }

export function useAddServiceAccountToGroup() {
  const refresh = useRefreshServiceAccounts()
  return useMutation<void, Error, GroupPlace>({
    meta: { successMessage: "Service account added" },
    mutationFn: ({ groupID, serviceAccountID }) =>
      api<void>(`/api/v1/groups/${groupID}/service-accounts`, {
        method: "POST",
        body: JSON.stringify({ service_account_id: serviceAccountID }),
      }),
    onSuccess: (_, { groupID }) => refresh(groupID),
  })
}

export function useRemoveServiceAccountFromGroup() {
  const refresh = useRefreshServiceAccounts()
  return useMutation<void, Error, GroupPlace>({
    meta: { successMessage: "Service account removed" },
    mutationFn: ({ groupID, serviceAccountID }) =>
      api<void>(`/api/v1/groups/${groupID}/service-accounts/${serviceAccountID}`, {
        method: "DELETE",
      }),
    onSuccess: (_, { groupID }) => refresh(groupID),
  })
}

export function useServiceAccountTokens(id: string) {
  return useQuery<ApiToken[]>({
    queryKey: queryKeys.serviceAccountTokens(id),
    queryFn: () => api<ApiToken[]>(`/api/v1/service-accounts/${id}/tokens`),
    enabled: !!id,
  })
}

export function useCreateServiceAccountToken(id: string) {
  const qc = useQueryClient()
  return useMutation<CreatedApiToken, Error, CreateTokenRequest>({
    meta: { successMessage: "Token created", inlineError: true },
    mutationFn: (req) =>
      api<CreatedApiToken>(`/api/v1/service-accounts/${id}/tokens`, {
        method: "POST",
        body: JSON.stringify(req),
      }),
    onSuccess: () => {
      // The overview counts tokens; its key is a prefix of the token list's.
      qc.invalidateQueries({ queryKey: queryKeys.allServiceAccounts() })
    },
  })
}

export function useDeleteServiceAccountToken(id: string) {
  const qc = useQueryClient()
  return useMutation<void, Error, string>({
    meta: { successMessage: "Token revoked" },
    mutationFn: (tokenID) =>
      api<void>(`/api/v1/service-accounts/${id}/tokens/${tokenID}`, {
        method: "DELETE",
      }),
    onSuccess: () => {
      // The overview counts tokens; its key is a prefix of the token list's.
      qc.invalidateQueries({ queryKey: queryKeys.allServiceAccounts() })
    },
  })
}

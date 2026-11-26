import { useQuery } from "@tanstack/react-query"
import { useApiClient } from "@/lib/api"
import { queryKeys } from "@/lib/query-keys"
import type { RepoDetail } from "@/lib/types"

export function useRepo(id: string) {
  const api = useApiClient()
  return useQuery<RepoDetail>({
    queryKey: queryKeys.repo(id),
    queryFn: () => api<RepoDetail>(`/api/v1/repos/${id}`),
    enabled: !!id,
  })
}

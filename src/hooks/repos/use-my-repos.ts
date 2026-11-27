import { useQuery } from "@tanstack/react-query"
import { api } from "@/lib/api"
import { queryKeys } from "@/lib/query-keys"
import type { Repo } from "@/lib/types"

export function useMyRepos() {
  return useQuery<Repo[]>({
    queryKey: queryKeys.myRepos(),
    queryFn: () => api<Repo[]>("/api/v1/me/repos"),
  })
}

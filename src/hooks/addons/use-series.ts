import { useQuery } from "@tanstack/react-query"
import { api } from "@/lib/api"
import { queryKeys } from "@/lib/query-keys"

export function useSeries() {
  return useQuery({
    queryKey: queryKeys.series(),
    queryFn: () => api<{ series: string[] }>("/api/v1/series"),
    select: (data) => data.series,
  })
}

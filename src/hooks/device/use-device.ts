import { useMutation, useQuery } from "@tanstack/react-query"
import { api } from "@/lib/api"
import { queryKeys } from "@/lib/query-keys"
import type { DeviceAuthorization } from "@/lib/types"

export function useDeviceAuthorization(userCode: string) {
  return useQuery<DeviceAuthorization>({
    queryKey: queryKeys.device(userCode),
    queryFn: () =>
      api<DeviceAuthorization>(`/api/v1/device/${encodeURIComponent(userCode)}`),
    enabled: !!userCode,
  })
}

export function useDecideDevice(userCode: string) {
  return useMutation<void, Error, boolean>({
    meta: { inlineError: true },
    mutationFn: (approve) =>
      api<void>(`/api/v1/device/${encodeURIComponent(userCode)}`, {
        method: "POST",
        body: JSON.stringify({ approve }),
      }),
  })
}

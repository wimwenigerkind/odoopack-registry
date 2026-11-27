import {ApiError} from "@/lib/api-error"

export const BACKEND_BASE = import.meta.env.VITE_BACKEND_BASE_URL ?? ""

export function useApiClient() {
  return async <T, >(path: string, options?: RequestInit): Promise<T> => {
    const res = await fetch(`${BACKEND_BASE}${path}`, {
      credentials: "include",
      ...options,
      headers: {
        "Content-Type": "application/json",
        ...options?.headers,
      },
    })

    if (!res.ok) {
      const body = (await res.json().catch(() => null)) as Problem | null
      throw new ApiError(res.status, problemMessage(body) ?? res.statusText, body?.code)
    }

    if (res.status === 204) return undefined as T
    return res.json() as Promise<T>
  }
}

// Problem is the problem+json body of docs/openapi.yaml.
type Problem = {
  detail?: string
  code?: string
  errors?: { field: string; message: string }[]
}

function problemMessage(body: Problem | null): string | undefined {
  if (body?.errors?.length) {
    return body.errors.map((e) => `${e.field} ${e.message}`).join(", ")
  }
  return body?.detail
}

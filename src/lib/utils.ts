export { cn } from "cn"

export function formatDate(value: string | Date): string {
  return new Date(value).toLocaleDateString()
}

export function formatDateTime(value: string | Date): string {
  return new Date(value).toLocaleString()
}

export function integrationLabel(i: { provider: string; account_name?: string }): string {
  return i.account_name ? `${i.provider} (${i.account_name})` : i.provider
}

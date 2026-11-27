import type { AddonVersion } from "@/lib/types"

export function latestVersion(versions: AddonVersion[]): AddonVersion | undefined {
  return (
    versions.find((v) => v.is_latest) ??
    versions.find((v) => v.status === "ready") ??
    versions[0]
  )
}

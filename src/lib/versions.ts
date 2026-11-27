import type { AddonVersion } from "@/lib/types"

export function readyNewestFirst(versions: AddonVersion[]): AddonVersion[] {
  return versions
    .filter((v) => v.status === "ready")
    .sort((a, b) => {
      const ta = a.built_at ? Date.parse(a.built_at) : 0
      const tb = b.built_at ? Date.parse(b.built_at) : 0
      return tb - ta
    })
}

// The server marks only releases in Odoo's numbering; without one, the newest
// build stands in.
export function latestVersion(versions: AddonVersion[]): AddonVersion | undefined {
  return (
    versions.find((v) => v.is_latest) ??
    readyNewestFirst(versions)[0] ??
    versions[0]
  )
}

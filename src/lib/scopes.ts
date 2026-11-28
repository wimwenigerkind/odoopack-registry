import type { TokenScope } from "@/lib/types"

// The scopes a token can hold, grouped by what they act on. A scope only
// narrows a token: it never grants more than its owner may do. Sync does not
// imply read, so that a webhook token cannot download addons.
export const scopeGroups: {
  resource: string
  scopes: { scope: TokenScope; label: string; description: string }[]
}[] = [
  {
    resource: "Addons",
    scopes: [
      {
        scope: "addons:read",
        label: "Read",
        description: "Resolve and download addons, as the CLI does",
      },
      {
        scope: "addons:sync",
        label: "Sync",
        description: "Sync an addon on push, as a webhook does",
      },
    ],
  },
]

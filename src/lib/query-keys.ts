export const queryKeys = {
  me: () => ["me"] as const,
  providers: () => ["auth", "providers"] as const,
  addons: (key = "") => ["addons", key] as const,
  addon: (id: string) => ["addons", id] as const,
  series: () => ["series"] as const,
  addonReadme: (id: string, version: string) =>
    ["addons", id, "readme", version] as const,

  myRepos: () => ["me", "repos"] as const,
  repo: (id: string) => ["repos", id] as const,

  users: () => ["admin", "users"] as const,
  groups: () => ["admin", "groups"] as const,
  group: (id: string) => ["admin", "groups", id] as const,
  groupMembers: (id: string) => ["admin", "groups", id, "members"] as const,
  groupAddons: (id: string) => ["admin", "groups", id, "addons"] as const,
  allServiceAccounts: () => ["admin", "service-accounts"] as const,
  serviceAccount: (id: string) => ["admin", "service-accounts", id] as const,
  groupServiceAccounts: (groupID: string) =>
    ["admin", "groups", groupID, "service-accounts"] as const,
  serviceAccountTokens: (id: string) =>
    ["admin", "service-accounts", id, "tokens"] as const,
  serviceAccountBindings: (id: string) =>
    ["admin", "service-accounts", id, "workload-identity-bindings"] as const,
  workloadIdentityProviders: () => ["admin", "workload-identity", "providers"] as const,

  tokens: () => ["me", "tokens"] as const,
  device: (userCode: string) => ["device", userCode] as const,
  integrations: () => ["me", "integrations"] as const,
  integrationProviders: () => ["integrations", "providers"] as const,
}

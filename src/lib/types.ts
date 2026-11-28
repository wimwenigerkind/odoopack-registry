export interface User {
  id: string
  created_at: string
  updated_at: string
  username: string
  email?: string
  gravatar_hash?: string
  is_admin: boolean
  disabled_at?: string | null
  identities?: Identity[]
}

export interface Group {
  id: string
  created_at: string
  updated_at: string
  name: string
}

// A user as the admin list shows it, with the groups they are in.
export interface AdminUser extends User {
  groups: Group[]
}

export interface GroupMembership {
  group_id: string
  user_id: string
  created_at: string
}

export type AddonRole = "read" | "write"

export interface ServiceAccount {
  id: string
  created_at: string
  updated_at: string
  name: string
  suspended_at?: string | null
}

export interface ServiceAccountSummary extends ServiceAccount {
  groups: Group[]
  token_count: number
  last_used_at?: string | null
}

// A service account as the page of a group lists it.
export interface GroupServiceAccount extends ServiceAccount {
  added_at: string
}

// A CI token issuer from the registry's config.
export interface WorkloadIdentityProvider {
  name: string
  issuer: string
}

export interface WorkloadIdentityBinding {
  id: string
  created_at: string
  updated_at: string
  service_account_id: string
  provider: string
  subject: string
  last_used_at?: string | null
}

export interface GroupAddonAccess {
  group_id: string
  addon_id: string
  addon_name: string
  visibility: Visibility
  role: AddonRole
  created_at: string
}

export interface Identity {
  id: string
  created_at: string
  updated_at: string
  provider: string
  user_id: string
}

export interface ApiToken {
  id: string
  created_at: string
  updated_at: string
  // A token belongs to either a user or a service account.
  user_id?: string
  service_account_id?: string
  name: string
  prefix: string
  last_four: string
  scopes: TokenScope[]
  expires_at?: string | null
  last_used_at?: string | null
}

export type TokenScope = "addons:read" | "addons:sync"

// Only the create response carries the plain token.
export interface CreatedApiToken extends ApiToken {
  token: string
}

export interface CreateTokenRequest {
  name: string
  scopes: TokenScope[]
  expires_in_days?: number
}

export type DeviceState = "pending" | "approved" | "denied" | "redeemed"

// DeviceAuthorization is a sign in of the CLI that waits for the browser.
export interface DeviceAuthorization {
  id: string
  created_at: string
  updated_at: string
  user_code: string
  scopes: TokenScope[]
  expires_at: string
  state: DeviceState
}

export interface OAuthIntegration {
  id: string
  created_at: string
  updated_at: string
  provider: string
  owner_id: string
  account_name: string
  expires_at?: string | null
  scope?: string
}

export interface IntegrationProviderSummary {
  name: string
  type: string
}

export interface IntegrationProvidersResponse {
  providers: IntegrationProviderSummary[]
}

export interface ProviderSummary {
  name: string
  type: string
}

export interface ProvidersResponse {
  providers: ProviderSummary[]
}

export type Visibility = "public" | "private"
export type RefType = "tag" | "branch"
export type VersionStatus = "pending" | "building" | "ready" | "failed"

export interface AddonVersion {
  id: string
  created_at: string
  updated_at: string
  version: string
  ref_type: RefType
  ref_value: string
  status: VersionStatus
  content_hash?: string
  size_bytes?: number
  build_error?: string
  building_ref?: string
  built_at?: string | null
  depends?: string[]
  depends_resolved?: ResolvedDep[]
  manifest_version?: string
  summary?: string
  license?: string
  category?: string
  author?: string
  website?: string
  series?: string
  is_latest: boolean
}

export interface ResolvedDep {
  module: string
  addon_id?: string
  name?: string
  access: "ok" | "external" | "forbidden"
}

export interface ReadmeResponse {
  html: string
  updated_at: string
}

export interface Repo {
  id: string
  created_at: string
  updated_at: string
  git_url: string
  default_branch: string
  owner_id: string
  owner?: User
  integration_id?: string | null
  integration?: OAuthIntegration | null
  addons?: Addon[]
}

// The single repo response says whether the caller may change or delete it,
// and to a manager whether the webhook has to be signed.
export interface RepoDetail extends Repo {
  can_manage: boolean
  webhook_secret_set?: boolean
}

// The plain webhook secret, which the server shows only once.
export interface WebhookSecret {
  secret: string
}

export interface Addon {
  id: string
  created_at: string
  updated_at: string
  name: string
  repo_id: string
  repo?: Repo
  subpath?: string
  visibility: Visibility
  versions?: AddonVersion[]
}

// The single addon response says what the caller may do with it: write
// syncs it, manage edits and deletes it.
export interface AddonDetail extends Addon {
  can_write: boolean
  can_manage: boolean
}

export interface AddonPage {
  data: Addon[]
  meta: {
    next_cursor?: string
    prev_cursor?: string
    has_more: boolean
    limit: number
  }
}

export interface RegisterAddonRequest {
  name: string
  git_url: string
  default_branch?: string
  subpath?: string
  visibility?: Visibility
  integration_id?: string
}

export interface UpdateAddonRequest {
  name?: string
  subpath?: string
  visibility?: Visibility
}

export interface UpdateRepoRequest {
  git_url?: string
  default_branch?: string
  integration_id?: string | null
}


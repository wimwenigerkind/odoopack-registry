import { Plus, Trash2 } from "lucide-react"
import { useId, useState } from "react"
import type { FormEvent } from "react"
import type { UseMutationResult, UseQueryResult } from "@tanstack/react-query"
import {
  Badge,
  Button,
  ConfirmDialog,
  CopyButton,
  EmptyRow,
  Field,
  FormError,
  Input,
  Select,
  SkeletonRows,
  Table,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui"
import { QueryError } from "@/components/query-error"
import type {
  ApiToken,
  CreateTokenRequest,
  CreatedApiToken,
  TokenScope,
} from "@/lib/types"
import { formatDate, formatDateTime } from "@/lib/utils"

// TokenManager creates, lists and revokes the tokens of one owner.
export function TokenManager({
  query,
  createToken,
  deleteToken,
}: {
  query: UseQueryResult<ApiToken[]>
  createToken: UseMutationResult<CreatedApiToken, Error, CreateTokenRequest>
  deleteToken: UseMutationResult<void, Error, string>
}) {
  const { data: tokens, isLoading, error, refetch } = query
  const [name, setName] = useState("")
  const [scopes, setScopes] = useState<TokenScope[]>(["addons:read"])
  const [expiresInDays, setExpiresInDays] = useState("90")
  const [created, setCreated] = useState<CreatedApiToken | null>(null)
  const id = useId()

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!name.trim() || scopes.length === 0) return
    createToken.mutate(
      {
        name: name.trim(),
        scopes,
        expires_in_days: Number(expiresInDays),
      },
      {
        onSuccess: (token) => {
          setName("")
          setCreated(token)
        },
      },
    )
  }

  return (
    <div className="flex flex-col gap-4">
      <form onSubmit={submit} className="flex flex-col gap-4">
        <div className="flex items-end gap-2">
          <div className="flex-1">
            <Field label="Token name" htmlFor={`${id}-name`}>
              <Input
                id={`${id}-name`}
                required
                value={name}
                onChange={(e) => setName(e.target.value)}
                placeholder="my laptop"
              />
            </Field>
          </div>
          <Field label="Expires" htmlFor={`${id}-expiry`}>
            <Select
              id={`${id}-expiry`}
              value={expiresInDays}
              onChange={(e) => setExpiresInDays(e.target.value)}
            >
              <option value="30">In 30 days</option>
              <option value="90">In 90 days</option>
              <option value="365">In 1 year</option>
            </Select>
          </Field>
        </div>
        <ScopePicker value={scopes} onChange={setScopes} />
        <div>
          <Button
            type="submit"
            disabled={scopes.length === 0}
            loading={createToken.isPending}
          >
            <Plus className="size-4" />
            Create
          </Button>
        </div>
      </form>
      <FormError error={createToken.error} />
      {created && (
        <div className="flex flex-col gap-2 rounded-lg border border-warning/40 bg-warning/10 p-4">
          <p className="text-sm font-medium">
            Copy the token for {created.name} now. It will not be shown again.
          </p>
          <div className="flex items-center gap-1">
            <code className="flex-1 truncate rounded-md bg-foreground/5 px-2 py-1 text-xs">
              {created.token}
            </code>
            <CopyButton value={created.token} />
          </div>
          <div>
            <Button variant="ghost" size="sm" onClick={() => setCreated(null)}>
              Done
            </Button>
          </div>
        </div>
      )}

      {error ? (
        <QueryError error={error} what="tokens" onRetry={refetch} />
      ) : (
        <Table>
          <THead>
            <TR>
              <TH>Name</TH>
              <TH>Token</TH>
              <TH>Allows</TH>
              <TH>Created</TH>
              <TH>Expires</TH>
              <TH>Last used</TH>
              <TH>
                <span className="sr-only">Actions</span>
              </TH>
            </TR>
          </THead>
          <TBody>
            {isLoading ? (
              <SkeletonRows columns={7} />
            ) : !tokens || tokens.length === 0 ? (
              <EmptyRow columns={7}>No tokens yet.</EmptyRow>
            ) : (
              tokens.map((t) => (
                <TR key={t.id}>
                  <TD className="font-medium">{t.name}</TD>
                  <TD>
                    <code className="rounded-md bg-foreground/5 px-2 py-1 text-xs">
                      {t.prefix}...{t.last_four}
                    </code>
                  </TD>
                  <TD className="text-muted-foreground">
                    {t.scopes.length > 0 ? (
                      <div className="flex flex-wrap gap-1">
                        {t.scopes.map((scope) => (
                          <Badge key={scope} variant="neutral">
                            {scope}
                          </Badge>
                        ))}
                      </div>
                    ) : (
                      "nothing"
                    )}
                  </TD>
                  <TD className="text-muted-foreground">
                    {formatDate(t.created_at)}
                  </TD>
                  <TD className="text-muted-foreground">
                    <TokenExpiry expiresAt={t.expires_at} />
                  </TD>
                  <TD className="text-muted-foreground">
                    {t.last_used_at
                      ? formatDateTime(t.last_used_at)
                      : "never"}
                  </TD>
                  <TD className="text-right">
                    <ConfirmDialog
                      trigger={
                        <Button
                          variant="ghost"
                          size="sm"
                          aria-label={`Revoke token ${t.name}`}
                        >
                          <Trash2 className="size-4" />
                        </Button>
                      }
                      title={`Revoke token ${t.name}?`}
                      confirmLabel="Revoke"
                      destructive
                      loading={deleteToken.isPending}
                      onConfirm={() => deleteToken.mutate(t.id)}
                    />
                  </TD>
                </TR>
              ))
            )}
          </TBody>
        </Table>
      )}
    </div>
  )
}

// The scopes a token can hold, grouped by what they act on. A scope only
// narrows a token: it never grants more than its owner may do. Sync does not
// imply read, so that a webhook token cannot download addons.
const scopeGroups: {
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

function ScopePicker({
  value,
  onChange,
}: {
  value: TokenScope[]
  onChange: (scopes: TokenScope[]) => void
}) {
  const toggle = (scope: TokenScope, on: boolean) =>
    onChange(on ? [...value, scope] : value.filter((s) => s !== scope))

  return (
    <fieldset className="flex flex-col gap-1.5">
      <legend className="mb-1.5 text-sm font-medium">Permissions</legend>
      <div className="divide-y divide-border rounded-lg border border-border">
        {scopeGroups.map((group) => (
          <div
            key={group.resource}
            className="grid gap-3 p-3 sm:grid-cols-[8rem_1fr]"
          >
            <span className="text-sm font-medium">{group.resource}</span>
            <div className="flex flex-col gap-2">
              {group.scopes.map((s) => (
                <label key={s.scope} className="flex cursor-pointer gap-2">
                  <input
                    type="checkbox"
                    className="mt-0.5 size-4 cursor-pointer accent-primary"
                    checked={value.includes(s.scope)}
                    onChange={(e) => toggle(s.scope, e.target.checked)}
                  />
                  <span className="flex flex-col">
                    <span className="text-sm">
                      {s.label}{" "}
                      <code className="text-xs text-muted-foreground">
                        {s.scope}
                      </code>
                    </span>
                    <span className="text-xs text-muted-foreground">
                      {s.description}
                    </span>
                  </span>
                </label>
              ))}
            </div>
          </div>
        ))}
      </div>
      {value.length === 0 && (
        <p className="text-xs text-destructive">Choose at least one.</p>
      )}
    </fieldset>
  )
}

function TokenExpiry({ expiresAt }: { expiresAt?: string | null }) {
  const [now] = useState(() => Date.now())
  if (!expiresAt) return "never"
  const date = new Date(expiresAt)
  if (date.getTime() <= now) return <Badge variant="danger">expired</Badge>
  return formatDate(date)
}

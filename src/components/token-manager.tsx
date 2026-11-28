import { KeyRound, Plus, Trash2 } from "lucide-react"
import { useId, useMemo, useState } from "react"
import type { FormEvent } from "react"
import type { UseMutationResult, UseQueryResult } from "@tanstack/react-query"
import { createColumnHelper } from "@tanstack/react-table"
import {
  Alert,
  AlertAction,
  AlertDescription,
  AlertTitle,
  Badge,
  Button,
  Checkbox,
  ConfirmDialog,
  CopyButton,
  Field,
  FieldContent,
  FieldDescription,
  FieldError,
  FieldLabel,
  FieldLegend,
  FieldSet,
  Input,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui"
import { DataTable } from "@/components/data-table/data-table"
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header"
import type { Features } from "@/components/data-table/features"
import { FormError } from "@/components/form-error"
import type {
  ApiToken,
  CreateTokenRequest,
  CreatedApiToken,
  TokenScope,
} from "@/lib/types"
import { formatDate, formatDateTime } from "@/lib/utils"

const helper = createColumnHelper<Features, ApiToken>()

// TokenManager creates, lists and revokes the tokens of one owner: the
// signed in user or a service account.
export function TokenManager({
  query,
  createToken,
  deleteToken,
  namePlaceholder,
}: {
  query: UseQueryResult<ApiToken[]>
  createToken: UseMutationResult<CreatedApiToken, Error, CreateTokenRequest>
  deleteToken: UseMutationResult<void, Error, string>
  namePlaceholder: string
}) {
  const { data: tokens, isLoading, error, refetch } = query
  const [name, setName] = useState("")
  const [scopes, setScopes] = useState<TokenScope[]>(["addons:read"])
  const [expiresInDays, setExpiresInDays] = useState("90")
  const [created, setCreated] = useState<CreatedApiToken | null>(null)
  const id = useId()

  const columns = useMemo(
    () =>
      helper.columns([
        helper.accessor("name", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Name" />,
          meta: { className: "font-medium" },
        }),
        helper.display({
          id: "token",
          header: "Token",
          cell: ({ row: { original: t } }) => (
            <code className="rounded-md bg-foreground/5 px-2 py-1 text-xs">
              {t.prefix}...{t.last_four}
            </code>
          ),
        }),
        helper.display({
          id: "scopes",
          header: "Allows",
          meta: { className: "text-muted-foreground" },
          cell: ({ row: { original: t } }) =>
            t.scopes.length > 0 ? (
              <div className="flex flex-wrap gap-1">
                {t.scopes.map((scope) => (
                  <Badge key={scope} variant="secondary">
                    {scope}
                  </Badge>
                ))}
              </div>
            ) : (
              "nothing"
            ),
        }),
        helper.accessor("created_at", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Created" />,
          sortDescFirst: true,
          meta: { className: "text-muted-foreground" },
          cell: ({ getValue }) => formatDate(getValue()),
        }),
        helper.accessor("expires_at", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Expires" />,
          sortDescFirst: true,
          meta: { className: "text-muted-foreground" },
          cell: ({ getValue }) => <TokenExpiry expiresAt={getValue()} />,
        }),
        helper.accessor("last_used_at", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Last used" />,
          sortDescFirst: true,
          meta: { className: "text-muted-foreground" },
          cell: ({ getValue }) => {
            const lastUsed = getValue()
            return lastUsed ? formatDateTime(lastUsed) : "never"
          },
        }),
        helper.display({
          id: "actions",
          header: () => <span className="sr-only">Actions</span>,
          meta: { className: "text-right" },
          cell: ({ row: { original: t } }) => (
            <ConfirmDialog
              trigger={
                <Button
                  loading={deleteToken.isPending && deleteToken.variables === t.id}
                  variant="destructive-ghost"
                  size="sm"
                  aria-label={`Revoke token ${t.name}`}
                >
                  <Trash2 className="size-4" />
                </Button>
              }
              title={`Revoke token ${t.name}?`}
              confirmLabel="Revoke"
              destructive
              onConfirm={() => deleteToken.mutate(t.id)}
            />
          ),
        }),
      ]),
    [deleteToken],
  )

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
          <Field className="flex-1">
            <FieldLabel htmlFor={`${id}-name`}>Token name</FieldLabel>
            <Input
              id={`${id}-name`}
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder={namePlaceholder}
            />
          </Field>
          <Field className="w-auto">
            <FieldLabel htmlFor={`${id}-expiry`}>Expires</FieldLabel>
            <Select
              items={expiryItems}
              value={expiresInDays}
              onValueChange={(v) => v && setExpiresInDays(v)}
            >
              <SelectTrigger id={`${id}-expiry`} className="w-36">
                <SelectValue />
              </SelectTrigger>
              <SelectContent>
                {expiryItems.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {item.label}
                  </SelectItem>
                ))}
              </SelectContent>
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
        <Alert>
          <KeyRound />
          <AlertTitle>Copy the token for {created.name} now</AlertTitle>
          <AlertDescription>
            It will not be shown again.
            <div className="mt-2 flex w-full items-center gap-1">
              <code className="flex-1 truncate rounded-md bg-muted px-2 py-1 text-xs text-foreground">
                {created.token}
              </code>
              <CopyButton value={created.token} />
            </div>
          </AlertDescription>
          <AlertAction>
            <Button variant="ghost" size="sm" onClick={() => setCreated(null)}>
              Done
            </Button>
          </AlertAction>
        </Alert>
      )}

      <DataTable
        columns={columns}
        data={tokens}
        getRowId={(t) => t.id}
        isLoading={isLoading}
        error={error}
        what="tokens"
        onRetry={refetch}
        empty="No tokens yet."
        searchPlaceholder="Search tokens"
      />
    </div>
  )
}

const expiryItems = [
  { label: "In 30 days", value: "30" },
  { label: "In 90 days", value: "90" },
  { label: "In 1 year", value: "365" },
]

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
  const id = useId()
  const toggle = (scope: TokenScope, on: boolean) =>
    onChange(on ? [...value, scope] : value.filter((s) => s !== scope))

  return (
    <FieldSet>
      <FieldLegend variant="label">Permissions</FieldLegend>
      <div className="divide-y divide-border rounded-lg border border-border">
        {scopeGroups.map((group) => (
          <div
            key={group.resource}
            className="grid gap-3 p-3 sm:grid-cols-[8rem_1fr]"
          >
            <span className="text-sm font-medium">{group.resource}</span>
            <div className="flex flex-col gap-2">
              {group.scopes.map((s) => (
                <Field key={s.scope} orientation="horizontal">
                  <Checkbox
                    id={`${id}-${s.scope}`}
                    checked={value.includes(s.scope)}
                    onCheckedChange={(checked) => toggle(s.scope, checked)}
                  />
                  <FieldContent>
                    <FieldLabel htmlFor={`${id}-${s.scope}`}>
                      {s.label}
                      <code className="text-xs font-normal text-muted-foreground">
                        {s.scope}
                      </code>
                    </FieldLabel>
                    <FieldDescription>{s.description}</FieldDescription>
                  </FieldContent>
                </Field>
              ))}
            </div>
          </div>
        ))}
      </div>
      {value.length === 0 && <FieldError>Choose at least one.</FieldError>}
    </FieldSet>
  )
}

function TokenExpiry({ expiresAt }: { expiresAt?: string | null }) {
  const [now] = useState(() => Date.now())
  if (!expiresAt) return "never"
  const date = new Date(expiresAt)
  if (date.getTime() <= now) return <Badge variant="destructive">expired</Badge>
  return formatDate(date)
}

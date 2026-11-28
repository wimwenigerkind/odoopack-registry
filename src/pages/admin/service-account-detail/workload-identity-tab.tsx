import { Plus, Trash2, Workflow } from "lucide-react"
import { useId, useMemo, useState } from "react"
import type { FormEvent } from "react"
import { useOutletContext } from "react-router"
import { createColumnHelper } from "@tanstack/react-table"
import {
  Button,
  ConfirmDialog,
  Empty,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
  Field,
  FieldDescription,
  FieldLabel,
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
import { FormSection } from "@/components/form-section"
import { Section } from "@/components/section"
import {
  useCreateWorkloadIdentityBinding,
  useDeleteWorkloadIdentityBinding,
  useWorkloadIdentityBindings,
  useWorkloadIdentityProviders,
} from "@/hooks/admin/use-workload-identity"
import type {
  ServiceAccountSummary,
  WorkloadIdentityBinding,
  WorkloadIdentityProvider,
} from "@/lib/types"
import { formatDate, formatDateTime } from "@/lib/utils"

const helper = createColumnHelper<Features, WorkloadIdentityBinding>()

export function ServiceAccountWorkloadIdentityTab() {
  const account = useOutletContext<ServiceAccountSummary>()
  const { data: bindings, isLoading, error, refetch } = useWorkloadIdentityBindings(account.id)
  const { data: providers, isLoading: providersLoading } = useWorkloadIdentityProviders()
  const remove = useDeleteWorkloadIdentityBinding(account.id)

  const columns = useMemo(
    () =>
      helper.columns([
        helper.accessor("provider", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Provider" />,
          meta: { className: "font-medium" },
        }),
        helper.accessor("subject", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Subject" />,
          cell: ({ getValue }) => (
            <code className="rounded-md bg-foreground/5 px-2 py-1 text-xs">{getValue()}</code>
          ),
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
        helper.accessor("created_at", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Created" />,
          sortDescFirst: true,
          meta: { className: "text-muted-foreground" },
          cell: ({ getValue }) => formatDate(getValue()),
        }),
        helper.display({
          id: "actions",
          header: () => <span className="sr-only">Actions</span>,
          meta: { className: "text-right" },
          cell: ({ row: { original: b } }) => (
            <ConfirmDialog
              trigger={
                <Button
                  loading={remove.isPending && remove.variables === b.id}
                  variant="destructive-ghost"
                  size="sm"
                  aria-label={`Remove binding ${b.subject}`}
                >
                  <Trash2 className="size-4" />
                </Button>
              }
              title={`Remove the binding ${b.subject}?`}
              description="CI jobs with this subject can no longer act as the service account."
              confirmLabel="Remove"
              destructive
              onConfirm={() => remove.mutate(b.id)}
            />
          ),
        }),
      ]),
    [remove],
  )

  const off = !providersLoading && providers?.length === 0

  return (
    <div className="flex flex-col gap-6">
      {off ? (
        <Empty className="border border-dashed border-border">
          <EmptyHeader>
            <EmptyMedia>
              <Workflow className="size-10 text-muted-foreground" />
            </EmptyMedia>
            <EmptyTitle>Workload identity is off</EmptyTitle>
            <EmptyDescription>
              No CI token issuer is configured. Add one under{" "}
              <code>workload_identity.providers</code> in the registry's config.
            </EmptyDescription>
          </EmptyHeader>
        </Empty>
      ) : (
        providers && <BindingForm serviceAccountID={account.id} providers={providers} />
      )}
      {(!off || (bindings?.length ?? 0) > 0) && (
        <Section
          title="Bindings"
          description="A CI job whose token matches a binding gets a token of this service account for 15 minutes that may read addons."
        >
          <DataTable
            columns={columns}
            data={bindings}
            getRowId={(b) => b.id}
            isLoading={isLoading}
            error={error}
            what="bindings"
            onRetry={refetch}
            empty="No bindings yet."
            searchPlaceholder="Search bindings"
          />
        </Section>
      )}
    </div>
  )
}

function BindingForm({
  serviceAccountID,
  providers,
}: {
  serviceAccountID: string
  providers: WorkloadIdentityProvider[]
}) {
  const create = useCreateWorkloadIdentityBinding(serviceAccountID)
  const [provider, setProvider] = useState(providers.length === 1 ? providers[0].name : "")
  const [subject, setSubject] = useState("")
  const id = useId()
  const providerItems = providers.map((p) => ({ label: p.name, value: p.name }))
  const issuer = providers.find((p) => p.name === provider)?.issuer

  const submit = (e: FormEvent) => {
    e.preventDefault()
    if (!provider || !subject.trim()) return
    create.mutate(
      { provider, subject: subject.trim() },
      { onSuccess: () => setSubject("") },
    )
  }

  return (
    <FormSection
      title="Add binding"
      description="Lets CI jobs act as this service account without a stored token. The job exchanges the OIDC token of its CI at /oauth/token."
    >
      <form onSubmit={submit} className="flex flex-col gap-4">
        <Field>
          <FieldLabel htmlFor={`${id}-provider`}>Provider</FieldLabel>
          <Select
            items={providerItems}
            required
            value={provider || null}
            onValueChange={(v) => setProvider(v ?? "")}
          >
            <SelectTrigger id={`${id}-provider`} className="w-full">
              <SelectValue placeholder="Select a provider" />
            </SelectTrigger>
            <SelectContent>
              {providerItems.map((item) => (
                <SelectItem key={item.value} value={item.value}>
                  {item.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          {issuer && <FieldDescription>Issuer {issuer}</FieldDescription>}
        </Field>
        <Field>
          <FieldLabel htmlFor={`${id}-subject`}>Subject</FieldLabel>
          <Input
            id={`${id}-subject`}
            required
            value={subject}
            onChange={(e) => setSubject(e.target.value)}
            placeholder="repo:acme/addons:ref:refs/heads/main"
            className="font-mono"
          />
          <FieldDescription>
            The token's <code>sub</code>, exactly, or a prefix that ends in <code>:</code> or{" "}
            <code>/</code> followed by <code>*</code>. On GitHub,{" "}
            <code>repo:acme/addons:ref:refs/heads/main</code> allows the main branch of
            acme/addons and <code>repo:acme/addons:*</code> every branch, tag and pull request.
          </FieldDescription>
        </Field>
        <div>
          <Button type="submit" disabled={!provider} loading={create.isPending}>
            <Plus className="size-4" />
            Add
          </Button>
        </div>
        <FormError error={create.error} />
      </form>
    </FormSection>
  )
}

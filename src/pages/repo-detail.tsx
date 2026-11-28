import { KeyRound, Plus, RefreshCw, Trash2 } from "lucide-react"
import { useState } from "react"
import type { FormEvent } from "react"
import { Link, useNavigate, useParams } from "react-router"
import { createColumnHelper } from "@tanstack/react-table"
import { DataTable } from "@/components/data-table/data-table"
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header"
import type { Features } from "@/components/data-table/features"
import { PageHeader } from "@/components/page-header"
import { Section } from "@/components/section"
import { FormSection } from "@/components/form-section"
import { MetaCell, MetaRow } from "@/components/meta"
import { DangerZone } from "@/components/danger-zone"
import {
  Alert,
  AlertAction,
  AlertDescription,
  AlertTitle,
  Badge,
  Button,
  buttonVariants,
  ConfirmDialog,
  CopyButton,
  Field,
  FieldDescription,
  FieldLabel,
  Input,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Separator,
  Skeleton,
} from "@/components/ui"
import { FormError } from "@/components/form-error"
import { useIntegrations } from "@/hooks/integrations/use-integrations"
import { useDeleteRepo } from "@/hooks/repos/use-delete-repo"
import { useRepo } from "@/hooks/repos/use-repo"
import { useUpdateRepo } from "@/hooks/repos/use-update-repo"
import {
  useDeleteWebhookSecret,
  useRotateWebhookSecret,
} from "@/hooks/repos/use-webhook-secret"
import { BACKEND_BASE } from "@/lib/api"
import type { Addon, Repo, RepoDetail } from "@/lib/types"
import { integrationLabel } from "@/lib/utils"
import { VisibilityBadge } from "@/components/visibility-badge"
import { QueryError } from "@/components/query-error"

const helper = createColumnHelper<Features, Addon>()

const addonColumns = helper.columns([
  helper.accessor("name", {
    header: ({ column }) => <DataTableColumnHeader column={column} title="Name" />,
    meta: { className: "font-medium" },
    cell: ({ row: { original: a } }) => (
      <Link to={`/addons/${a.id}`} className="hover:text-primary">
        {a.name}
      </Link>
    ),
  }),
  helper.display({
    id: "subpath",
    header: "Subpath",
    meta: { className: "text-muted-foreground" },
    cell: ({ row: { original: a } }) =>
      a.subpath ? <code>{a.subpath}</code> : "(repository root)",
  }),
  helper.display({
    id: "visibility",
    header: "Visibility",
    cell: ({ row: { original: a } }) => <VisibilityBadge visibility={a.visibility} />,
  }),
  helper.display({
    id: "versions",
    header: "Versions",
    meta: { className: "text-muted-foreground" },
    cell: ({ row: { original: a } }) => a.versions?.length ?? 0,
  }),
])

export default function RepoDetailPage() {
  const { id = "" } = useParams()
  const { data: repo, isLoading, error, refetch } = useRepo(id)
  const navigate = useNavigate()

  if (isLoading) return <RepoSkeleton />
  if (!repo) return <QueryError error={error} what="repository" onRetry={refetch} />

  const addons = repo.addons ?? []

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Repository"
        description={<code className="break-all">{repo.git_url}</code>}
        breadcrumbs={[
          { label: "Profile", to: "/profile" },
          { label: "Repository" },
        ]}
      />

      <MetaRow>
        <MetaCell label="Default branch" value={repo.default_branch} />
        <MetaCell label="Owner" value={repo.owner?.username ?? "-"} />
        {repo.can_manage && (
          <MetaCell
            label="Integration"
            value={
              repo.integration
                ? integrationLabel(repo.integration)
                : "none (anonymous clone)"
            }
          />
        )}
        <MetaCell label="Addons" value={String(addons.length)} />
      </MetaRow>

      {repo.can_manage && (
        <>
          <RepoSettings key={repo.id} repo={repo} />
          <Separator />
          <RepoWebhook repo={repo} />
          <Separator />
        </>
      )}

      <Section
        title="Addons"
        description="The addons registered from this repository."
        actions={
          repo.can_manage && (
            <Link
              to={`/addons/new?repo_id=${repo.id}`}
              className={buttonVariants({ variant: "outline", size: "sm" })}
            >
              <Plus className="size-4" />
              Add addon
            </Link>
          )
        }
      >
        <DataTable
          columns={addonColumns}
          data={addons}
          getRowId={(a) => a.id}
          empty="No addons are registered from this repository yet."
        />
      </Section>

      {repo.can_manage && (
        <>
          <Separator />
          <DeleteRepo
            repoId={repo.id}
            addonCount={addons.length}
            onDeleted={() => navigate("/profile")}
          />
        </>
      )}
    </div>
  )
}

function RepoSkeleton() {
  return (
    <div className="flex flex-col gap-6">
      <Skeleton className="h-4 w-16" />
      <Skeleton className="h-8 w-40" />
      <Skeleton className="h-32 w-full rounded-xl" />
      <Skeleton className="h-40 w-full rounded-xl" />
    </div>
  )
}

function RepoSettings({ repo }: { repo: Repo }) {
  const update = useUpdateRepo(repo.id)
  const { data: integrations } = useIntegrations()
  const [gitURL, setGitURL] = useState(repo.git_url)
  const [defaultBranch, setDefaultBranch] = useState(repo.default_branch)
  const [integrationID, setIntegrationID] = useState(repo.integration_id ?? "")
  // Missing from the list of an admin, who does not own it.
  const foreignIntegration =
    repo.integration &&
    integrations &&
    !integrations.some((i) => i.id === repo.integration?.id)
      ? repo.integration
      : null
  const integrationItems = [
    { label: "None (anonymous clone)", value: null },
    ...(foreignIntegration
      ? [{ label: `${integrationLabel(foreignIntegration)}, of the owner`, value: foreignIntegration.id }]
      : []),
    ...(integrations ?? []).map((i) => ({ label: integrationLabel(i), value: i.id })),
  ]

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault()
    update.mutate({
      git_url: gitURL,
      default_branch: defaultBranch,
      integration_id: integrationID || null,
    })
  }

  return (
    <FormSection title="Settings" description="Where the registry clones this repository from.">
      <form onSubmit={handleSubmit} className="flex flex-col gap-4">
        <Field>
          <FieldLabel htmlFor="git-url">Git URL</FieldLabel>
          <Input
            id="git-url"
            value={gitURL}
            onChange={(e) => setGitURL(e.target.value)}
          />
        </Field>
        <Field>
          <FieldLabel htmlFor="default-branch">Default branch</FieldLabel>
          <Input
            id="default-branch"
            value={defaultBranch}
            onChange={(e) => setDefaultBranch(e.target.value)}
          />
        </Field>
        <Field>
          <FieldLabel htmlFor="integration">Integration</FieldLabel>
          <Select
            items={integrationItems}
            value={integrationID || null}
            onValueChange={(v) => setIntegrationID(v ?? "")}
          >
            <SelectTrigger id="integration" className="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {integrationItems.map((item) => (
                <SelectItem key={item.value ?? "none"} value={item.value}>
                  {item.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>

        <FormError error={update.error} />

        <div>
          <Button type="submit" loading={update.isPending}>
            Save
          </Button>
        </div>
      </form>
    </FormSection>
  )
}

const webhookDocsURL =
  "https://github.com/wimwenigerkind/odoopack-registry/blob/main/charts/odoopack/README.md#forgejo-and-gitea-webhooks"

function RepoWebhook({ repo }: { repo: RepoDetail }) {
  const rotate = useRotateWebhookSecret(repo.id)
  const remove = useDeleteWebhookSecret(repo.id)
  const [secret, setSecret] = useState<string | null>(null)
  const webhookURL = new URL(
    "/webhooks/forgejo",
    BACKEND_BASE || window.location.origin,
  ).toString()
  const secretSet = repo.webhook_secret_set ?? false

  const generate = () =>
    rotate.mutate(undefined, { onSuccess: (created) => setSecret(created.secret) })

  return (
    <>
      <FormSection
        title="Webhook"
        description={
          <>
            Let Forgejo or Gitea sync the addons of this repository on every
            push.{" "}
            <a
              href={webhookDocsURL}
              target="_blank"
              rel="noreferrer"
              className="text-primary"
            >
              How to set it up
            </a>
          </>
        }
      >
        <Field>
          <FieldLabel htmlFor="webhook-url">Target URL</FieldLabel>
          <div className="flex items-center gap-1">
            <Input id="webhook-url" readOnly value={webhookURL} />
            <CopyButton value={webhookURL} />
          </div>
          <FieldDescription>
            Content type <code>application/json</code>, push events only.
          </FieldDescription>
        </Field>
      </FormSection>

      <FormSection
        title="Webhook secret"
        description="The forge signs every delivery with this secret. Once it is set, deliveries without a valid signature are refused, also with a token."
      >
        <div className="flex flex-wrap items-center gap-2">
          {secretSet ? (
            <Badge variant="success">Set</Badge>
          ) : (
            <Badge variant="outline">Not set</Badge>
          )}
          <span className="text-sm text-muted-foreground">
            {secretSet
              ? "Only signed deliveries are accepted."
              : "Deliveries need a token with the addons:sync scope."}
          </span>
        </div>

        <div className="flex flex-wrap gap-2">
          {secretSet ? (
            <>
              <ConfirmDialog
                trigger={
                  <Button variant="outline" size="sm" loading={rotate.isPending}>
                    <RefreshCw className="size-4" />
                    Rotate secret
                  </Button>
                }
                title="Rotate the webhook secret?"
                description="The current secret stops working at once. Enter the new one in the forge right away."
                confirmLabel="Rotate secret"
                onConfirm={generate}
              />
              <ConfirmDialog
                trigger={
                  <Button
                    variant="destructive-outline"
                    size="sm"
                    loading={remove.isPending}
                  >
                    <Trash2 className="size-4" />
                    Remove secret
                  </Button>
                }
                title="Remove the webhook secret?"
                description="Deliveries are then accepted without a signature again, with a token that has the addons:sync scope."
                confirmLabel="Remove secret"
                destructive
                onConfirm={() =>
                  remove.mutate(undefined, { onSuccess: () => setSecret(null) })
                }
              />
            </>
          ) : (
            <Button size="sm" loading={rotate.isPending} onClick={generate}>
              <KeyRound className="size-4" />
              Generate secret
            </Button>
          )}
        </div>

        <FormError error={rotate.error ?? remove.error} />

        {secret && (
          <Alert>
            <KeyRound />
            <AlertTitle>Copy the webhook secret now</AlertTitle>
            <AlertDescription>
              It is shown only once. Paste it into the secret field of the
              webhook in the forge.
              <div className="mt-2 flex w-full items-center gap-1">
                <code className="flex-1 truncate rounded-md bg-muted px-2 py-1 text-xs text-foreground">
                  {secret}
                </code>
                <CopyButton value={secret} />
              </div>
            </AlertDescription>
            <AlertAction>
              <Button variant="ghost" size="sm" onClick={() => setSecret(null)}>
                Done
              </Button>
            </AlertAction>
          </Alert>
        )}
      </FormSection>
    </>
  )
}

function DeleteRepo({
  repoId,
  addonCount,
  onDeleted,
}: {
  repoId: string
  addonCount: number
  onDeleted: () => void
}) {
  const del = useDeleteRepo()
  const blocked = addonCount > 0

  return (
    <DangerZone
      title="Delete this repository"
      description={
        blocked
          ? `Delete the ${addonCount} addon${addonCount === 1 ? "" : "s"} first to remove this repository.`
          : "Permanently removes this repository. This cannot be undone."
      }
    >
      <ConfirmDialog
        trigger={
          <Button variant="destructive-outline" size="sm" disabled={blocked} loading={del.isPending}>
            <Trash2 className="size-4" />
            Delete repository
          </Button>
        }
        title="Delete this repository?"
        description="This cannot be undone."
        confirmLabel="Delete repository"
        destructive
        onConfirm={() => del.mutate(repoId, { onSuccess: onDeleted })}
      />
    </DangerZone>
  )
}

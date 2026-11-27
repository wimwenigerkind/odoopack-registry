import { Plus, Trash2 } from "lucide-react"
import { useState } from "react"
import type { FormEvent } from "react"
import { Link, useNavigate, useParams } from "react-router"
import { PageHeader } from "@/components/page-header"
import { MetaCell } from "@/components/meta"
import { DangerZone } from "@/components/danger-zone"
import {
  Button,
  buttonVariants,
  Card,
  ConfirmDialog,
  EmptyRow,
  Field,
  FieldLabel,
  Input,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Skeleton,
  Table,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui"
import { FormError } from "@/components/form-error"
import { useIntegrations } from "@/hooks/integrations/use-integrations"
import { useDeleteRepo } from "@/hooks/repos/use-delete-repo"
import { useRepo } from "@/hooks/repos/use-repo"
import { useUpdateRepo } from "@/hooks/repos/use-update-repo"
import type { Repo } from "@/lib/types"
import { integrationLabel } from "@/lib/utils"
import { VisibilityBadge } from "@/components/visibility-badge"
import { QueryError } from "@/components/query-error"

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

      <Card className="gap-0 divide-y divide-border py-0 sm:flex-row sm:divide-x sm:divide-y-0">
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
      </Card>

      {repo.can_manage && <RepoSettings key={repo.id} repo={repo} />}

      <section className="flex flex-col gap-3">
        <div className="flex items-center justify-between gap-4">
          <h2 className="text-lg font-semibold">
            Addons{" "}
            <span className="font-normal text-muted-foreground">({addons.length})</span>
          </h2>
          {repo.can_manage && (
            <Link
              to={`/addons/new?repo_id=${repo.id}`}
              className={buttonVariants({ variant: "secondary", size: "sm" })}
            >
              <Plus className="size-4" />
              Add addon
            </Link>
          )}
        </div>
        <Table>
          <THead>
            <TR>
              <TH>Name</TH>
              <TH>Subpath</TH>
              <TH>Visibility</TH>
              <TH>Versions</TH>
            </TR>
          </THead>
          <TBody>
            {addons.length === 0 ? (
              <EmptyRow columns={4}>No addons are registered under this repo yet.</EmptyRow>
            ) : (
              addons.map((a) => (
                <TR key={a.id}>
                  <TD className="font-medium">
                    <Link to={`/addons/${a.id}`} className="hover:text-primary">
                      {a.name}
                    </Link>
                  </TD>
                  <TD className="text-muted-foreground">
                    {a.subpath ? (
                      <code>{a.subpath}</code>
                    ) : (
                      "(repo root)"
                    )}
                  </TD>
                  <TD>
                    <VisibilityBadge visibility={a.visibility} />
                  </TD>
                  <TD className="text-muted-foreground">{a.versions?.length ?? 0}</TD>
                </TR>
              ))
            )}
          </TBody>
        </Table>
      </section>

      {repo.can_manage && (
        <DeleteRepo
          repoId={repo.id}
          addonCount={addons.length}
          onDeleted={() => navigate("/profile")}
        />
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
    <Card className="p-5">
      <h2 className="mb-4 font-medium">Settings</h2>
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
                <SelectItem key={item.label} value={item.value}>
                  {item.label}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>

        <FormError error={update.error} />

        <div className="flex justify-end">
          <Button type="submit" loading={update.isPending}>
            Save
          </Button>
        </div>
      </form>
    </Card>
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
      title="Delete this repo"
      description={
        blocked
          ? `Delete the ${addonCount} addon${addonCount === 1 ? "" : "s"} first to remove this repo.`
          : "Permanently removes this repo. This cannot be undone."
      }
    >
      <ConfirmDialog
        trigger={
          <Button variant="destructive-outline" size="sm" disabled={blocked} loading={del.isPending}>
            <Trash2 className="size-4" />
            Delete repo
          </Button>
        }
        title="Delete this repo?"
        description="This cannot be undone."
        confirmLabel="Delete repo"
        destructive
        loading={del.isPending}
        onConfirm={() => del.mutate(repoId, { onSuccess: onDeleted })}
      />
    </DangerZone>
  )
}

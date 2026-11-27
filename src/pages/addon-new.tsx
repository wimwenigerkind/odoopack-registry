import { CheckCircle2 } from "lucide-react"
import { useState } from "react"
import type { FormEvent } from "react"
import { Link, useSearchParams } from "react-router"
import { PageHeader } from "@/components/page-header"
import { FormSection } from "@/components/form-section"
import {
  Button,
  buttonVariants,
  Empty,
  EmptyContent,
  EmptyDescription,
  EmptyHeader,
  EmptyMedia,
  EmptyTitle,
  Field,
  FieldDescription,
  FieldLabel,
  Input,
  PageSpinner,
  RadioGroup,
  RadioGroupItem,
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
  Separator,
} from "@/components/ui"
import { FormError } from "@/components/form-error"
import { VisibilitySelect } from "@/components/visibility-select"
import { useRegisterAddon } from "@/hooks/addons/use-register-addon"
import { useMe } from "@/hooks/auth/use-me"
import { useIntegrations } from "@/hooks/integrations/use-integrations"
import { useMyRepos } from "@/hooks/repos/use-my-repos"
import type { OAuthIntegration, Repo, Visibility } from "@/lib/types"
import { integrationLabel } from "@/lib/utils"

type RepoMode = "existing" | "new"

export default function AddonNewPage() {
  const { data: user, isLoading: meLoading } = useMe()
  const { data: myRepos, isLoading: reposLoading } = useMyRepos()
  const { data: integrations } = useIntegrations()
  const [searchParams] = useSearchParams()

  if (meLoading || reposLoading)
    return <PageSpinner />
  if (!user)
    return <p>You must be logged in to register an addon.</p>

  return (
    <NewAddonForm
      repos={myRepos ?? []}
      integrations={integrations ?? []}
      preselectedRepoID={searchParams.get("repo_id") ?? ""}
    />
  )
}

function NewAddonForm({
  repos,
  integrations,
  preselectedRepoID,
}: {
  repos: Repo[]
  integrations: OAuthIntegration[]
  preselectedRepoID: string
}) {
  const register = useRegisterAddon()
  const hasRepos = repos.length > 0
  const preselected = repos.some((r) => r.id === preselectedRepoID)
    ? preselectedRepoID
    : ""

  const [repoMode, setRepoMode] = useState<RepoMode>(
    hasRepos ? "existing" : "new",
  )
  const [selectedRepoID, setSelectedRepoID] = useState(
    preselected || (hasRepos ? repos[0].id : ""),
  )
  const [gitUrl, setGitUrl] = useState("")
  const [defaultBranch, setDefaultBranch] = useState("main")
  const [integrationID, setIntegrationID] = useState("")
  const [name, setName] = useState("")
  const [subpath, setSubpath] = useState("")
  const [visibility, setVisibility] = useState<Visibility>("public")

  const selectedRepo = repos.find((r) => r.id === selectedRepoID)
  const repoItems = repos.map((r) => ({
    label: `${r.git_url} (${r.default_branch})`,
    value: r.id,
  }))
  const integrationItems = [
    { label: "None (anonymous clone)", value: null },
    ...integrations.map((i) => ({ label: integrationLabel(i), value: i.id })),
  ]

  const handleSubmit = (e: FormEvent) => {
    e.preventDefault()
    const repoFields =
      repoMode === "existing" && selectedRepo
        ? {
            git_url: selectedRepo.git_url,
            default_branch: selectedRepo.default_branch,
            integration_id: selectedRepo.integration_id ?? undefined,
          }
        : {
            git_url: gitUrl,
            default_branch: defaultBranch,
            integration_id: integrationID || undefined,
          }
    register.mutate({
      name,
      ...repoFields,
      subpath: subpath || undefined,
      visibility,
    })
  }

  if (register.isSuccess) {
    const addon = register.data
    return (
      <Empty>
        <EmptyHeader>
          <EmptyMedia>
            <CheckCircle2 className="size-10 text-success" />
          </EmptyMedia>
          <EmptyTitle>Addon registered</EmptyTitle>
          <EmptyDescription>
            <strong className="text-foreground">{addon.name}</strong> has been
            registered.
          </EmptyDescription>
        </EmptyHeader>
        <EmptyContent className="flex-row justify-center">
          <Link to={`/addons/${addon.id}`} className={buttonVariants()}>
            Go to addon
          </Link>
          <Link to="/" className={buttonVariants({ variant: "secondary" })}>
            Back to overview
          </Link>
        </EmptyContent>
      </Empty>
    )
  }

  return (
    <div className="flex flex-col gap-6">
      <PageHeader
        title="Register addon"
        description="Publish an Odoo module from a git repository."
        breadcrumbs={[{ label: "Addons", to: "/" }, { label: "Register" }]}
      />

      <form onSubmit={handleSubmit} className="flex flex-col gap-6">
        <FormSection
          title="Repository"
          description="Reuse a repository you own or add a new URL. Private repositories need a git integration, set up in your profile."
        >

          {hasRepos && (
            <RadioGroup
              aria-label="Repository"
              value={repoMode}
              onValueChange={(v) => setRepoMode(v as RepoMode)}
              className="flex gap-4"
            >
              <Field orientation="horizontal" className="w-fit">
                <RadioGroupItem id="repo-existing" value="existing" />
                <FieldLabel htmlFor="repo-existing" className="font-normal">
                  Use an existing repository
                </FieldLabel>
              </Field>
              <Field orientation="horizontal" className="w-fit">
                <RadioGroupItem id="repo-new" value="new" />
                <FieldLabel htmlFor="repo-new" className="font-normal">
                  Register a new repository
                </FieldLabel>
              </Field>
            </RadioGroup>
          )}

          {repoMode === "existing" && hasRepos ? (
            <Field>
              <FieldLabel htmlFor="repo">Repository</FieldLabel>
              <Select
                items={repoItems}
                required
                value={selectedRepoID || null}
                onValueChange={(v) => setSelectedRepoID(v ?? "")}
              >
                <SelectTrigger id="repo" className="w-full">
                  <SelectValue placeholder="Select a repository" />
                </SelectTrigger>
                <SelectContent>
                  {repoItems.map((item) => (
                    <SelectItem key={item.value} value={item.value}>
                      {item.label}
                    </SelectItem>
                  ))}
                </SelectContent>
              </Select>
            </Field>
          ) : (
            <>
              <Field>
                <FieldLabel htmlFor="git-url">Git URL</FieldLabel>
                <Input
                  id="git-url"
                  required
                  value={gitUrl}
                  onChange={(e) => setGitUrl(e.target.value)}
                  placeholder="https://git.example.com/org/repo.git"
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
            </>
          )}
        </FormSection>

        <Separator />

        <FormSection title="Addon" description="The Odoo module and who may see it.">
          <Field>
            <FieldLabel htmlFor="name">Name</FieldLabel>
            <Input
              id="name"
              required
              value={name}
              onChange={(e) => setName(e.target.value)}
              placeholder="vendor/name"
            />
          </Field>
          <Field>
            <FieldLabel htmlFor="subpath">Subpath</FieldLabel>
            <Input
              id="subpath"
              value={subpath}
              onChange={(e) => setSubpath(e.target.value)}
              placeholder="addons/my_module"
            />
            <FieldDescription>Leave empty if the manifest is at the repository root.</FieldDescription>
          </Field>
          <Field>
            <FieldLabel htmlFor="visibility">Visibility</FieldLabel>
            <VisibilitySelect
              id="visibility"
              value={visibility}
              onChange={setVisibility}
            />
            <FieldDescription>
              Public addons are listed for everyone. Private addons are
              restricted to you and granted groups.
            </FieldDescription>
          </Field>
          <FormError error={register.error} />
          <div>
            <Button type="submit" loading={register.isPending}>
              Register addon
            </Button>
          </div>
        </FormSection>
      </form>
    </div>
  )
}

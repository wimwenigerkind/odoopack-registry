import { Link } from "react-router"
import {
  buttonVariants,
  EmptyRow,
  SkeletonRows,
  Table,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui"
import { QueryError } from "@/components/query-error"
import { Section } from "@/components/section"
import { useMyRepos } from "@/hooks/repos/use-my-repos"
import { formatDate, integrationLabel } from "@/lib/utils"

export function ProfileReposTab() {
  const { data: repos, isLoading, error, refetch } = useMyRepos()
  return (
    <Section
      title="My repositories"
      description="A repository is registered with its first addon."
      actions={
        <Link
          to="/addons/new"
          className={buttonVariants({ variant: "outline", size: "sm" })}
        >
          Register an addon
        </Link>
      }
    >
      {error ? (
        <QueryError error={error} what="repositories" onRetry={refetch} />
      ) : (
        <Table>
          <THead>
            <TR>
              <TH>Git URL</TH>
              <TH>Default branch</TH>
              <TH>Integration</TH>
              <TH>Registered</TH>
            </TR>
          </THead>
          <TBody>
            {isLoading ? (
              <SkeletonRows columns={4} />
            ) : !repos || repos.length === 0 ? (
              <EmptyRow columns={4}>You don't own any repositories yet.</EmptyRow>
            ) : (
              repos.map((r) => (
                <TR key={r.id}>
                  <TD className="font-medium">
                    <Link
                      to={`/repos/${r.id}`}
                      className="break-all hover:text-primary"
                    >
                      <code>{r.git_url}</code>
                    </Link>
                  </TD>
                  <TD className="text-muted-foreground">
                    <code>{r.default_branch}</code>
                  </TD>
                  <TD className="text-muted-foreground">
                    {r.integration
                      ? integrationLabel(r.integration)
                      : "-"}
                  </TD>
                  <TD className="text-muted-foreground">
                    {formatDate(r.created_at)}
                  </TD>
                </TR>
              ))
            )}
          </TBody>
        </Table>
      )}
    </Section>
  )
}

import { FolderGit2 } from "lucide-react"
import { Link } from "react-router"
import {
  buttonVariants,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  EmptyState,
  Spinner,
  Table,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui"
import { useMyRepos } from "@/hooks/repos/use-my-repos"

export function ProfileReposTab() {
  const { data: repos, isLoading, isError } = useMyRepos()
  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <FolderGit2 className="size-4 text-muted-foreground" />
          My repositories
        </CardTitle>
      </CardHeader>
      <CardContent>
        {isLoading ? (
          <div className="flex justify-center py-4">
            <Spinner />
          </div>
        ) : isError ? (
          <p className="text-sm text-destructive">Could not load repos.</p>
        ) : !repos || repos.length === 0 ? (
          <EmptyState
            title="No repositories"
            description="You don't own any repos yet. Register an addon to create one."
            action={
              <Link
                to="/addons/new"
                className={buttonVariants({ size: "sm" })}
              >
                Register an addon
              </Link>
            }
          />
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
              {repos.map((r) => (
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
                      ? `${r.integration.provider}${r.integration.account_name ? ` (${r.integration.account_name})` : ""}`
                      : "-"}
                  </TD>
                  <TD className="text-muted-foreground">
                    {new Date(r.created_at).toLocaleDateString()}
                  </TD>
                </TR>
              ))}
            </TBody>
          </Table>
        )}
      </CardContent>
    </Card>
  )
}

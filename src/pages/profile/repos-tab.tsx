import { Link } from "react-router"
import { createColumnHelper } from "@tanstack/react-table"
import { buttonVariants } from "@/components/ui"
import { DataTable } from "@/components/data-table/data-table"
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header"
import type { Features } from "@/components/data-table/features"
import { Section } from "@/components/section"
import { useMyRepos } from "@/hooks/repos/use-my-repos"
import type { Repo } from "@/lib/types"
import { formatDate, integrationLabel } from "@/lib/utils"

const helper = createColumnHelper<Features, Repo>()

const columns = helper.columns([
  helper.accessor("git_url", {
    header: ({ column }) => <DataTableColumnHeader column={column} title="Git URL" />,
    meta: { className: "font-medium" },
    cell: ({ row: { original: r } }) => (
      <Link
        to={`/repos/${r.id}`}
        className="break-all hover:text-primary"
      >
        <code>{r.git_url}</code>
      </Link>
    ),
  }),
  helper.accessor("default_branch", {
    header: "Default branch",
    enableSorting: false,
    meta: { className: "text-muted-foreground" },
    cell: ({ getValue }) => <code>{getValue()}</code>,
  }),
  helper.display({
    id: "integration",
    header: "Integration",
    meta: { className: "text-muted-foreground" },
    cell: ({ row: { original: r } }) =>
      r.integration ? integrationLabel(r.integration) : "-",
  }),
  helper.accessor("created_at", {
    header: ({ column }) => <DataTableColumnHeader column={column} title="Registered" />,
    sortDescFirst: true,
    meta: { className: "text-muted-foreground" },
    cell: ({ getValue }) => formatDate(getValue()),
  }),
])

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
      <DataTable
        columns={columns}
        data={repos}
        getRowId={(r) => r.id}
        isLoading={isLoading}
        error={error}
        what="repositories"
        onRetry={refetch}
        empty="You don't own any repositories yet."
        searchPlaceholder="Search repositories"
      />
    </Section>
  )
}

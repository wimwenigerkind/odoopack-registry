import { useMemo } from "react"
import { createColumnHelper } from "@tanstack/react-table"
import {
  Button,
  buttonVariants,
  ConfirmDialog,
} from "@/components/ui"
import { DataTable } from "@/components/data-table/data-table"
import { DataTableColumnHeader } from "@/components/data-table/data-table-column-header"
import type { Features } from "@/components/data-table/features"
import { Section } from "@/components/section"
import { useMe } from "@/hooks/auth/use-me"
import { useProviders } from "@/hooks/auth/use-providers"
import { useUnlinkIdentity } from "@/hooks/auth/use-unlink-identity"
import { BACKEND_BASE } from "@/lib/api"
import type { Identity } from "@/lib/types"
import { cn, formatDate } from "@/lib/utils"

const helper = createColumnHelper<Features, Identity>()

export function ProfileAccountsTab() {
  const { data: user } = useMe()
  const identities = user?.identities ?? []
  const unlink = useUnlinkIdentity()
  const { data: providersData } = useProviders()
  const linked = new Set(identities.map((i) => i.provider))
  const providers = (providersData?.providers ?? []).filter((p) => !linked.has(p.name))
  const linkHref = (provider: string) =>
    `${BACKEND_BASE}/auth/${provider}/link?return_to=${encodeURIComponent("/profile/accounts")}`

  const columns = useMemo(
    () =>
      helper.columns([
        helper.accessor("provider", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Provider" />,
          meta: { className: "font-medium capitalize" },
        }),
        helper.accessor("created_at", {
          header: ({ column }) => <DataTableColumnHeader column={column} title="Linked" />,
          sortDescFirst: true,
          meta: { className: "text-muted-foreground" },
          cell: ({ getValue }) => formatDate(getValue()),
        }),
        helper.display({
          id: "actions",
          header: () => <span className="sr-only">Actions</span>,
          meta: { className: "text-right" },
          cell: ({ row: { original: i } }) => (
            <ConfirmDialog
              trigger={
                <Button
                  loading={unlink.isPending && unlink.variables === i.id}
                  variant="destructive-ghost"
                  size="sm"
                  aria-label={`Unlink ${i.provider}`}
                >
                  Unlink
                </Button>
              }
              title={`Unlink ${i.provider}?`}
              confirmLabel="Unlink"
              destructive
              onConfirm={() => unlink.mutate(i.id)}
            />
          ),
        }),
      ]),
    [unlink],
  )

  return (
    <Section
      title="Connected accounts"
      description="Sign-in providers linked to your account."
      actions={providers.map((p) => (
        <a
          key={p.name}
          href={linkHref(p.name)}
          className={cn(
            buttonVariants({ variant: "outline", size: "sm" }),
            "capitalize",
          )}
        >
          Link {p.name}
        </a>
      ))}
    >
      <DataTable
        columns={columns}
        data={user?.identities}
        getRowId={(i) => i.id}
        empty="No connected accounts."
      />
    </Section>
  )
}

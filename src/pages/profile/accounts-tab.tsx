import {
  Button,
  buttonVariants,
  ConfirmDialog,
  EmptyRow,
  Table,
  TBody,
  TD,
  TH,
  THead,
  TR,
} from "@/components/ui"
import { Section } from "@/components/section"
import { useMe } from "@/hooks/auth/use-me"
import { useProviders } from "@/hooks/auth/use-providers"
import { useUnlinkIdentity } from "@/hooks/auth/use-unlink-identity"
import { BACKEND_BASE } from "@/lib/api"
import { cn, formatDate } from "@/lib/utils"

export function ProfileAccountsTab() {
  const { data: user } = useMe()
  const identities = user?.identities ?? []
  const unlink = useUnlinkIdentity()
  const { data: providersData } = useProviders()
  const linked = new Set(identities.map((i) => i.provider))
  const providers = (providersData?.providers ?? []).filter((p) => !linked.has(p.name))
  const linkHref = (provider: string) =>
    `${BACKEND_BASE}/auth/${provider}/link?return_to=${encodeURIComponent("/profile/accounts")}`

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
      <Table>
        <THead>
          <TR>
            <TH>Provider</TH>
            <TH>Linked</TH>
            <TH>
              <span className="sr-only">Actions</span>
            </TH>
          </TR>
        </THead>
        <TBody>
          {identities.length === 0 ? (
            <EmptyRow columns={3}>No connected accounts.</EmptyRow>
          ) : (
            identities.map((i) => (
              <TR key={i.id}>
                <TD className="font-medium capitalize">{i.provider}</TD>
                <TD className="text-muted-foreground">
                  {formatDate(i.created_at)}
                </TD>
                <TD className="text-right">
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
                </TD>
              </TR>
            ))
          )}
        </TBody>
      </Table>
    </Section>
  )
}

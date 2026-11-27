import { Link2 } from "lucide-react"
import {
  Button,
  buttonVariants,
  Card,
  CardContent,
  CardHeader,
  CardTitle,
  CardDescription,
  ConfirmDialog,
} from "@/components/ui"
import { useMe } from "@/hooks/auth/use-me"
import { useProviders } from "@/hooks/auth/use-providers"
import { useUnlinkIdentity } from "@/hooks/auth/use-unlink-identity"
import { BACKEND_BASE } from "@/lib/api"
import { cn } from "@/lib/utils"

type Identity = { id: string; provider: string; created_at: string }

export function ProfileAccountsTab() {
  const { data: user } = useMe()
  return <AccountsCard identities={user?.identities ?? []} />
}

function AccountsCard({ identities }: { identities: Identity[] }) {
  const unlink = useUnlinkIdentity()
  const { data: providersData } = useProviders()
  const providers = providersData?.providers ?? []
  const linkHref = (provider: string) =>
    `${BACKEND_BASE}/auth/${provider}/link?return_to=${encodeURIComponent("/profile/accounts")}`

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <Link2 className="size-4 text-muted-foreground" />
          Connected accounts
        </CardTitle>
        <CardDescription>
          Sign-in providers linked to your account.
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        {identities.length === 0 ? (
          <p className="text-sm text-muted-foreground">No connected accounts.</p>
        ) : (
          <ul className="divide-y divide-border overflow-hidden rounded-lg border border-border">
            {identities.map((i) => (
              <li
                key={i.id}
                className="flex items-center justify-between gap-2 px-4 py-2.5 text-sm"
              >
                <span className="flex items-center gap-2">
                  <span className="font-medium capitalize">{i.provider}</span>
                  <span className="text-xs text-muted-foreground">
                    linked {new Date(i.created_at).toLocaleDateString()}
                  </span>
                </span>
                <ConfirmDialog
                  trigger={
                    <Button
                      variant="ghost"
                      size="sm"
                      className="text-destructive hover:bg-destructive/10 hover:text-destructive"
                    >
                      Unlink
                    </Button>
                  }
                  title={`Unlink ${i.provider}?`}
                  confirmLabel="Unlink"
                  destructive
                  loading={unlink.isPending}
                  onConfirm={() => unlink.mutate(i.id)}
                />
              </li>
            ))}
          </ul>
        )}
        {unlink.isError && (
          <p className="text-sm text-destructive">
            Unlink failed: {unlink.error.message}
          </p>
        )}
        {providers.length > 0 && (
          <div className="flex flex-wrap items-center gap-2 border-t border-border pt-4">
            <span className="text-sm text-muted-foreground">Link another:</span>
            {providers.map((p) => (
              <a
                key={p.name}
                href={linkHref(p.name)}
                className={cn(
                  buttonVariants({ variant: "secondary", size: "sm" }),
                  "capitalize",
                )}
              >
                {p.name}
              </a>
            ))}
          </div>
        )}
      </CardContent>
    </Card>
  )
}

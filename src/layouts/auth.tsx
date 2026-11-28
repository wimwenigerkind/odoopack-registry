import { Package } from "lucide-react"
import type { ReactNode } from "react"
import { Link, Outlet, useLocation } from "react-router"
import { UserAvatar } from "@/components/user-avatar"
import { useLogout } from "@/hooks/auth/use-logout"
import type { User } from "@/lib/types"

// AuthLayout frames the pages of a sign in or a consent: no navigation, one
// narrow column, so that nothing distracts from the decision.
export default function AuthLayout() {
  return (
    <div className="flex min-h-dvh flex-col items-center justify-center bg-background px-4 py-12">
      <div className="flex w-full max-w-sm flex-col gap-6">
        <Link to="/" className="flex items-center justify-center gap-2 text-lg font-semibold">
          <Package className="size-6 text-primary" />
          Odoopack
        </Link>
        <Outlet />
        <p className="text-center text-sm text-muted-foreground">
          <Link to="/" className="hover:text-foreground">
            Back to home
          </Link>
        </p>
      </div>
    </div>
  )
}

export function AuthHeader({
  icon,
  title,
  description,
}: {
  icon?: ReactNode
  title: string
  description?: ReactNode
}) {
  return (
    <div className="flex flex-col items-center gap-1 text-center">
      {icon && <div className="mb-3">{icon}</div>}
      <h1 className="text-xl font-semibold tracking-tight">{title}</h1>
      {description && <p className="text-sm text-muted-foreground">{description}</p>}
    </div>
  )
}

// AuthAccount names the account a consent is given for, with a way out when it
// is the wrong one.
export function AuthAccount({ user }: { user: User }) {
  const location = useLocation()
  const logout = useLogout(
    `/login?return_to=${encodeURIComponent(location.pathname + location.search)}`,
  )
  return (
    <div className="flex items-center justify-center gap-2 text-sm text-muted-foreground">
      <UserAvatar hash={user.gravatar_hash} name={user.username} pixels={20} className="size-5" />
      <span>
        Signed in as <span className="font-medium text-foreground">{user.username}</span>
      </span>
      <span aria-hidden>·</span>
      <button
        type="button"
        className="hover:text-foreground disabled:opacity-50"
        disabled={logout.isPending}
        onClick={() => logout.mutate()}
      >
        Switch account
      </button>
    </div>
  )
}

import { LogOut, Shield, User } from "lucide-react"
import { Link, useLocation } from "react-router"
import { UserAvatar } from "@/components/user-avatar"
import { ThemeToggle } from "@/components/theme-toggle"
import {
  buttonVariants,
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuGroup,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
  SidebarTrigger,
  Spinner,
} from "@/components/ui"
import { useMe } from "@/hooks/auth/use-me"
import { useLogout } from "@/hooks/auth/use-logout"

function UserMenu() {
  const { data: user } = useMe()
  const logout = useLogout()
  if (!user) return null
  const displayName = user.username || user.email || "Account"
  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        className="shrink-0 rounded-full outline-none focus-visible:ring-2 focus-visible:ring-ring"
        aria-label="Account menu"
      >
        <UserAvatar hash={user.gravatar_hash} name={displayName} />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="min-w-44">
        <DropdownMenuGroup>
          <DropdownMenuLabel>{displayName}</DropdownMenuLabel>
        </DropdownMenuGroup>
        <DropdownMenuSeparator />
        <DropdownMenuItem render={<Link to="/profile" />}>
          <User /> Profile
        </DropdownMenuItem>
        {user.is_admin && (
          <DropdownMenuItem render={<Link to="/admin/users" />}>
            <Shield /> Administration
          </DropdownMenuItem>
        )}
        <DropdownMenuSeparator />
        <DropdownMenuItem onClick={() => logout.mutate()}>
          <LogOut className="size-4" /> Sign out
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

function SignInButton() {
  const location = useLocation()
  const returnTo = location.pathname + location.search
  return (
    <Link
      to={`/login?return_to=${encodeURIComponent(returnTo)}`}
      className={buttonVariants({ size: "sm" })}
    >
      Sign in
    </Link>
  )
}

export function AppHeader() {
  const { data: user, isLoading } = useMe()
  return (
    <header className="z-30 flex h-14 shrink-0 items-center gap-3 border-b border-border bg-card px-4">
      <SidebarTrigger className="-ml-1" />
      <div className="ml-auto flex items-center gap-2">
        <ThemeToggle />
        {isLoading ? <Spinner /> : user ? <UserMenu /> : <SignInButton />}
      </div>
    </header>
  )
}

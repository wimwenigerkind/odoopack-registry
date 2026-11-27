import { Navigate, Outlet, useLocation } from "react-router"
import { PageSpinner } from "@/components/ui"
import { useMe } from "@/hooks/auth/use-me"

export function RequireAdmin() {
  const { data: user, isLoading } = useMe()
  const location = useLocation()

  if (isLoading) return <PageSpinner />
  if (!user) {
    const returnTo = location.pathname + location.search
    return <Navigate to={`/login?return_to=${encodeURIComponent(returnTo)}`} replace />
  }
  if (!user.is_admin) return <Navigate to="/" replace />

  return <Outlet />
}

import { CircleAlert, Package } from "lucide-react"
import { Link, Navigate, useSearchParams } from "react-router"
import {
  Alert,
  AlertDescription,
  buttonVariants,
  Spinner,
} from "@/components/ui"
import { useMe } from "@/hooks/auth/use-me"
import { useProviders } from "@/hooks/auth/use-providers"
import { BACKEND_BASE } from "@/lib/api"
import { flowErrorMessage } from "@/lib/flow-errors"
import { cn } from "@/lib/utils"

function providerLoginHref(name: string, returnTo: string) {
  return `${BACKEND_BASE}/auth/${name}/login?return_to=${encodeURIComponent(returnTo)}`
}

export default function LoginPage() {
  const { data: user, isLoading: meLoading } = useMe()
  const { data, isLoading } = useProviders()
  const [params] = useSearchParams()

  const returnTo = params.get("return_to") || "/"
  const error = params.get("error")
  const providers = data?.providers ?? []

  if (!meLoading && user) {
    // A flow of a signed in user can end here; the error goes along.
    const target = error
      ? `${returnTo}${returnTo.includes("?") ? "&" : "?"}error=${encodeURIComponent(error)}`
      : returnTo
    return <Navigate to={target} replace />
  }

  return (
    <div className="flex min-h-dvh flex-col items-center justify-center bg-background px-4">
      <div className="w-full max-w-sm">
        <Link
          to="/"
          className="mb-8 flex items-center justify-center gap-2 text-lg font-semibold"
        >
          <Package className="size-6 text-primary" />
          Odoopack
        </Link>

        <div className="mb-6 flex flex-col gap-1 text-center">
          <h1 className="text-xl font-semibold tracking-tight">Sign in</h1>
          <p className="text-sm text-muted-foreground">
            Continue with one of the providers below.
          </p>
        </div>
        {error && (
          <Alert variant="destructive" className="mb-4">
            <CircleAlert />
            <AlertDescription>{flowErrorMessage(error)}</AlertDescription>
          </Alert>
        )}
        <div className="flex flex-col gap-2">
          {isLoading ? (
            <div className="flex justify-center py-4">
              <Spinner />
            </div>
          ) : providers.length === 0 ? (
            <p className="text-sm text-muted-foreground">
              No login providers configured.
            </p>
          ) : (
            providers.map((p) => (
              <a
                key={p.name}
                href={providerLoginHref(p.name, returnTo)}
                className={cn(buttonVariants({ variant: "secondary" }), "w-full")}
              >
                Continue with <span className="capitalize">{p.name}</span>
              </a>
            ))
          )}
        </div>

        <p className="mt-6 text-center text-sm text-muted-foreground">
          <Link to="/" className="hover:text-foreground">
            Back to home
          </Link>
        </p>
      </div>
    </div>
  )
}

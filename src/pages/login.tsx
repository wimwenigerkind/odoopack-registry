import { CircleAlert } from "lucide-react"
import { Navigate, useSearchParams } from "react-router"
import {
  Alert,
  AlertDescription,
  buttonVariants,
  Spinner,
} from "@/components/ui"
import { useMe } from "@/hooks/auth/use-me"
import { useProviders } from "@/hooks/auth/use-providers"
import { AuthHeader } from "@/layouts/auth"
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
    <>
      <AuthHeader title="Sign in" description="Continue with one of the providers below." />
      {error && (
        <Alert variant="destructive">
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
          <p className="text-center text-sm text-muted-foreground">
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
    </>
  )
}

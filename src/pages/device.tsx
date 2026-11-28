import { Check, CheckCircle2, CircleAlert, Terminal, X, XCircle } from "lucide-react"
import { REGEXP_ONLY_CHARS } from "input-otp"
import { useState } from "react"
import { Navigate, useLocation, useSearchParams } from "react-router"
import { FormError } from "@/components/form-error"
import { QueryError } from "@/components/query-error"
import {
  Button,
  Field,
  FieldDescription,
  FieldError,
  FieldLabel,
  InputOTP,
  InputOTPGroup,
  InputOTPSeparator,
  InputOTPSlot,
  Spinner,
} from "@/components/ui"
import { useMe } from "@/hooks/auth/use-me"
import {
  useDecideDevice,
  useDeviceAuthorization,
} from "@/hooks/device/use-device"
import { AuthAccount, AuthHeader } from "@/layouts/auth"
import { ApiError } from "@/lib/api-error"
import { scopeGroups } from "@/lib/scopes"
import type { DeviceAuthorization, User } from "@/lib/types"
import { formatDateTime } from "@/lib/utils"

const codeLength = 8

// The terminal shows the code as XXXX-XXXX; the field holds the letters only.
const letters = (s: string) => s.replace(/[^a-z]/gi, "").toUpperCase().slice(0, codeLength)

export default function DevicePage() {
  const { data: user, isLoading, error, refetch } = useMe()
  const location = useLocation()

  if (isLoading) return <Loading />
  if (error) return <QueryError error={error} what="profile" onRetry={refetch} />
  if (!user) {
    const returnTo = location.pathname + location.search
    return <Navigate to={`/login?return_to=${encodeURIComponent(returnTo)}`} replace />
  }
  return <DeviceSignIn user={user} />
}

function Loading() {
  return (
    <div className="flex justify-center py-8">
      <Spinner />
    </div>
  )
}

function DeviceSignIn({ user }: { user: User }) {
  const [searchParams, setSearchParams] = useSearchParams()
  const [code, setCode] = useState(() => letters(searchParams.get("user_code") ?? ""))
  const complete = code.length === codeLength ? code : ""
  const { data, isLoading, error, refetch } = useDeviceAuthorization(complete)
  const decide = useDecideDevice(complete)

  const change = (value: string) => {
    const next = letters(value)
    setCode(next)
    decide.reset()
    if (next.length === codeLength) {
      setSearchParams({ user_code: `${next.slice(0, 4)}-${next.slice(4)}` }, { replace: true })
    }
  }

  if (decide.isSuccess) {
    return decide.variables ? (
      <AuthHeader
        icon={<CheckCircle2 className="size-10 text-success" />}
        title="Approved"
        description="You can return to the terminal."
      />
    ) : (
      <AuthHeader
        icon={<XCircle className="size-10 text-destructive" />}
        title="Denied"
        description="The CLI gets no token. You can close this page."
      />
    )
  }

  const unknown = error instanceof ApiError && error.status === 404
  const used = data && data.state !== "pending"

  return (
    <>
      <AuthHeader
        icon={<Terminal className="size-10 text-primary" />}
        title="Sign in to the odoopack CLI"
        description="Approve only if you started odoopack login yourself and your terminal shows the same code."
      />
      <Field className="items-center">
        <FieldLabel htmlFor="user-code" className="sr-only">
          Code
        </FieldLabel>
        <InputOTP
          id="user-code"
          containerClassName="w-full justify-center gap-2"
          autoFocus={!code}
          maxLength={codeLength}
          pattern={REGEXP_ONLY_CHARS}
          pasteTransformer={letters}
          value={code}
          onChange={change}
          aria-invalid={unknown || undefined}
        >
          <InputOTPGroup>
            {[0, 1, 2, 3].map((i) => (
              <InputOTPSlot key={i} index={i} className="size-10 font-mono text-lg uppercase" />
            ))}
          </InputOTPGroup>
          <InputOTPSeparator />
          <InputOTPGroup>
            {[4, 5, 6, 7].map((i) => (
              <InputOTPSlot key={i} index={i} className="size-10 font-mono text-lg uppercase" />
            ))}
          </InputOTPGroup>
        </InputOTP>
        {unknown ? (
          <FieldError className="text-center">
            This code is unknown or expired. Check the terminal or run odoopack login again.
          </FieldError>
        ) : used ? (
          <FieldError className="text-center">
            This code was approved or denied already. Run odoopack login again for a new code.
          </FieldError>
        ) : (
          <FieldDescription className="text-center">
            The code that odoopack login shows in your terminal.
          </FieldDescription>
        )}
      </Field>

      {!complete || unknown || used ? null : isLoading ? (
        <Loading />
      ) : error || !data ? (
        <QueryError error={error} what="sign in request" onRetry={refetch} />
      ) : (
        <>
          <Permissions request={data} />
          <FormError error={decide.error} />
          <div className="flex flex-col gap-2">
            <Button
              className="w-full"
              onClick={() => decide.mutate(true)}
              loading={decide.isPending && decide.variables}
              disabled={decide.isPending}
            >
              <Check className="size-4" />
              Approve
            </Button>
            <Button
              variant="secondary"
              className="w-full"
              onClick={() => decide.mutate(false)}
              loading={decide.isPending && !decide.variables}
              disabled={decide.isPending}
            >
              <X className="size-4" />
              Deny
            </Button>
          </div>
        </>
      )}
      <AuthAccount user={user} />
    </>
  )
}

function Permissions({ request }: { request: DeviceAuthorization }) {
  const scopes = scopeGroups.flatMap((group) =>
    group.scopes
      .filter((s) => request.scopes.includes(s.scope))
      .map((s) => ({ ...s, resource: group.resource })),
  )

  return (
    <div className="flex flex-col gap-2">
      <span className="text-sm font-medium">The CLI gets a token for your account that may</span>
      <ul className="flex flex-col gap-3 rounded-lg border border-border p-3">
        {scopes.map((s) => (
          <li key={s.scope} className="flex gap-2">
            <Check className="mt-0.5 size-4 shrink-0 text-success" />
            <div className="flex flex-col gap-0.5">
              <span className="flex flex-wrap items-center gap-x-2 text-sm font-medium">
                {s.resource}: {s.label}
                <code className="text-xs font-normal text-muted-foreground">{s.scope}</code>
              </span>
              <span className="text-sm text-muted-foreground">{s.description}</span>
            </div>
          </li>
        ))}
      </ul>
      <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
        <CircleAlert className="size-3.5" />
        The code expires at {formatDateTime(request.expires_at)}.
      </p>
    </div>
  )
}

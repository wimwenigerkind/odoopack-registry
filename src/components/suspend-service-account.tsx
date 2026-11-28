import { Button, ConfirmDialog } from "@/components/ui"
import {
  useResumeServiceAccount,
  useSuspendServiceAccount,
} from "@/hooks/admin/use-service-accounts"
import type { ServiceAccount } from "@/lib/types"

// SuspendServiceAccount resumes a suspended account at once and asks before
// suspending one, since that breaks running CI jobs.
export function SuspendServiceAccount({
  account,
  variant,
}: {
  account: ServiceAccount
  variant: "ghost" | "outline"
}) {
  const suspend = useSuspendServiceAccount()
  const resume = useResumeServiceAccount()

  if (account.suspended_at) {
    return (
      <Button
        loading={resume.isPending}
        variant={variant}
        size="sm"
        aria-label={`Resume service account ${account.name}`}
        onClick={() => resume.mutate(account.id)}
      >
        Resume
      </Button>
    )
  }
  return (
    <ConfirmDialog
      trigger={
        <Button
          loading={suspend.isPending}
          variant={variant === "ghost" ? "destructive-ghost" : "destructive-outline"}
          size="sm"
          aria-label={`Suspend service account ${account.name}`}
        >
          Suspend
        </Button>
      }
      title={`Suspend service account ${account.name}?`}
      description="Its tokens stop working at once, including those of running CI jobs, and CI jobs cannot exchange their tokens for new ones. Resuming it makes its tokens work again."
      confirmLabel="Suspend"
      destructive
      onConfirm={() => suspend.mutate(account.id)}
    />
  )
}

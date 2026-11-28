import { useOutletContext } from "react-router"
import { Section } from "@/components/section"
import { TokenManager } from "@/components/token-manager"
import {
  useCreateServiceAccountToken,
  useDeleteServiceAccountToken,
  useServiceAccountTokens,
} from "@/hooks/admin/use-service-accounts"
import type { ServiceAccountSummary } from "@/lib/types"

export function ServiceAccountTokensTab() {
  const account = useOutletContext<ServiceAccountSummary>()
  const query = useServiceAccountTokens(account.id)
  const createToken = useCreateServiceAccountToken(account.id)
  const deleteToken = useDeleteServiceAccountToken(account.id)

  return (
    <Section
      title="Tokens"
      description="A token acts as this service account, within what its scopes and the account's groups allow."
    >
      <TokenManager
        query={query}
        createToken={createToken}
        deleteToken={deleteToken}
        namePlaceholder="deploy pipeline"
      />
    </Section>
  )
}

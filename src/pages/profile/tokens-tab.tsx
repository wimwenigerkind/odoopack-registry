import { Section } from "@/components/section"
import { TokenManager } from "@/components/token-manager"
import { useCreateToken, useDeleteToken, useTokens } from "@/hooks/tokens/use-tokens"

export function ProfileTokensTab() {
  const query = useTokens()
  const createToken = useCreateToken()
  const deleteToken = useDeleteToken()

  return (
    <Section
      title="API tokens"
      description={
        <>
          Used by the CLI to access this registry. Send as{" "}
          <code>Authorization: Bearer &lt;token&gt;</code>.
        </>
      }
    >
      <TokenManager
        query={query}
        createToken={createToken}
        deleteToken={deleteToken}
        namePlaceholder="my laptop"
      />
    </Section>
  )
}

import { KeyRound } from "lucide-react"
import { TokenManager } from "@/components/token-manager"
import { Card, CardContent, CardHeader, CardTitle, CardDescription } from "@/components/ui"
import { useCreateToken, useDeleteToken, useTokens } from "@/hooks/tokens/use-tokens"

export function ProfileTokensTab() {
  const query = useTokens()
  const createToken = useCreateToken()
  const deleteToken = useDeleteToken()

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <KeyRound className="size-4 text-muted-foreground" />
          API tokens
        </CardTitle>
        <CardDescription>
          Used by the CLI to access this registry. Send as{" "}
          <code>Authorization: Bearer &lt;token&gt;</code>.
        </CardDescription>
      </CardHeader>
      <CardContent>
        <TokenManager
          query={query}
          createToken={createToken}
          deleteToken={deleteToken}
        />
      </CardContent>
    </Card>
  )
}

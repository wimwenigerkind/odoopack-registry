import { useEffect } from "react"
import { useSearchParams } from "react-router"
import { toast } from "sonner"
import { flowErrorMessage } from "@/lib/flow-errors"

// FlowErrorToast shows the error a failed browser flow sent back, once, and
// drops it from the URL so a reload does not repeat it.
export function FlowErrorToast() {
  const [params, setParams] = useSearchParams()
  const code = params.get("error")

  useEffect(() => {
    if (!code) return
    toast.error(flowErrorMessage(code), { id: `flow-${code}` })
    setParams(
      (prev) => {
        prev.delete("error")
        return prev
      },
      { replace: true },
    )
  }, [code, setParams])

  return null
}

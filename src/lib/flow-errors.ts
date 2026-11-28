// The codes the server appends as ?error= when a sign in, link or connect flow
// fails in the browser.
const messages: Record<string, string> = {
  unauthorized: "Sign-in failed at the provider.",
  forbidden: "This account may not sign in here or has been disabled.",
  conflict: "This account is already linked to another user.",
  malformed_request: "The sign-in was interrupted or took too long. Try again.",
  not_found: "Unknown provider.",
  unavailable: "The registry is unavailable. Try again later.",
}

export function flowErrorMessage(code: string): string {
  return messages[code] ?? "Something went wrong. Try again."
}

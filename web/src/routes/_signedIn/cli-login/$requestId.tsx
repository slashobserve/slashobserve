import { createFileRoute } from "@tanstack/react-router"

import { CLILoginPage } from "@/cli-login/page"
import { useDocumentTitle } from "@/lib/document-title"

export const Route = createFileRoute("/_signedIn/cli-login/$requestId")({
  component: CLILoginRoute,
})

function CLILoginRoute() {
  useDocumentTitle("Sign in the observe CLI - SlashObserve")
  const { requestId } = Route.useParams()
  return <CLILoginPage key={requestId} requestId={requestId} />
}

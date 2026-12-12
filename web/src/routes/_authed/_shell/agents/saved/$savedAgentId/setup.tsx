import { createFileRoute } from "@tanstack/react-router"

import { useDocumentTitle } from "@/lib/document-title"
import { requireStudio } from "@/studio/require-studio"
import { SavedAgentSetupPage } from "@/studio/saved-agent-setup-page"

export const Route = createFileRoute(
  "/_authed/_shell/agents/saved/$savedAgentId/setup"
)({
  staticData: {
    crumbs: [
      { label: "Agent Studio", to: "/agents" },
      { label: "Saved agent setup" },
    ],
  },
  beforeLoad: requireStudio,
  component: SavedAgentSetupRoute,
})

function SavedAgentSetupRoute() {
  useDocumentTitle("Saved agent setup - SlashObserve")
  const { savedAgentId } = Route.useParams()
  return <SavedAgentSetupPage key={savedAgentId} id={savedAgentId} />
}

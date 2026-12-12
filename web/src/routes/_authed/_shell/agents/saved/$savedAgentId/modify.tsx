import { createFileRoute } from "@tanstack/react-router"

import { useDocumentTitle } from "@/lib/document-title"
import { requireStudio } from "@/studio/require-studio"
import { ModifySavedAgentPage } from "@/studio/modify-saved-agent-page"

export const Route = createFileRoute(
  "/_authed/_shell/agents/saved/$savedAgentId/modify"
)({
  staticData: {
    crumbs: [
      { label: "Agent Studio", to: "/agents" },
      { label: "Modify saved agent" },
    ],
  },
  beforeLoad: requireStudio,
  component: ModifySavedAgentRoute,
})

function ModifySavedAgentRoute() {
  useDocumentTitle("Modify saved agent - SlashObserve")
  const { savedAgentId } = Route.useParams()
  return <ModifySavedAgentPage key={savedAgentId} id={savedAgentId} />
}

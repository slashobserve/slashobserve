import { createFileRoute } from "@tanstack/react-router"

import { useDocumentTitle } from "@/lib/document-title"
import { SavedAgentPage } from "@/studio/saved-agent-page"

export const Route = createFileRoute(
  "/_authed/_shell/agents/saved/$savedAgentId/"
)({
  staticData: {
    crumbs: [
      { label: "Agent Studio", to: "/agents" },
      { label: "Saved agent" },
    ],
  },
  component: SavedAgentRoute,
})

function SavedAgentRoute() {
  useDocumentTitle("Saved agent - SlashObserve")
  const { savedAgentId } = Route.useParams()
  return <SavedAgentPage key={savedAgentId} id={savedAgentId} />
}

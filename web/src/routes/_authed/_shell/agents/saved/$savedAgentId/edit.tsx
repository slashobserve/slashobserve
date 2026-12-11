import { createFileRoute } from "@tanstack/react-router"

import { useDocumentTitle } from "@/lib/document-title"
import { requireStudio } from "@/studio/require-studio"
import { EditSavedAgentPage } from "@/studio/edit-saved-agent-page"

export const Route = createFileRoute(
  "/_authed/_shell/agents/saved/$savedAgentId/edit"
)({
  staticData: {
    crumbs: [
      { label: "Agent Studio", to: "/agents" },
      { label: "Edit saved agent" },
    ],
  },
  beforeLoad: requireStudio,
  component: EditSavedAgentRoute,
})

function EditSavedAgentRoute() {
  useDocumentTitle("Edit saved agent - SlashObserve")
  const { savedAgentId } = Route.useParams()
  return <EditSavedAgentPage key={savedAgentId} id={savedAgentId} />
}

import { createFileRoute } from "@tanstack/react-router"

import { useDocumentTitle } from "@/lib/document-title"
import { requireStudio } from "@/studio/require-studio"
import { agentTabSearch, SavedAgentPage } from "@/studio/saved-agent-page"

export const Route = createFileRoute(
  "/_authed/_shell/agents/saved/$savedAgentId/"
)({
  staticData: {
    crumbs: [
      { label: "Agent Studio", to: "/agents" },
      { label: "Saved agent" },
    ],
  },
  validateSearch: agentTabSearch,
  beforeLoad: requireStudio,
  component: SavedAgentRoute,
})

function SavedAgentRoute() {
  useDocumentTitle("Saved agent - SlashObserve")
  const { savedAgentId } = Route.useParams()
  const { tab = "runs" } = Route.useSearch()
  const navigate = Route.useNavigate()
  return (
    <SavedAgentPage
      key={savedAgentId}
      id={savedAgentId}
      tab={tab}
      onTab={(next) =>
        void navigate({
          search: next === "runs" ? {} : { tab: next },
          replace: true,
        })
      }
    />
  )
}

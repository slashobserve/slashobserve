import { createFileRoute } from "@tanstack/react-router"

import { useDocumentTitle } from "@/lib/document-title"
import { AgentRunPage } from "@/studio/agent-run-page"
import { requireStudio } from "@/studio/require-studio"

export const Route = createFileRoute(
  "/_authed/_shell/agents/saved/$savedAgentId/runs/$threadId"
)({
  staticData: {
    crumbs: [{ label: "Agent Studio", to: "/agents" }],
    pageTitle: true,
  },
  beforeLoad: requireStudio,
  component: AgentRunRouteComponent,
})

function AgentRunRouteComponent() {
  useDocumentTitle("Run - SlashObserve")
  const { savedAgentId, threadId } = Route.useParams()
  return <AgentRunPage savedAgentId={savedAgentId} threadId={threadId} />
}

import { createFileRoute } from "@tanstack/react-router"

import { AgentRunRoute } from "@/chat/thread/agent-run-route"
import { useDocumentTitle } from "@/lib/document-title"
import { requireStudio } from "@/studio/require-studio"

export const Route = createFileRoute(
  "/_authed/_shell/agents/saved/$savedAgentId/runs/$threadId"
)({
  staticData: {
    crumbs: [{ label: "Agent Studio", to: "/agents" }],
    pageTitle: true,
  },
  beforeLoad: requireStudio,
  component: AgentRunPage,
})

function AgentRunPage() {
  useDocumentTitle("Run - SlashObserve")
  const { savedAgentId, threadId } = Route.useParams()
  return <AgentRunRoute savedAgentId={savedAgentId} threadId={threadId} />
}

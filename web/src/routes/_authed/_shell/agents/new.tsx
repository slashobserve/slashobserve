import { createFileRoute } from "@tanstack/react-router"

import { useDocumentTitle } from "@/lib/document-title"
import { requireStudio } from "@/studio/require-studio"
import { NewSavedAgentPage } from "@/studio/new-saved-agent-page"

export const Route = createFileRoute("/_authed/_shell/agents/new")({
  staticData: {
    crumbs: [{ label: "Agent Studio", to: "/agents" }, { label: "New agent" }],
  },
  beforeLoad: requireStudio,
  component: NewAgentRoute,
})

function NewAgentRoute() {
  useDocumentTitle("New agent - SlashObserve")
  return <NewSavedAgentPage />
}

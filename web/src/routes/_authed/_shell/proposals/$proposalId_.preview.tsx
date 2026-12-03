import { createFileRoute } from "@tanstack/react-router"

import { ProposalPreviewPage } from "@/proposals/proposal-preview-page"

export const Route = createFileRoute(
  "/_authed/_shell/proposals/$proposalId_/preview"
)({
  staticData: {
    crumbs: [
      { label: "Dashboards", to: "/dashboards" },
      { label: "Proposal" },
      { label: "Preview" },
    ],
  },
  component: ProposalPreviewRoute,
})

function ProposalPreviewRoute() {
  const { proposalId } = Route.useParams()
  return <ProposalPreviewPage key={proposalId} proposalId={proposalId} />
}

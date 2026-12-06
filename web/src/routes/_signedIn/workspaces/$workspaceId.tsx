import { createFileRoute } from "@tanstack/react-router"

import { ManageFrame } from "@/workspaces/manage-frame"
import { manageSearch } from "@/workspaces/manage-search"
import { WorkspaceMembersPage } from "@/workspaces/members-page"

export const Route = createFileRoute("/_signedIn/workspaces/$workspaceId")({
  validateSearch: manageSearch,
  component: WorkspaceMembersRoute,
})

function WorkspaceMembersRoute() {
  const { workspaceId } = Route.useParams()
  const { from } = Route.useSearch()
  return (
    <ManageFrame from={from}>
      <WorkspaceMembersPage
        key={workspaceId}
        workspaceId={workspaceId}
        from={from}
      />
    </ManageFrame>
  )
}

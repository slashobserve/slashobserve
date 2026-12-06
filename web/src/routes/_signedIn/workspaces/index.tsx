import { createFileRoute } from "@tanstack/react-router"

import { ManageFrame } from "@/workspaces/manage-frame"
import { ManageWorkspacesPage } from "@/workspaces/manage-page"
import { manageSearch } from "@/workspaces/manage-search"

export const Route = createFileRoute("/_signedIn/workspaces/")({
  validateSearch: manageSearch,
  component: ManageWorkspacesRoute,
})

function ManageWorkspacesRoute() {
  const { from } = Route.useSearch()
  return (
    <ManageFrame from={from}>
      <ManageWorkspacesPage from={from} />
    </ManageFrame>
  )
}

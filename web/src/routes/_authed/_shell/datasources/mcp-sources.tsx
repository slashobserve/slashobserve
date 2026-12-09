import { createFileRoute } from "@tanstack/react-router"

import { RoleGate } from "@/components/role-gate"
import { DatasourcesPage } from "@/datasources/datasources-page"
import { parseDatasourcesSearch } from "@/datasources/datasources-search"
import { useDocumentTitle } from "@/lib/document-title"

export const Route = createFileRoute("/_authed/_shell/datasources/mcp-sources")(
  {
    staticData: {
      crumbs: [
        { label: "Datasources", to: "/datasources" },
        { label: "MCP sources" },
      ],
    },
    validateSearch: parseDatasourcesSearch,
    component: MCPSourcesRoute,
  }
)

function MCPSourcesRoute() {
  const search = Route.useSearch()
  useDocumentTitle("MCP sources - SlashObserve")
  return (
    <RoleGate min="admin">
      <DatasourcesPage search={search} focusMcpSources />
    </RoleGate>
  )
}

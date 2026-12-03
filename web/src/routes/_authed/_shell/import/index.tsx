import { useEffect, useState } from "react"
import { createFileRoute, useRouteContext } from "@tanstack/react-router"

import { useDocumentTitle } from "@/lib/document-title"
import { clearHandedImport, peekHandedImport } from "@/import/handoff"
import { ImportPage } from "@/import/import-page"
import { roleAtLeast } from "@/lib/roles"

export const Route = createFileRoute("/_authed/_shell/import/")({
  staticData: {
    crumbs: [{ label: "Home", to: "/" }, { label: "Import from Grafana" }],
  },
  component: ImportRoute,
})

function ImportRoute() {
  useDocumentTitle("Import from Grafana - SlashObserve")
  const { principal } = useRouteContext({ from: "/_authed" })
  const [initial] = useState(peekHandedImport)
  useEffect(() => clearHandedImport(), [])
  return (
    <ImportPage
      initial={initial}
      admin={roleAtLeast(principal.role, "admin")}
    />
  )
}

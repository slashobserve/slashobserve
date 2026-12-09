import { createFileRoute } from "@tanstack/react-router"

import { PageHeader } from "@/components/page-header"
import { ConnectedAgentsSection } from "@/connected-agents/connected-agents-card"
import { useDocumentTitle } from "@/lib/document-title"
import { AppearanceSection } from "@/settings/appearance-card"
import { HomeDashboardSection } from "@/settings/home-dashboard-section"

export const Route = createFileRoute("/_authed/_shell/preferences")({
  staticData: { crumbs: [{ label: "Preferences" }] },
  component: PreferencesPage,
})

function PreferencesPage() {
  useDocumentTitle("Preferences - SlashObserve")
  return (
    <>
      <PageHeader
        title="Preferences"
        about="Your own choices. Nothing here changes what anyone else sees."
      />
      <div className="flex max-w-[860px] flex-col gap-10">
        <div id="appearance" className="scroll-mt-4">
          <AppearanceSection />
        </div>
        <div id="home-dashboard" className="scroll-mt-4">
          <HomeDashboardSection />
        </div>
        <div id="connected-agents" className="scroll-mt-4">
          <ConnectedAgentsSection />
        </div>
      </div>
    </>
  )
}

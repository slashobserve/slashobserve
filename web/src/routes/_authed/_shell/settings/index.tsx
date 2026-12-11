import {
  createFileRoute,
  redirect,
  useLocation,
  useRouteContext,
} from "@tanstack/react-router"

import { useServerOffers } from "@/api/me"
import { PageHeader } from "@/components/page-header"
import { useDocumentTitle } from "@/lib/document-title"
import { roleAtLeast } from "@/lib/roles"
import { readAuditSearch } from "@/audit/search"
import { GrafanaSettings } from "@/settings/grafana/grafana-settings"
import { ModelsSettings } from "@/settings/models/models-settings"
import { OutboundAccessSection } from "@/settings/outbound-access-card"
import {
  isMovedAuditLog,
  isMovedMCPSources,
  isMovedPreference,
  sectionNotice,
  selectedSection,
  settingsGroups,
  settingsPanel,
  type SettingsPanel,
  type SettingsSectionId,
} from "@/settings/sections"
import { AboutSection } from "@/settings/about-section"
import { GeneralSection } from "@/settings/workspace-section"
import { SettingsNav, SettingsSectionSelect } from "@/settings/settings-nav"
import { SignInSection } from "@/settings/sign-in-section"
import { WebhooksSettings } from "@/settings/webhooks/webhooks-settings"

type SettingsSearch = {
  connection?: string | undefined
  sync?: string | undefined
  panel?: string | undefined
  webhook?: string | undefined
}

function optionalText(value: unknown): string | undefined {
  return typeof value === "string" && value !== "" ? value : undefined
}

export const Route = createFileRoute("/_authed/_shell/settings/")({
  staticData: { crumbs: [{ label: "Settings" }] },
  validateSearch: (search: Record<string, unknown>): SettingsSearch => ({
    connection: optionalText(search.connection),
    sync: optionalText(search.sync),
    panel: optionalText(search.panel),
    webhook: optionalText(search.webhook),
  }),
  beforeLoad: ({ location }) => {
    if (isMovedPreference(location.hash)) {
      throw redirect({ to: "/preferences", hash: location.hash, replace: true })
    }
    if (isMovedMCPSources(location.hash)) {
      throw redirect({ to: "/datasources/mcp-sources", replace: true })
    }
    if (!isMovedAuditLog(location.hash)) return
    throw redirect({
      to: "/audit",
      search: readAuditSearch(location.search),
      replace: true,
    })
  },
  component: SettingsPage,
})

function SettingsPage() {
  useDocumentTitle("Settings - SlashObserve")
  const { principal } = useRouteContext({ from: "/_authed" })
  const hash = useLocation({ select: (location) => location.hash })
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const builtinAgent = useServerOffers().builtin_agent
  const groups = settingsGroups(principal.role, builtinAgent)
  const section = selectedSection(groups, hash)
  const selected = section.id
  const panel = settingsPanel(selected, search)
  const notice = sectionNotice(groups, hash)

  function onPanel(next: SettingsPanel | null) {
    void navigate({
      hash: selected,
      search: (prev) => ({
        ...prev,
        panel: next?.kind,
        webhook: next?.kind === "webhook-edit" ? next.webhookId : undefined,
      }),
      replace: true,
    })
  }

  return (
    <>
      <PageHeader title="Settings" />
      <div className="flex items-start gap-8">
        <SettingsNav
          groups={groups}
          selected={selected}
          member={!roleAtLeast(principal.role, "admin")}
        />
        <div className="flex min-w-0 flex-1 flex-col gap-4">
          <SettingsSectionSelect groups={groups} selected={selected} />
          {notice ? (
            <p role="status" className="text-13 text-muted-foreground">
              {notice.adminOnly
                ? `Only Admins can open that section. Showing ${section.label}.`
                : `Settings has no section named "${notice.hash.slice(0, 40)}". Showing ${section.label}.`}
            </p>
          ) : null}
          <SelectedSection id={selected} panel={panel} onPanel={onPanel} />
        </div>
      </div>
    </>
  )
}

function SelectedSection({
  id,
  panel,
  onPanel,
}: {
  id: SettingsSectionId
  panel: SettingsPanel | null
  onPanel: (panel: SettingsPanel | null) => void
}) {
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  switch (id) {
    case "general":
      return <GeneralSection />
    case "about":
      return <AboutSection />
    case "sign-in":
      return <SignInSection />
    case "outbound-access":
      return <OutboundAccessSection />
    case "grafana":
      return (
        <GrafanaSettings
          running={
            search.connection !== undefined && search.sync !== undefined
              ? { connectionId: search.connection, syncId: search.sync }
              : null
          }
          onStarted={(connectionId, syncId) =>
            void navigate({
              search: {
                connection: connectionId,
                sync: syncId,
                panel: undefined,
                webhook: undefined,
              },
              hash: "grafana" satisfies SettingsSectionId,
            })
          }
          panelOpen={panel?.kind === "grafana-add"}
          onPanel={onPanel}
        />
      )
    case "agents-and-models":
      return (
        <ModelsSettings
          panelOpen={panel?.kind === "model-provider-add"}
          onPanel={onPanel}
        />
      )
    case "webhooks":
      return <WebhooksSettings panel={panel} onPanel={onPanel} />
  }
}

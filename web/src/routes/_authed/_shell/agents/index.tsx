import { createFileRoute } from "@tanstack/react-router"

import { useServerOffers } from "@/api/me"
import { AgentsPage, shownTab, type StudioTab } from "@/agents/agents-page"
import { useDocumentTitle } from "@/lib/document-title"
import { isOneOf } from "@/lib/parse"
import { validatePagingSearch, type PagingSearch } from "@/lib/paging"

type OtherTab = Exclude<StudioTab, "saved">

type AgentsSearch = PagingSearch & {
  connect?: "1" | undefined
  tab?: OtherTab | undefined
}

const otherTabs: readonly OtherTab[] = [
  "observe",
  "connected",
  "a2a",
  "accounts",
]

function tabOf(value: unknown): OtherTab | undefined {
  return isOneOf(otherTabs, value) ? value : undefined
}

export const Route = createFileRoute("/_authed/_shell/agents/")({
  staticData: { crumbs: [{ label: "Agent Studio" }] },
  validateSearch: (search: Record<string, unknown>): AgentsSearch => {
    const tab = tabOf(search.tab)
    return {
      connect: String(search.connect) === "1" ? "1" : undefined,
      tab,
      ...(tab === undefined && String(search.connect) !== "1"
        ? validatePagingSearch(search)
        : {}),
    }
  },
  component: AgentsRoute,
})

function AgentsRoute() {
  useDocumentTitle("Agent Studio - SlashObserve")
  const search = Route.useSearch()
  const navigate = Route.useNavigate()
  const studio = useServerOffers().studio
  const tab: StudioTab =
    search.connect === "1" && search.tab !== "a2a"
      ? "connected"
      : shownTab(search.tab, studio)
  const connectTab = tab === "a2a" ? "a2a" : "connected"
  return (
    <AgentsPage
      tab={tab}
      onTabChange={(next) =>
        void navigate({
          search: next === "saved" ? {} : { tab: next },
          replace: true,
        })
      }
      connecting={search.connect === "1"}
      onConnectingChange={(connecting) =>
        void navigate({
          search: connecting
            ? { tab: connectTab, connect: "1" }
            : { tab: connectTab },
          replace: !connecting,
        })
      }
    />
  )
}

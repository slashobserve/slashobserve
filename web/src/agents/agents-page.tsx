import { useRef } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link, useRouteContext } from "@tanstack/react-router"
import { PlugIcon, PlusIcon } from "lucide-react"

import { useServerOffers } from "@/api/me"
import { PageHeader } from "@/components/page-header"
import { Button, buttonVariants } from "@/components/ui/button"
import { pagingOf } from "@/lib/paging"
import { roleAtLeast } from "@/lib/roles"
import { cn } from "@/lib/utils"

import { AgentList } from "./agent-list"
import { isFiltered, type AgentListSearch } from "./agent-list-search"
import { ConnectPanel, type ConnectKind } from "./connect-panel"
import { EmptyStudio } from "./empty-studio"
import { agentListPageQuery } from "./queries"

type Props = {
  search: AgentListSearch
  onSearch: (next: AgentListSearch) => void
  onConnectingChange: (connecting: ConnectKind | null) => void
}

function NewAgentLink() {
  return (
    <Link to="/agents/new" className={cn(buttonVariants())}>
      <PlusIcon aria-hidden="true" />
      New agent
    </Link>
  )
}

function useOnlyBuiltIn(search: AgentListSearch, creates: boolean) {
  const { page, pageSize } = pagingOf(search)
  const unfiltered = creates && !isFiltered(search) && page === 1
  const rows = useQuery({
    ...agentListPageQuery({}, 1, pageSize),
    enabled: unfiltered,
  }).data?.agents
  if (!unfiltered || rows === undefined) return null
  return rows.every((row) => row.kind === "builtin") ? rows : null
}

export function AgentsPage({ search, onSearch, onConnectingChange }: Props) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const connectButton = useRef<HTMLButtonElement>(null)
  const studio = useServerOffers().studio
  const creates = studio && roleAtLeast(principal.role, "editor")
  const onlyBuiltIn = useOnlyBuiltIn(search, creates)

  return (
    <>
      <PageHeader
        title="Agent Studio"
        actions={
          <>
            <Button
              ref={connectButton}
              variant={onlyBuiltIn === null ? "outline" : "ghost"}
              onClick={() => onConnectingChange("mcp")}
            >
              <PlugIcon aria-hidden="true" />
              Connect an agent
            </Button>
            {creates && onlyBuiltIn === null ? <NewAgentLink /> : null}
          </>
        }
      />
      {onlyBuiltIn === null ? (
        <AgentList search={search} onSearch={onSearch} />
      ) : (
        <EmptyStudio agents={onlyBuiltIn} />
      )}
      {search.connect === undefined ? null : (
        <ConnectPanel
          onClose={() => onConnectingChange(null)}
          trigger={connectButton}
          start={search.connect === "a2a" ? "a2a" : "mcp"}
        />
      )}
    </>
  )
}

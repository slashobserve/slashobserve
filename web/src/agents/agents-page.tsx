import { useRef } from "react"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate, useRouteContext } from "@tanstack/react-router"
import { PlugIcon, PlusIcon } from "lucide-react"

import { savedAgentKeys } from "@/api/keys"
import { useServerOffers } from "@/api/me"
import { PageHeader } from "@/components/page-header"
import { Button, buttonVariants } from "@/components/ui/button"
import { roleAtLeast } from "@/lib/roles"
import { cn } from "@/lib/utils"
import { DescribePanel } from "@/studio/describe-panel"
import { everySavedAgentQuery } from "@/studio/queries"
import { useDescribe } from "@/studio/use-describe"

import { AgentList } from "./agent-list"
import type { AgentListSearch } from "./agent-list-search"
import { ConnectPanel, type ConnectKind } from "./connect-panel"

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

function FirstAgent() {
  const session = useDescribe()
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const saved = useQuery(everySavedAgentQuery()).data
  if (saved === undefined || saved.length > 0) return null
  return (
    <div className="mt-6 flex flex-col gap-4 rounded-card border p-6">
      <div className="flex flex-col gap-1">
        <h2 className="text-13 font-medium">No saved agents yet</h2>
        <p className="text-13 text-muted-foreground">
          Describe the first one. You get a draft and a backtest before it runs.
        </p>
      </div>
      <DescribePanel
        session={session}
        examples
        onEdit={(draft) => {
          queryClient.setQueryData(savedAgentKeys.draftHandoff, draft)
          void navigate({ to: "/agents/new" })
        }}
      />
    </div>
  )
}

export function AgentsPage({ search, onSearch, onConnectingChange }: Props) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const connectButton = useRef<HTMLButtonElement>(null)
  const studio = useServerOffers().studio
  const creates = studio && roleAtLeast(principal.role, "editor")

  return (
    <>
      <PageHeader
        title="Agent Studio"
        about={
          studio
            ? "Each saved agent acts as its owner and reads only what its owner can."
            : "The built-in agent is off, so saved agents stay paused and only agents that connect from outside take runs."
        }
        actions={
          <>
            <Button
              ref={connectButton}
              variant="outline"
              onClick={() => onConnectingChange("mcp")}
            >
              <PlugIcon aria-hidden="true" />
              Connect an agent
            </Button>
            {creates ? <NewAgentLink /> : null}
          </>
        }
      />
      <AgentList search={search} onSearch={onSearch} />
      {creates ? <FirstAgent /> : null}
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

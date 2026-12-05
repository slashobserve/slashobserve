import { useRef } from "react"
import { useQuery } from "@tanstack/react-query"
import { PlusIcon } from "lucide-react"

import { ApiError, loadProblemText } from "@/api/errors"
import { LoadProblem } from "@/components/load-problem"
import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { NewAgentLink, SavedAgentsTab } from "@/studio/saved-agents-tab"

import { ConnectPanel } from "./connect-panel"
import { ConnectedTable } from "./connected-table"
import { ObserveAgentCard } from "./observe-agent-card"
import { agentsQuery } from "./queries"
import { ServiceAccountsTable } from "./service-accounts-table"

export type StudioTab = "saved" | "observe" | "connected" | "accounts"

const studioTabs: readonly { value: StudioTab; label: string }[] = [
  { value: "saved", label: "Saved agents" },
  { value: "observe", label: "Observe Agent" },
  { value: "connected", label: "Connected agents" },
  { value: "accounts", label: "Service accounts" },
]

const triggerClass =
  "h-7 flex-none rounded-control px-3 text-[13px] font-medium text-muted-foreground hover:text-foreground data-active:bg-muted data-active:text-foreground dark:data-active:border-transparent dark:data-active:bg-muted"

type Props = {
  tab: StudioTab
  onTabChange: (tab: StudioTab) => void
  connecting: boolean
  onConnectingChange: (connecting: boolean) => void
}

function isSignedInOnly(error: unknown): boolean {
  return (
    error instanceof ApiError &&
    error.status === 403 &&
    error.code === "user_session_required"
  )
}

function SectionSkeleton() {
  return <Skeleton className="h-28 rounded-card" />
}

export function AgentsPage({
  tab,
  onTabChange,
  connecting,
  onConnectingChange,
}: Props) {
  const query = useQuery({ ...agentsQuery(), enabled: tab !== "saved" })
  const connectButton = useRef<HTMLButtonElement>(null)
  const agents = query.data

  function body() {
    if (agents !== undefined) {
      switch (tab) {
        case "observe":
          return <ObserveAgentCard agent={agents.observe_agent} />
        case "connected":
          return (
            <ConnectedTable
              rows={agents.connected}
              onConnect={() => onConnectingChange(true)}
            />
          )
        case "accounts":
          return <ServiceAccountsTable rows={agents.service_accounts} />
        case "saved":
          return null
      }
    }
    if (isSignedInOnly(query.error)) {
      return (
        <p className="text-[13px] text-muted-foreground">
          The Agents page is for signed-in people.
        </p>
      )
    }
    if (query.isError) {
      return (
        <LoadProblem
          title="Could not load the agents"
          detail={loadProblemText(query.error)}
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      )
    }
    return (
      <div aria-busy="true" className="flex flex-col gap-6">
        <SectionSkeleton />
      </div>
    )
  }

  return (
    <>
      <PageHeader
        title="Agent Studio"
        description="Saved agents watch your services and write what they find into observations. Each one acts as its owner and reads only what the owner can."
        actions={
          tab === "saved" ? (
            <NewAgentLink />
          ) : (
            <Button
              ref={connectButton}
              onClick={() => onConnectingChange(true)}
            >
              <PlusIcon aria-hidden="true" />
              Connect an agent
            </Button>
          )
        }
      />
      <Tabs
        value={tab}
        onValueChange={(next: StudioTab) => onTabChange(next)}
        className="gap-4"
      >
        <TabsList
          aria-label="Agent Studio"
          className="h-auto gap-1 bg-transparent p-0"
        >
          {studioTabs.map((item) => (
            <TabsTrigger
              key={item.value}
              value={item.value}
              className={triggerClass}
            >
              {item.label}
            </TabsTrigger>
          ))}
        </TabsList>
        <TabsContent value="saved">
          <SavedAgentsTab />
        </TabsContent>
        {studioTabs
          .filter((item) => item.value !== "saved")
          .map((item) => (
            <TabsContent
              key={item.value}
              value={item.value}
              className="flex flex-col gap-6"
            >
              {body()}
            </TabsContent>
          ))}
      </Tabs>
      {connecting ? (
        <ConnectPanel
          onClose={() => onConnectingChange(false)}
          trigger={connectButton}
        />
      ) : null}
    </>
  )
}

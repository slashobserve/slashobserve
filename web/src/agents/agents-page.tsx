import { useRef } from "react"
import { useQuery, type UseQueryResult } from "@tanstack/react-query"
import { PlusIcon } from "lucide-react"

import { ApiError, loadProblemText } from "@/api/errors"
import { ButtonPager } from "@/components/button-pager"
import { LoadProblem } from "@/components/load-problem"
import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { useButtonPaging } from "@/components/use-button-paging"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { NewAgentLink, SavedAgentsTab } from "@/studio/saved-agents-tab"

import { ConnectPanel } from "./connect-panel"
import { ConnectedTable } from "./connected-table"
import { ObserveAgentCard } from "./observe-agent-card"
import {
  agentsQuery,
  connectedPageQuery,
  serviceAccountsPageQuery,
} from "./queries"
import { ServiceAccountsTable } from "./service-accounts-table"

export type StudioTab = "saved" | "observe" | "connected" | "accounts"

const studioTabs: readonly { value: StudioTab; label: string }[] = [
  { value: "saved", label: "Saved agents" },
  { value: "observe", label: "Observer" },
  { value: "connected", label: "Connected agents" },
  { value: "accounts", label: "Service accounts" },
]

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

function Unloaded({ query }: { query: UseQueryResult }) {
  if (isSignedInOnly(query.error)) {
    return (
      <p className="text-13 text-muted-foreground">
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

function ObserveTab() {
  const query = useQuery(agentsQuery())
  if (query.data === undefined) return <Unloaded query={query} />
  return query.data.observe_agent === null ? null : (
    <ObserveAgentCard agent={query.data.observe_agent} />
  )
}

function ConnectedTab({ onConnect }: { onConnect: () => void }) {
  const paging = useButtonPaging()
  const query = useQuery(connectedPageQuery(paging.page, paging.pageSize))
  return query.data === undefined ? (
    <Unloaded query={query} />
  ) : (
    <ConnectedTable
      rows={query.data.connected}
      empty={query.data.total_count === 0}
      onConnect={onConnect}
      pager={
        <ButtonPager
          paging={paging}
          total={query.data.total_count}
          noun="connected agents"
          busy={query.isFetching}
        />
      }
    />
  )
}

function AccountsTab() {
  const paging = useButtonPaging()
  const query = useQuery(serviceAccountsPageQuery(paging.page, paging.pageSize))
  return query.data === undefined ? (
    <Unloaded query={query} />
  ) : (
    <ServiceAccountsTable
      rows={query.data.service_accounts}
      empty={query.data.total_count === 0}
      pager={
        <ButtonPager
          paging={paging}
          total={query.data.total_count}
          noun="service accounts"
          busy={query.isFetching}
        />
      }
    />
  )
}

export function AgentsPage({
  tab,
  onTabChange,
  connecting,
  onConnectingChange,
}: Props) {
  const connectButton = useRef<HTMLButtonElement>(null)

  return (
    <>
      <PageHeader
        title="Agent Studio"
        about="Each saved agent acts as its owner and reads only what its owner can."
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
        <TabsList variant="filled" aria-label="Agent Studio">
          {studioTabs.map((item) => (
            <TabsTrigger key={item.value} value={item.value}>
              {item.label}
            </TabsTrigger>
          ))}
        </TabsList>
        <TabsContent value="saved">
          <SavedAgentsTab />
        </TabsContent>
        <TabsContent value="observe" className="flex flex-col gap-6">
          <ObserveTab />
        </TabsContent>
        <TabsContent value="connected" className="flex flex-col gap-6">
          <ConnectedTab onConnect={() => onConnectingChange(true)} />
        </TabsContent>
        <TabsContent value="accounts" className="flex flex-col gap-6">
          <AccountsTab />
        </TabsContent>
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

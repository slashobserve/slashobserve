import { useRef } from "react"
import { useQuery, type UseQueryResult } from "@tanstack/react-query"
import { useRouteContext } from "@tanstack/react-router"
import { PlusIcon } from "lucide-react"

import { ApiError, loadProblemText } from "@/api/errors"
import { useServerOffers } from "@/api/me"
import { ButtonPager } from "@/components/button-pager"
import { LoadProblem } from "@/components/load-problem"
import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { useButtonPaging } from "@/components/use-button-paging"
import { roleAtLeast } from "@/lib/roles"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { NewAgentLink, SavedAgentsTab } from "@/studio/saved-agents-tab"

import { A2ATable } from "./a2a-table"
import { ConnectPanel } from "./connect-panel"
import { ConnectedTable } from "./connected-table"
import { ObserveAgentCard } from "./observe-agent-card"
import {
  a2aAgentsPageQuery,
  agentsQuery,
  connectedPageQuery,
  serviceAccountsPageQuery,
} from "./queries"
import { ServiceAccountsTable } from "./service-accounts-table"

export type StudioTab = "saved" | "observe" | "connected" | "a2a" | "accounts"

const builtinTabs: readonly { value: StudioTab; label: string }[] = [
  { value: "saved", label: "Saved agents" },
  { value: "observe", label: "Observer" },
]

const externalTabs: readonly { value: StudioTab; label: string }[] = [
  { value: "connected", label: "Connected agents" },
  { value: "a2a", label: "A2A agents" },
  { value: "accounts", label: "Service accounts" },
]

function studioTabsFor(studio: boolean) {
  return studio
    ? [...builtinTabs, ...externalTabs]
    : externalTabs.filter((tab) => tab.value !== "a2a")
}

export function shownTab(
  requested: StudioTab | undefined,
  studio: boolean
): StudioTab {
  const tabs = studioTabsFor(studio)
  const first = tabs[0]?.value ?? "connected"
  if (requested === undefined) return first
  return tabs.some((tab) => tab.value === requested) ? requested : first
}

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

function A2ATab({ onAdd }: { onAdd: () => void }) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const paging = useButtonPaging()
  const query = useQuery(a2aAgentsPageQuery(paging.page, paging.pageSize))
  return query.data === undefined ? (
    <Unloaded query={query} />
  ) : (
    <A2ATable
      rows={query.data.agents}
      empty={query.data.total_count === 0}
      onAdd={roleAtLeast(principal.role, "admin") ? onAdd : null}
      pager={
        <ButtonPager
          paging={paging}
          total={query.data.total_count}
          noun="A2A agents"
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
  const studio = useServerOffers().studio

  return (
    <>
      <PageHeader
        title="Agent Studio"
        about={
          studio
            ? "Each saved agent acts as its owner and reads only what its owner can."
            : "The built-in agent is off on this server, so only agents that connect from outside are listed."
        }
        actions={
          studio && tab === "saved" ? (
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
          {studioTabsFor(studio).map((item) => (
            <TabsTrigger key={item.value} value={item.value}>
              {item.label}
            </TabsTrigger>
          ))}
        </TabsList>
        {studio ? (
          <>
            <TabsContent value="saved">
              <SavedAgentsTab />
            </TabsContent>
            <TabsContent value="observe" className="flex flex-col gap-6">
              <ObserveTab />
            </TabsContent>
          </>
        ) : null}
        <TabsContent value="connected" className="flex flex-col gap-6">
          <ConnectedTab onConnect={() => onConnectingChange(true)} />
        </TabsContent>
        {studio ? (
          <TabsContent value="a2a" className="flex flex-col gap-6">
            <A2ATab onAdd={() => onConnectingChange(true)} />
          </TabsContent>
        ) : null}
        <TabsContent value="accounts" className="flex flex-col gap-6">
          <AccountsTab />
        </TabsContent>
      </Tabs>
      {connecting ? (
        <ConnectPanel
          onClose={() => onConnectingChange(false)}
          trigger={connectButton}
          start={tab === "a2a" ? "a2a" : "mcp"}
        />
      ) : null}
    </>
  )
}

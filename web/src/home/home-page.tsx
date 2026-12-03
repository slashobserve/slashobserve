import { useState } from "react"
import { useRouteContext } from "@tanstack/react-router"

import { BenchSetup } from "@/bench/bench-setup"
import { draftOf } from "@/bench/scope"
import { StartSignals } from "@/bench/start-signals"
import { RecentChats } from "@/chat/recent-chats"
import { useExamples } from "@/chat/use-examples"
import { agentZone } from "@/lib/time"
import { TopRowActions } from "@/shell/top-row-actions"

import { NeedsYouList, PickUpList, WorkingNowList } from "./activity-lists"
import { homeDate } from "./home-date"
import { useNoDatasource } from "./no-datasources"
import { HomeDashboardNotice } from "./home-dashboard-notice"
import type { HomeTab } from "./home-tab"
import { OpenObservationsList, RecentImportsList } from "./tab-lists"
import { StartHere } from "./start-here"
import { TaskCard } from "./task-card"

type Props = {
  tab: HomeTab
  onTabChange: (tab: HomeTab) => void
}

export function HomePage({ tab, onTabChange }: Props) {
  const [autoFocusTab, setAutoFocusTab] = useState<HomeTab | null>(tab)
  const noDatasource = useNoDatasource()
  const { principal } = useRouteContext({ from: "/_authed" })
  const { examples, agentReady } = useExamples()
  const [scope] = useState(() => draftOf(null, agentZone(undefined)))
  const change = (next: HomeTab) => {
    setAutoFocusTab(null)
    onTabChange(next)
  }

  return (
    <div className="mx-auto flex w-full max-w-[720px] flex-col gap-8 pt-[26px] pb-5 min-[1800px]:max-w-[960px] narrow:pt-2.5">
      <TopRowActions>
        <span className="text-xs text-muted-foreground narrow:hidden">
          {homeDate(new Date())}
        </span>
      </TopRowActions>
      <div className="flex flex-col gap-4">
        <HomeDashboardNotice />
        <div>
          <h1 className="text-xl font-semibold tracking-[-0.01em]">
            What are you working on?
          </h1>
          <p className="mt-1 text-[13px] text-muted-foreground">
            Ask Observe Agent, start an observation, or bring a dashboard over
            from Grafana.
          </p>
        </div>
        <TaskCard
          scope={scope}
          tab={tab}
          onTabChange={change}
          autoFocusTab={autoFocusTab}
        />
        {tab === "ask" && noDatasource ? (
          <BenchSetup besideScopeBar={false} />
        ) : null}
        {agentReady && !noDatasource ? (
          <StartSignals
            scope={scope}
            admin={principal.role === "admin"}
            examples={examples}
            listed={tab === "ask"}
          />
        ) : null}
      </div>
      {tab === "ask" ? <RecentChats title="Recent chats" /> : null}
      {tab === "observe" ? <OpenObservationsList /> : null}
      {tab === "import" ? <RecentImportsList /> : null}
      <NeedsYouList />
      <WorkingNowList />
      <PickUpList />
      <StartHere />
    </div>
  )
}

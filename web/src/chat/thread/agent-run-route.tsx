import { useQuery } from "@tanstack/react-query"

import { loadProblemText } from "@/api/errors"
import { LoadProblem } from "@/components/load-problem"
import { Skeleton } from "@/components/ui/skeleton"
import { savedAgentQuery } from "@/studio/queries"

import { ThreadView, type PanelToggle } from "./thread-view"
import { WakeCard } from "./wake-card"

export function AgentRunRoute({
  savedAgentId,
  threadId,
  panel,
}: {
  savedAgentId: string
  threadId: string
  panel?: PanelToggle | undefined
}) {
  const agent = useQuery(savedAgentQuery(savedAgentId))
  if (agent.isError && agent.data === undefined) {
    return (
      <LoadProblem
        title="Could not load this run"
        detail={loadProblemText(agent.error)}
        retrying={agent.isFetching}
        onRetry={() => void agent.refetch()}
      />
    )
  }
  if (agent.data === undefined) {
    return (
      <div aria-busy="true" className="pt-4">
        <Skeleton className="h-24 w-full rounded-card" />
      </div>
    )
  }
  if (agent.data.chat_id === null) {
    return <p className="pt-4 text-sm">Thread not found</p>
  }
  return (
    <ThreadView
      key={threadId}
      chatId={agent.data.chat_id}
      threadId={threadId}
      placement="centre"
      place={{ kind: "agent", savedAgentId }}
      parentLabel={agent.data.name}
      panel={panel}
      wake={(request) => (
        <WakeCard agent={agent.data} threadId={threadId} request={request} />
      )}
    />
  )
}

import { AgentRunRoute } from "@/chat/thread/agent-run-route"

import { useAgentObservation } from "./agent-observation-panel"

export function AgentRunPage({
  savedAgentId,
  threadId,
}: {
  savedAgentId: string
  threadId: string
}) {
  const { toggle, panel } = useAgentObservation(savedAgentId, threadId)
  return (
    <>
      <AgentRunRoute
        savedAgentId={savedAgentId}
        threadId={threadId}
        panel={toggle}
      />
      {panel}
    </>
  )
}

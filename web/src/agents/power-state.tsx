import { StatusLabel } from "@/components/status-label"

import type { ObserveAgent } from "./queries"

export function PowerState({ enabled }: { enabled: boolean }) {
  return enabled ? (
    <span className="text-13 font-medium">
      <StatusLabel tone="ok">On</StatusLabel>
    </span>
  ) : (
    <span className="text-13 text-muted-foreground">Off</span>
  )
}

export function modelLine(agent: ObserveAgent): string {
  return agent.model === null
    ? "No model configured"
    : [agent.provider, agent.model].filter(Boolean).join(" ")
}

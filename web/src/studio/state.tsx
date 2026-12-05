import { StatusLabel, type StatusTone } from "@/components/status-label"

import type { SavedAgent, SavedAgentState } from "./queries"

const stateText: Record<SavedAgentState, string> = {
  active: "Active",
  paused: "Paused",
  stopped_lost_access: "Stopped: owner lost access",
}

const stateTone: Record<SavedAgentState, StatusTone> = {
  active: "ok",
  paused: "none",
  stopped_lost_access: "warning",
}

export function SavedAgentStatus({ state }: { state: SavedAgentState }) {
  return <StatusLabel tone={stateTone[state]}>{stateText[state]}</StatusLabel>
}

export function mayDo(
  agent: Pick<SavedAgent, "allowed_actions">,
  action: SavedAgent["allowed_actions"][number]
): boolean {
  return agent.allowed_actions.includes(action)
}

const usd = new Intl.NumberFormat("en-US", {
  style: "currency",
  currency: "USD",
  maximumFractionDigits: 2,
})

export function budgetText(costCapUsd: number): string {
  return `${usd.format(costCapUsd)} a run`
}

export function savedAgentLink(id: string) {
  return {
    to: "/agents/saved/$savedAgentId",
    params: { savedAgentId: id },
  } as const
}

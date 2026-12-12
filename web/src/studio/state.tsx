import { StatusLabel, type StatusTone } from "@/components/status-label"

import type { SavedAgent, SavedAgentState } from "./queries"

export const savedAgentStateText: Record<SavedAgentState, string> = {
  active: "Active",
  paused: "Paused",
  paused_budget: "Paused: budget spent",
  paused_admin: "Paused by an Admin",
  stopped_lost_access: "Stopped: owner lost access",
  unreachable: "Unreachable",
}

export const savedAgentTone: Record<SavedAgentState, StatusTone> = {
  active: "ok",
  paused: "none",
  paused_budget: "warning",
  paused_admin: "none",
  stopped_lost_access: "warning",
  unreachable: "warning",
}

export function SavedAgentStatus({ state }: { state: SavedAgentState }) {
  return (
    <StatusLabel tone={savedAgentTone[state]}>
      {savedAgentStateText[state]}
    </StatusLabel>
  )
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

export function usdText(amount: number): string {
  return usd.format(amount)
}

export function budgetText(costCapUsd: number): string {
  return `${usd.format(costCapUsd)} a run`
}

export function monthText(spentUsd: number, monthlyCapUsd: number): string {
  return `${usd.format(spentUsd)} of ${usd.format(monthlyCapUsd)}`
}

export function savedAgentLink(id: string) {
  return {
    to: "/agents/saved/$savedAgentId",
    params: { savedAgentId: id },
  } as const
}

export function savedAgentSetupLink(id: string) {
  return {
    to: "/agents/saved/$savedAgentId/setup",
    params: { savedAgentId: id },
  } as const
}

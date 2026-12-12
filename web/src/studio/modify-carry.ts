import type { HistoryState } from "@tanstack/react-router"
import * as z from "zod/mini"

import { componentSchemas } from "@/api/schema.zod.gen"
import { isRecord } from "@/lib/parse"

import type { SavedAgent } from "./queries"
import type { CarriedTurns, DescribeTurn } from "./use-describe"

const carried = z.object({
  turns: z.array(
    z.object({ request: z.string(), draft: componentSchemas.SavedAgentDraft })
  ),
})

export function carriedTurns(
  value: unknown,
  agent: Pick<SavedAgent, "id" | "version">
): CarriedTurns | undefined {
  const parsed = z.safeParse(carried, value)
  if (!parsed.success || parsed.data.turns.length === 0) return undefined
  const { turns } = parsed.data
  const mine = turns.every((turn) => turn.draft.change?.agent_id === agent.id)
  if (!mine) return undefined
  return {
    turns,
    stale: turns.at(-1)?.draft.change?.base_version !== agent.version,
  }
}

export function carryState(turns: readonly DescribeTurn[]): HistoryState {
  const state: Record<string, unknown> = { modifyCarry: { turns } }
  return state
}

export function carriedOf(state: unknown): unknown {
  return isRecord(state) ? state.modifyCarry : undefined
}

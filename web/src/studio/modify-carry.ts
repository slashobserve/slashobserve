import type { HistoryState } from "@tanstack/react-router"
import * as z from "zod/mini"

import { componentSchemas } from "@/api/schema.zod.gen"
import { isRecord } from "@/lib/parse"

import type { SavedAgent } from "./queries"
import type { CarriedSession, DescribeTurn } from "./use-describe"

const carried = z.object({
  turns: z.array(
    z.object({ request: z.string(), draft: componentSchemas.SavedAgentDraft })
  ),
  staleRequests: z.optional(z.nullable(z.array(z.string()))),
})

export function carriedSession(
  value: unknown,
  agent: Pick<SavedAgent, "id" | "version">
): CarriedSession | undefined {
  const parsed = z.safeParse(carried, value)
  if (!parsed.success) return undefined
  const { turns, staleRequests = null } = parsed.data
  if (turns.length === 0 && staleRequests === null) return undefined
  const mine = turns.every((turn) => turn.draft.change?.agent_id === agent.id)
  if (!mine) return undefined
  const moved = turns.at(-1)?.draft.change?.base_version !== agent.version
  return {
    turns,
    staleRequests:
      staleRequests ??
      (moved && turns.length > 0 ? turns.map((turn) => turn.request) : null),
  }
}

export function carryState(
  turns: readonly DescribeTurn[],
  staleRequests: readonly string[] | null
): HistoryState {
  const state: Record<string, unknown> = {
    modifyCarry: { turns, staleRequests },
  }
  return state
}

export function carriedOf(state: unknown): unknown {
  return isRecord(state) ? state.modifyCarry : undefined
}

import * as z from "zod/mini"

import { componentSchemas } from "@/api/schema.zod.gen"

import type { SavedAgent } from "./queries"
import type { CarriedTurns, DescribeTurn } from "./use-describe"

declare module "@tanstack/history" {
  interface HistoryState {
    modifyCarry?: { turns: readonly DescribeTurn[] }
  }
}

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

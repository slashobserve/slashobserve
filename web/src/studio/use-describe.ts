import { useState } from "react"

import { problemText } from "@/api/errors"

import { describeProblems, requestProblem } from "./describe-state"
import {
  useDraftSavedAgent,
  type ExistingSavedAgent,
  type SavedAgentDraft,
} from "./queries"

type DescribeTurn = { request: string; draft: SavedAgentDraft }

export type Existing = { request: string; agents: ExistingSavedAgent[] }

export type DescribeSession = {
  turns: readonly DescribeTurn[]
  latest: SavedAgentDraft | null
  existing: Existing | null
  pending: boolean
  problem: string | null
  ask: (request: string) => Promise<boolean>
  buildNew: () => Promise<boolean>
  discard: () => void
}

export function useDescribe(): DescribeSession {
  const draft = useDraftSavedAgent()
  const [turns, setTurns] = useState<readonly DescribeTurn[]>([])
  const [existing, setExisting] = useState<Existing | null>(null)
  const [problem, setProblem] = useState<string | null>(null)
  const latest = turns.at(-1)?.draft ?? null

  async function send(request: string, buildNew: boolean): Promise<boolean> {
    const invalid = requestProblem(request)
    if (invalid !== null) {
      setProblem(invalid)
      return false
    }
    setProblem(null)
    try {
      const result = await draft.mutateAsync({
        request: request.trim(),
        ...(latest === null ? {} : { previous: latest }),
        ...(buildNew ? { build_new: true } : {}),
      })
      if (result.draft === null) {
        setExisting({ request, agents: result.existing })
        return true
      }
      const made = result.draft
      setExisting(null)
      setTurns((current) => [...current, { request, draft: made }])
      return true
    } catch (error) {
      setProblem(problemText(error, describeProblems))
      return false
    }
  }

  return {
    turns,
    latest,
    existing,
    pending: draft.isPending,
    problem,
    ask: (request) => send(request, false),
    buildNew: () =>
      existing === null ? Promise.resolve(false) : send(existing.request, true),
    discard: () => {
      setTurns([])
      setExisting(null)
      setProblem(null)
    },
  }
}

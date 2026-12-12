import { useState } from "react"

import { ApiError, problemText } from "@/api/errors"

import {
  describeProblems,
  redraftText,
  requestProblem,
  versionConflictCode,
} from "./describe-state"
import {
  useDraftSavedAgent,
  type ExistingSavedAgent,
  type SavedAgentDraft,
} from "./queries"

type DescribeTurn = { request: string; draft: SavedAgentDraft }

type ChangeTarget = { agentId: string; baseVersion: number }

export type Existing = { request: string; agents: ExistingSavedAgent[] }

export type DescribeSession = {
  turns: readonly DescribeTurn[]
  latest: SavedAgentDraft | null
  existing: Existing | null
  pending: boolean
  problem: string | null
  stale: boolean
  ask: (request: string) => Promise<boolean>
  buildNew: () => Promise<boolean>
  discard: () => void
  markStale: () => void
  redraft: (target: ChangeTarget) => Promise<boolean>
}

type Send = {
  request: string
  history: readonly string[]
  previous: SavedAgentDraft | null
  target?: ChangeTarget | undefined
  buildNew?: boolean
  replace?: boolean
}

export function useDescribe(target?: ChangeTarget): DescribeSession {
  const draft = useDraftSavedAgent()
  const [turns, setTurns] = useState<readonly DescribeTurn[]>([])
  const [existing, setExisting] = useState<Existing | null>(null)
  const [problem, setProblem] = useState<string | null>(null)
  const [staleRequests, setStaleRequests] = useState<readonly string[] | null>(
    null
  )
  const latest = turns.at(-1)?.draft ?? null
  const requests = turns.map((turn) => turn.request)

  async function send({
    request,
    history,
    previous,
    target: sentTarget,
    buildNew = false,
    replace = false,
  }: Send): Promise<boolean> {
    const invalid = requestProblem(request)
    if (invalid !== null) {
      setProblem(invalid)
      return false
    }
    setProblem(null)
    try {
      const result = await draft.mutateAsync({
        request: request.trim(),
        ...(previous === null ? {} : { previous }),
        ...(previous === null && sentTarget !== undefined
          ? {
              agent_id: sentTarget.agentId,
              base_version: sentTarget.baseVersion,
            }
          : {}),
        ...(buildNew ? { build_new: true } : {}),
      })
      if (result.draft === null) {
        setExisting({ request, agents: result.existing })
        return true
      }
      const made = result.draft
      setExisting(null)
      setStaleRequests(null)
      setTurns((current) =>
        replace
          ? [{ request, draft: made }]
          : [...current, { request, draft: made }]
      )
      return true
    } catch (error) {
      if (error instanceof ApiError && error.code === versionConflictCode) {
        setStaleRequests([...history, request])
      } else {
        setProblem(problemText(error, describeProblems))
      }
      return false
    }
  }

  return {
    turns,
    latest,
    existing,
    pending: draft.isPending,
    problem,
    stale: staleRequests !== null,
    ask: (request) =>
      send({ request, history: requests, previous: latest, target }),
    buildNew: () =>
      existing === null
        ? Promise.resolve(false)
        : send({
            request: existing.request,
            history: requests,
            previous: latest,
            target,
            buildNew: true,
          }),
    discard: () => {
      setTurns([])
      setExisting(null)
      setProblem(null)
      setStaleRequests(null)
    },
    markStale: () => setStaleRequests(requests),
    redraft: (fresh) =>
      send({
        request: redraftText(staleRequests ?? requests),
        history: [],
        previous: null,
        target: fresh,
        replace: true,
      }),
  }
}

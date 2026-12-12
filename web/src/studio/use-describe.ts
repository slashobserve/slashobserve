import { useState } from "react"

import { ApiError, problemText } from "@/api/errors"

import {
  describeProblems,
  redraftText,
  redraftTruncatedText,
  requestProblem,
  versionConflictCode,
} from "./describe-state"
import {
  useDraftSavedAgent,
  type ExistingSavedAgent,
  type SavedAgentDraft,
} from "./queries"

export type DescribeTurn = { request: string; draft: SavedAgentDraft }

type ChangeTarget = { agentId: string; baseVersion: number }

export type Existing = { request: string; agents: ExistingSavedAgent[] }

export type DescribeSession = {
  turns: readonly DescribeTurn[]
  latest: SavedAgentDraft | null
  existing: Existing | null
  pending: boolean
  problem: string | null
  notice: string | null
  stale: boolean
  staleRequests: readonly string[] | null
  ask: (request: string) => Promise<boolean>
  buildNew: () => Promise<boolean>
  discard: () => void
  markStale: () => void
  replaceLatest: (draft: SavedAgentDraft) => void
  redraft: (target: ChangeTarget, extra?: string) => Promise<Outcome>
}

export type Outcome = "drafted" | "stale" | "failed"

type Send = {
  request: string
  stale: readonly string[]
  previous: SavedAgentDraft | null
  target?: ChangeTarget | undefined
  buildNew?: boolean
  replace?: boolean
}

export type CarriedSession = {
  turns: readonly DescribeTurn[]
  staleRequests: readonly string[] | null
}

export function useDescribe(
  target?: ChangeTarget,
  carried?: CarriedSession
): DescribeSession {
  const draft = useDraftSavedAgent()
  const [turns, setTurns] = useState<readonly DescribeTurn[]>(
    carried?.turns ?? []
  )
  const [existing, setExisting] = useState<Existing | null>(null)
  const [problem, setProblem] = useState<string | null>(null)
  const [notice, setNotice] = useState<string | null>(null)
  const [staleRequests, setStaleRequests] = useState<readonly string[] | null>(
    () => carried?.staleRequests ?? null
  )
  const [edited, setEdited] = useState<SavedAgentDraft | null>(null)
  const latest = edited ?? turns.at(-1)?.draft ?? null
  const requests = turns.map((turn) => turn.request)

  async function send({
    request,
    stale,
    previous,
    target: sentTarget,
    buildNew = false,
    replace = false,
  }: Send): Promise<Outcome> {
    const invalid = requestProblem(request)
    if (invalid !== null) {
      setProblem(invalid)
      return "failed"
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
        return "drafted"
      }
      const made = result.draft
      setExisting(null)
      setStaleRequests(null)
      setEdited(null)
      setTurns((current) =>
        replace
          ? [{ request, draft: made }]
          : [...current, { request, draft: made }]
      )
      return "drafted"
    } catch (error) {
      if (error instanceof ApiError && error.code === versionConflictCode) {
        setStaleRequests(stale)
        return "stale"
      }
      setProblem(problemText(error, describeProblems))
      return "failed"
    }
  }

  return {
    turns,
    latest,
    existing,
    pending: draft.isPending,
    problem,
    notice,
    stale: staleRequests !== null,
    staleRequests,
    ask: async (request) => {
      setNotice(null)
      const outcome = await send({
        request,
        stale: [...(staleRequests ?? requests), request],
        previous: latest,
        target,
      })
      return outcome !== "failed"
    },
    buildNew: async () =>
      existing !== null &&
      (await send({
        request: existing.request,
        stale: [...requests, existing.request],
        previous: latest,
        target,
        buildNew: true,
      })) !== "failed",
    discard: () => {
      setTurns([])
      setEdited(null)
      setExisting(null)
      setProblem(null)
      setStaleRequests(null)
      setNotice(null)
    },
    markStale: () => setStaleRequests(requests),
    replaceLatest: setEdited,
    redraft: (fresh, extra) => {
      const all = [
        ...(staleRequests ?? requests),
        ...(extra === undefined ? [] : [extra]),
      ]
      const joined = redraftText(all)
      setNotice(joined.truncated ? redraftTruncatedText : null)
      return send({
        request: joined.text,
        stale: all,
        previous: null,
        target: fresh,
        replace: true,
      })
    },
  }
}

import { useState, useSyncExternalStore } from "react"
import { queryOptions, useQuery } from "@tanstack/react-query"
import { useRouteContext } from "@tanstack/react-router"
import * as z from "zod/mini"

import { api } from "@/api/client"
import { unwrap } from "@/api/errors"
import { useServerOffers } from "@/api/me"
import { agentKeys } from "@/api/keys"
import { agentToken, observeAgent } from "@/comments/mentions"
import { parseJson } from "@/lib/parse"
import { scopedKey } from "@/lib/scoped-storage"

import { deliveryGate, type GateInput } from "./delivery"
import {
  commentDetailOf,
  observerResponder,
  responderGroups,
  responderOf,
  subjectParam,
  takesModel,
  type AgentListItem,
  type Responder,
} from "./responder"
import type { Subject } from "./send-plan"
import type { ResponderState } from "./use-responder"

const pageSize = 250
const stickyKey = "slashobserve-comment-agent"
const stickySchema = z.record(z.string(), z.string())

export type CommentAsk = {
  shown: boolean
  ticked: boolean
  tickable: boolean
  on: boolean
  setTicked: (ticked: boolean) => void
  picker: ResponderState
  token: string | null
  agentName: string | null
}

function commentAgentsQuery(subject: string | undefined) {
  return queryOptions({
    queryKey: agentKeys.commentAgents(subject ?? ""),
    queryFn: ({ signal }) =>
      api
        .GET("/agents", {
          params: {
            query: {
              purpose: "comment_agent",
              limit: pageSize,
              ...(subject === undefined ? {} : { subject }),
            },
          },
          signal,
        })
        .then(unwrap),
    staleTime: 30_000,
    retry: false,
  })
}

const listeners = new Set<() => void>()
let unsaved: string | null = null

function readRaw(): string | null {
  if (unsaved !== null) return unsaved
  const key = scopedKey(stickyKey)
  if (key === null) return null
  try {
    return localStorage.getItem(key)
  } catch {
    return null
  }
}

function stickyPicks(raw: string | null): Record<string, string> {
  return parseJson(stickySchema, raw, {})
}

function writeSticky(subject: string, agentId: string) {
  const raw = JSON.stringify({
    ...stickyPicks(readRaw()),
    [subject]: agentId,
  })
  const key = scopedKey(stickyKey)
  unsaved = raw
  if (key !== null) {
    try {
      localStorage.setItem(key, raw)
      unsaved = null
    } catch {
      unsaved = raw
    }
  }
  for (const listener of listeners) listener()
}

function subscribe(listener: () => void) {
  listeners.add(listener)
  return () => listeners.delete(listener)
}

export function commentAgentToken(agent: AgentListItem): string | null {
  switch (agent.kind) {
    case "builtin":
      return agentToken(observeAgent)
    case "mcp":
      return agent.grant_id === null
        ? null
        : agentToken({ kind: "grant", id: agent.grant_id, name: agent.name })
    case "service_account":
      return agent.service_account_id === null
        ? null
        : agentToken({
            kind: "service_account",
            id: agent.service_account_id,
            name: agent.name,
          })
    case "saved":
    case "a2a":
      return agentToken({ kind: "a2a", id: agent.id, name: agent.name })
  }
}

export function chosenCommentAgent(
  agents: readonly AgentListItem[],
  defaultId: string | null | undefined,
  stickyId: string | undefined
): AgentListItem | null {
  const sticky = agents.find((agent) => agent.id === stickyId)
  if (sticky !== undefined) return sticky
  return agents.find((agent) => agent.id === defaultId) ?? agents[0] ?? null
}

export function asksBlocked(
  gate: GateInput,
  responder: Responder | null
): boolean {
  const delivery = { to: "agent", visibleTo: "everyone" } as const
  if (deliveryGate(gate, delivery).kind === "blocked") return true
  return takesModel(responder) && gate.agentAvailable === false
}

export function useCommentAsk(
  subject: Subject | null,
  gate: GateInput
): CommentAsk {
  const param = subject === null ? undefined : subjectParam(subject)
  const { principal } = useRouteContext({ from: "/_authed" })
  const builtinOn = useServerOffers().builtin_agent
  const listed = useQuery({
    ...commentAgentsQuery(param),
    enabled: param !== undefined && gate.canComment,
  }).data
  const picks = stickyPicks(
    useSyncExternalStore(subscribe, readRaw, () => null)
  )
  const [ticked, setTicked] = useState(true)
  const agents = listed?.agents ?? []
  const chosen =
    listed === undefined
      ? null
      : chosenCommentAgent(
          agents,
          listed.default_agent_id,
          param === undefined ? undefined : picks[param]
        )
  const current: Responder | null =
    chosen !== null
      ? responderOf(chosen)
      : listed === undefined && builtinOn
        ? observerResponder
        : null
  const tickable = current !== null && !asksBlocked(gate, current)
  const on = ticked && tickable
  return {
    shown: current !== null,
    ticked: ticked && tickable,
    tickable,
    on,
    setTicked,
    picker: {
      active: true,
      groups: responderGroups(
        agents,
        listed?.default_agent_id ?? null,
        commentDetailOf(principal.id)
      ),
      current,
      choose: (agent) => {
        if (param !== undefined) writeSticky(param, agent.id)
      },
      pick: null,
      resolving: false,
      locked: false,
      reset: () => undefined,
    },
    token:
      current === null
        ? null
        : chosen === null
          ? agentToken(observeAgent)
          : commentAgentToken(chosen),
    agentName: current?.name ?? null,
  }
}

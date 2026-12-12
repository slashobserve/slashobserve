import {
  infiniteQueryOptions,
  queryOptions,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query"

import { api } from "@/api/client"
import { unwrap, type ProblemTexts } from "@/api/errors"
import { agentKeys, savedAgentKeys } from "@/api/keys"
import type { components, operations } from "@/api/schema.gen"
import { followCursor } from "@/lib/follow-cursor"
import { noCursor } from "@/lib/paging"

export type SavedAgent = components["schemas"]["SavedAgent"]
export type SavedAgentState = SavedAgent["state"]
export type SavedAgentVersion = components["schemas"]["SavedAgentVersion"]
export type CreateSavedAgent = components["schemas"]["CreateSavedAgentRequest"]
export type UpdateSavedAgent = components["schemas"]["UpdateSavedAgentRequest"]
export type SavedAgentDraft = components["schemas"]["SavedAgentDraft"]
export type ExistingSavedAgent = components["schemas"]["ExistingSavedAgent"]
export type EditSavedAgentDraft =
  components["schemas"]["EditSavedAgentDraftRequest"]
export type DraftSavedAgent = components["schemas"]["DraftSavedAgentRequest"]
export type DraftBacktestRequest =
  components["schemas"]["BacktestDraftSavedAgentTriggerRequest"]

const everyPageSize = 250
const maxPages = 100

export function everySavedAgentQuery() {
  return queryOptions({
    queryKey: savedAgentKeys.every(),
    queryFn: ({ signal }) =>
      followCursor(
        (cursor) =>
          api
            .GET("/saved-agents", {
              params: {
                query: {
                  limit: everyPageSize,
                  ...(cursor === undefined ? {} : { cursor }),
                },
              },
              signal,
            })
            .then(unwrap)
            .then((page) => ({
              items: page.saved_agents,
              next: page.next_cursor ?? null,
            })),
        maxPages
      ),
    staleTime: 15_000,
  })
}

export function savedAgentQuery(id: string) {
  return queryOptions({
    queryKey: savedAgentKeys.detail(id),
    queryFn: ({ signal }) =>
      api
        .GET("/saved-agents/{id}", { params: { path: { id } }, signal })
        .then(unwrap),
    staleTime: 5_000,
  })
}

export function savedAgentVersionsQuery(id: string) {
  return infiniteQueryOptions({
    queryKey: savedAgentKeys.versions(id),
    queryFn: ({ pageParam, signal }) =>
      api
        .GET("/saved-agents/{id}/versions", {
          params: {
            path: { id },
            query: pageParam === undefined ? {} : { cursor: pageParam },
          },
          signal,
        })
        .then(unwrap),
    initialPageParam: noCursor,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
    staleTime: 5_000,
  })
}

export type RunThread = components["schemas"]["SavedAgentRunThread"]
export type RunThreadShow = NonNullable<
  NonNullable<
    operations["listSavedAgentRunThreads"]["parameters"]["query"]
  >["show"]
>

export function savedAgentRunThreadsQuery(id: string, show: RunThreadShow) {
  return infiniteQueryOptions({
    queryKey: savedAgentKeys.threads(id, show),
    queryFn: ({ pageParam, signal }) =>
      api
        .GET("/saved-agents/{id}/threads", {
          params: {
            path: { id },
            query:
              pageParam === undefined ? { show } : { show, cursor: pageParam },
          },
          signal,
        })
        .then(unwrap),
    initialPageParam: noCursor,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
    staleTime: 5_000,
  })
}

export type AgentChatMessage = components["schemas"]["ChatMessage"]

const chatPollMs = 10_000

export function agentChatQuery(chatId: string) {
  return infiniteQueryOptions({
    queryKey: savedAgentKeys.chat(chatId),
    queryFn: ({ pageParam, signal }) =>
      api
        .GET("/chats/{id}/messages", {
          params: {
            path: { id: chatId },
            query: pageParam === undefined ? {} : { cursor: pageParam },
          },
          signal,
        })
        .then(unwrap),
    initialPageParam: noCursor,
    getNextPageParam: (last) => last.next_cursor ?? undefined,
    refetchInterval: chatPollMs,
  })
}

export function useAskInAgentChat(chatId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: {
      body: string
      clientId: string
      timeZone: string
      threadId?: string
    }) =>
      api
        .POST("/chats/{id}/messages", {
          params: { path: { id: chatId } },
          body: {
            body: input.body,
            client_id: input.clientId,
            time_zone: input.timeZone,
            ...(input.threadId === undefined
              ? {}
              : { thread_id: input.threadId }),
          },
        })
        .then(unwrap),
    onSettled: () =>
      Promise.all([
        queryClient.invalidateQueries({
          queryKey: savedAgentKeys.chat(chatId),
        }),
        queryClient.invalidateQueries({
          queryKey: [...savedAgentKeys.all, "threads"],
        }),
      ]),
  })
}

export function savedAgentToolsQuery(agentId?: string) {
  return queryOptions({
    queryKey: savedAgentKeys.tools(agentId),
    queryFn: ({ signal }) =>
      api
        .GET("/saved-agent-tools", {
          params: { query: agentId === undefined ? {} : { agent_id: agentId } },
          signal,
        })
        .then(unwrap)
        .then((body) => body.tools),
    staleTime: 60_000,
  })
}

function useRefresh() {
  const queryClient = useQueryClient()
  return () =>
    Promise.all([
      queryClient.invalidateQueries({ queryKey: savedAgentKeys.all }),
      queryClient.invalidateQueries({ queryKey: agentKeys.all }),
    ])
}

export function useCreateSavedAgent() {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (body: CreateSavedAgent) =>
      api.POST("/saved-agents", { body }).then(unwrap),
    onSettled: refresh,
  })
}

export function useUpdateSavedAgent(id: string) {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (body: UpdateSavedAgent) =>
      api
        .PATCH("/saved-agents/{id}", { params: { path: { id } }, body })
        .then(unwrap),
    onSettled: refresh,
  })
}

export function useAddA2AAgent() {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (body: CreateSavedAgent) =>
      api.POST("/saved-agents", { body }).then(unwrap),
    gcTime: 0,
    onSettled: refresh,
  })
}

export function useChangeA2AAgent(id: string) {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (body: UpdateSavedAgent) =>
      api
        .PATCH("/saved-agents/{id}", { params: { path: { id } }, body })
        .then(unwrap),
    gcTime: 0,
    onSettled: refresh,
  })
}

export function useDraftSavedAgent() {
  return useMutation({
    mutationFn: (body: DraftSavedAgent) =>
      api.POST("/saved-agents/draft", { body }).then(unwrap),
  })
}

export function useEditSavedAgentDraft() {
  return useMutation({
    mutationFn: (input: { runId: string; edit: EditSavedAgentDraft }) =>
      api
        .PATCH("/saved-agents/drafts/{run_id}", {
          params: { path: { run_id: input.runId } },
          body: input.edit,
        })
        .then(unwrap),
  })
}

export function useApplySavedAgentDraft(id: string) {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (draft: SavedAgentDraft) =>
      api
        .POST("/saved-agents/{id}/apply-draft", {
          params: { path: { id } },
          body: { draft },
        })
        .then(unwrap),
    onSettled: refresh,
  })
}

export function draftBacktestQuery(
  body: DraftBacktestRequest,
  windowSeconds: number
) {
  return queryOptions({
    queryKey: savedAgentKeys.draftBacktest(body, windowSeconds),
    queryFn: ({ signal }) =>
      api
        .POST("/saved-agents/backtest", {
          params: { query: { window_seconds: windowSeconds } },
          body,
          signal,
        })
        .then(unwrap),
    staleTime: 60_000,
    retry: false,
  })
}

export function usePauseSavedAgent() {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (id: string) =>
      api
        .POST("/saved-agents/{id}/pause", { params: { path: { id } } })
        .then(unwrap),
    onSettled: refresh,
  })
}

export function useResumeSavedAgent() {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (id: string) =>
      api
        .POST("/saved-agents/{id}/resume", { params: { path: { id } } })
        .then(unwrap),
    onSettled: refresh,
  })
}

export function usePauseAllSavedAgents() {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: () => api.POST("/saved-agents/pause-all").then(unwrap),
    onSettled: refresh,
  })
}

export function useResumeAllSavedAgents() {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: () => api.POST("/saved-agents/resume-all").then(unwrap),
    onSettled: refresh,
  })
}

export function useRunSavedAgent() {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (id: string) =>
      api
        .POST("/saved-agents/{id}/run", { params: { path: { id } } })
        .then(unwrap),
    onSettled: refresh,
  })
}

export function useDeleteSavedAgent() {
  const refresh = useRefresh()
  return useMutation({
    mutationFn: (id: string) =>
      api
        .DELETE("/saved-agents/{id}", { params: { path: { id } } })
        .then(unwrap),
    onSettled: refresh,
  })
}

export const savedAgentProblems: ProblemTexts = {
  codes: {
    draft_changed:
      "The draft changed while you were editing it. Discard it, or ask Observer again.",
    cannot_draft: "This edit leaves nothing to change.",
    saved_agent_name_taken: "Another saved agent already has this name.",
    saved_agent_stopped:
      "The owner can no longer read everything this agent is scoped to.",
    saved_agent_budget_spent:
      "This agent has used its monthly budget. It runs again when the month turns or its budget is raised.",
    model_unpriced:
      "This model has no price, so the agent's budget cannot be enforced.",
    scope_not_readable: "The owner cannot read part of this scope.",
    tool_not_allowed: "The owner may not give this agent one of these tools.",
  },
  notFound: "This saved agent no longer exists.",
}

import { useEffect, useRef } from "react"
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"

import { api } from "@/api/client"
import { ApiError, unwrap } from "@/api/errors"
import { chatKeys } from "@/api/keys"
import type { components } from "@/api/schema.gen"
import { observeRequestQuery } from "@/observe/queries"

import { useChatMessages, useLoadUntil } from "../chat-messages"
import { useChat } from "../chats-queries"
import { replyRunStatus, threadWorking } from "./thread-model"

export type ThreadReply = components["schemas"]["Message"]

const livePollMs = 5000

function useReplies(chatId: string, threadId: string, live: boolean) {
  return useQuery({
    queryKey: chatKeys.thread(chatId, threadId),
    queryFn: ({ signal }) =>
      api
        .GET("/threads/{thread_id}/messages", {
          params: { path: { thread_id: threadId } },
          signal,
        })
        .then(unwrap),
    retry: false,
    refetchInterval: (query) =>
      live || query.state.data?.messages.some((m) => replyRunStatus(m) !== null)
        ? livePollMs
        : false,
  })
}

export function repliesUnreadable(replies: {
  isError: boolean
  error: unknown
}): boolean {
  return (
    replies.isError &&
    !(replies.error instanceof ApiError && replies.error.status === 404)
  )
}

export function useThread(chatId: string, threadId: string) {
  const messages = useChatMessages(chatId)
  const root = messages.messages.find((message) => message.id === threadId)
  useLoadUntil(messages.query, root !== undefined)
  const runId = root?.thread?.digest?.run?.id ?? root?.run?.id ?? null
  const request = useQuery({
    ...observeRequestQuery(runId ?? ""),
    enabled: runId !== null,
    retry: false,
  }).data
  const working = threadWorking(request)
  const replies = useReplies(chatId, threadId, working)
  const queryClient = useQueryClient()
  const wasWorking = useRef(working)
  useEffect(() => {
    if (wasWorking.current && !working) {
      void queryClient.invalidateQueries({
        queryKey: chatKeys.thread(chatId, threadId),
      })
      void queryClient.invalidateQueries({
        queryKey: chatKeys.messages(chatId),
      })
    }
    wasWorking.current = working
  }, [working, queryClient, chatId, threadId])
  const chat = useChat(chatId)
  const posted = replies.data?.messages.filter((message) => !message.is_root)
  return {
    query: messages.query,
    readOnly: messages.readOnly,
    root,
    runId,
    request,
    replies,
    posted: posted ?? [],
    chat: chat.data?.chat,
  }
}

export type ThreadState = ReturnType<typeof useThread>

export function useSetThreadResolved(chatId: string, threadId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (resolved: boolean) =>
      (resolved
        ? api.POST("/threads/{thread_id}/resolve", {
            params: { path: { thread_id: threadId } },
          })
        : api.POST("/threads/{thread_id}/reopen", {
            params: { path: { thread_id: threadId } },
          })
      ).then(unwrap),
    onSettled: () => {
      void queryClient.invalidateQueries({
        queryKey: chatKeys.messages(chatId),
      })
      void queryClient.invalidateQueries({
        queryKey: chatKeys.thread(chatId, threadId),
      })
    },
  })
}

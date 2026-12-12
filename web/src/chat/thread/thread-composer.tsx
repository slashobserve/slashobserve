import { useQueryClient } from "@tanstack/react-query"
import { useRouteContext } from "@tanstack/react-router"

import { chatKeys, observeKeys } from "@/api/keys"
import { Composer, type ComposerSize } from "@/conversation/composer"
import { threadPlace, ungated, type Place } from "@/conversation/delivery"
import { useComposer, type SentResult } from "@/conversation/use-composer"

import { chatSubject } from "../conversation"
import { threadWorking, type QueuedFollowUp } from "./thread-model"
import type { ThreadState } from "./use-thread"

export function ThreadComposer({
  chatId,
  threadId,
  state,
  size,
  placeholder,
}: {
  chatId: string
  threadId: string
  state: ThreadState
  size: ComposerSize
  placeholder: string
}) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const queryClient = useQueryClient()
  const { chat, request } = state
  const working = threadWorking(request)
  const shared = chat?.visibility === "shared"
  const place: Place = shared
    ? threadPlace(threadId, null)
    : { kind: "chat", chatId, threadId }
  const model = useComposer({
    subject: chatSubject(chat),
    place,
    gate: ungated,
    queues: working,
    runningRequestId:
      working && request?.requested_by.id === principal.id
        ? request.id
        : undefined,
    onSent: (sent: SentResult) => {
      const queuedKey = chatKeys.threadQueued(chatId, threadId)
      if (sent.via === "queued") {
        const followUp: QueuedFollowUp | null =
          sent.queued === null
            ? null
            : { prompt: sent.queued.prompt, at: sent.queued.created_at }
        queryClient.setQueryData(queuedKey, followUp)
        return
      }
      queryClient.setQueryData(queuedKey, null)
      void queryClient.invalidateQueries({
        queryKey: chatKeys.messages(chatId),
      })
      void queryClient.invalidateQueries({
        queryKey: chatKeys.thread(chatId, threadId),
      })
      if (sent.via === "chat") {
        void queryClient.invalidateQueries({ queryKey: observeKeys.mineAll() })
      }
    },
  })
  return (
    <Composer
      model={model}
      size={size}
      rows={size === "full" ? 2 : 1}
      placeholder={placeholder}
    />
  )
}

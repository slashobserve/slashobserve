import { useMutation, useQueryClient } from "@tanstack/react-query"

import { api } from "@/api/client"
import { unwrap } from "@/api/errors"
import { observeKeys } from "@/api/keys"
import type { components } from "@/api/schema.gen"

export type ChatPosted = components["schemas"]["ChatPosted"]

type PostInput = {
  chatId: string
  body: string
  kind: "ask" | "investigate"
  clientId: string
  timeZone: string | undefined
  context: components["schemas"]["ContextRefInput"][] | undefined
}

export function usePostChatMessage() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({
      chatId,
      body,
      kind,
      clientId,
      timeZone,
      context,
    }: PostInput) =>
      api
        .POST("/chats/{id}/messages", {
          params: { path: { id: chatId } },
          body: {
            body,
            kind,
            client_id: clientId,
            ...(timeZone === undefined ? {} : { time_zone: timeZone }),
            ...(context === undefined || context.length === 0
              ? {}
              : { context }),
          },
        })
        .then(unwrap),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: observeKeys.mineAll() }),
  })
}

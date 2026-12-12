import {
  useMutation,
  useQueryClient,
  type InfiniteData,
  type QueryKey,
} from "@tanstack/react-query"
import { toast } from "sonner"

import { api } from "@/api/client"
import { unwrap } from "@/api/errors"
import type { components } from "@/api/schema.gen"

import type { ThreadPage } from "./thread-queries"

export type Reaction = components["schemas"]["Reaction"]

function withReactions(
  data: InfiniteData<ThreadPage, string | undefined> | undefined,
  messageId: string,
  reactions: Reaction[]
) {
  if (data === undefined) return data
  return {
    ...data,
    pages: data.pages.map((page) => ({
      ...page,
      messages: page.messages.map((message) =>
        message.id === messageId ? { ...message, reactions } : message
      ),
    })),
  }
}

export function useReactToMessage(queryKey: QueryKey) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (input: { messageId: string; emoji: string; on: boolean }) => {
      const params = {
        params: {
          path: { message_id: input.messageId, emoji: input.emoji },
        },
      }
      return (
        input.on
          ? api.PUT("/messages/{message_id}/reactions/{emoji}", params)
          : api.DELETE("/messages/{message_id}/reactions/{emoji}", params)
      ).then(unwrap)
    },
    onSuccess: async (body) => {
      await queryClient.cancelQueries({ queryKey })
      queryClient.setQueryData<InfiniteData<ThreadPage, string | undefined>>(
        queryKey,
        (data) => withReactions(data, body.message_id, body.reactions)
      )
    },
    onError: () => toast.error("Could not update the reaction"),
    onSettled: () => queryClient.invalidateQueries({ queryKey }),
  })
}

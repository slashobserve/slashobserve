import { useState } from "react"
import {
  Link,
  createFileRoute,
  redirect,
  useRouter,
} from "@tanstack/react-router"

import { ApiError, loadProblemText } from "@/api/errors"
import { resolveRunPlace } from "@/chat/run-thread"
import { LoadProblem } from "@/components/load-problem"
import { buttonVariants } from "@/components/ui/button"
import { useDocumentTitle } from "@/lib/document-title"
import { chatLink, chatThreadLink } from "@/lib/links"
import { cannotOpenChatText, cannotOpenChatTitle } from "@/observe/not-openable"
import { cn } from "@/lib/utils"

export const Route = createFileRoute("/_authed/_shell/_chat/c/$requestId")({
  beforeLoad: async ({ params, context }) => {
    const place = await resolveRunPlace(context.queryClient, params.requestId)
    switch (place.kind) {
      case "thread":
        throw redirect({
          ...chatThreadLink(place.chatId, place.threadId),
          replace: true,
        })
      case "message":
        throw redirect({
          ...chatLink(place.chatId),
          search: { message: place.messageId },
          replace: true,
        })
      case "chat":
        throw redirect({ ...chatLink(place.chatId), replace: true })
    }
  },
  errorComponent: RunRedirectError,
})

function RunRedirectError({
  error,
  reset,
}: {
  error: unknown
  reset: () => void
}) {
  const router = useRouter()
  const [retrying, setRetrying] = useState(false)
  const missing = error instanceof ApiError && error.status === 404
  useDocumentTitle(missing ? cannotOpenChatTitle : "Could not load the chat")
  if (missing) {
    return (
      <div className="flex min-h-full flex-col items-center justify-center gap-4 text-center">
        <h1 className="text-2xl font-semibold">{cannotOpenChatTitle}</h1>
        <p className="max-w-[44ch] text-sm text-muted-foreground">
          {cannotOpenChatText}
        </p>
        <Link to="/ask" className={cn(buttonVariants({ variant: "outline" }))}>
          Back to Observe
        </Link>
      </div>
    )
  }
  return (
    <LoadProblem
      title="Could not load the chat"
      detail={loadProblemText(error)}
      retrying={retrying}
      onRetry={() => {
        setRetrying(true)
        reset()
        void router.invalidate().finally(() => setRetrying(false))
      }}
    />
  )
}

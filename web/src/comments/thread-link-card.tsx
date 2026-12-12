import { useQuery } from "@tanstack/react-query"
import { useRouter } from "@tanstack/react-router"

import { api } from "@/api/client"
import { unwrap } from "@/api/errors"
import { objectKeys } from "@/api/keys"
import { StatusLabel } from "@/components/status-label"

import { threadLinksIn, type ThreadLink } from "./thread-link"

const cardStaleMs = 60_000

function cardQuery(kind: "chat" | "thread", id: string) {
  return {
    queryKey: objectKeys.card(kind, id),
    queryFn: ({ signal }: { signal: AbortSignal }) =>
      api
        .GET("/objects/{kind}/card", {
          params: { path: { kind }, query: { id } },
          signal,
        })
        .then(unwrap),
    staleTime: cardStaleMs,
    retry: false,
  }
}

function ThreadLinkCard({ link }: { link: ThreadLink }) {
  const router = useRouter()
  const thread = useQuery(cardQuery("thread", link.id))
  const chatId = thread.data?.links.find((link) => link.kind === "chat")?.id
  const chat = useQuery({
    ...cardQuery("chat", chatId ?? ""),
    enabled: chatId !== undefined,
  })
  if (thread.data === undefined) return null
  const resolved = thread.data.state.name === "resolved"
  return (
    <a
      href={link.href}
      onClick={(event) => {
        if (event.button !== 0 || event.metaKey || event.ctrlKey) return
        event.preventDefault()
        void router.navigate({ href: link.href })
      }}
      className="mt-1.5 flex min-w-0 flex-col gap-0.5 rounded-md border border-border px-2.5 py-1.5 text-13 no-underline hover:bg-accent"
    >
      <span className="flex items-center justify-between gap-2 text-xs text-muted-foreground">
        <span className="truncate">{chat.data?.title ?? "Discussion"}</span>
        <StatusLabel tone={resolved ? "ok" : "none"}>
          {resolved ? "Resolved" : "Open"}
        </StatusLabel>
      </span>
      <span className="truncate">{thread.data.title}</span>
    </a>
  )
}

export function ThreadLinkCards({ body }: { body: string }) {
  const links = threadLinksIn(body, window.location.origin)
  if (links.length === 0) return null
  return (
    <div className="flex flex-col">
      {links.map((link) => (
        <ThreadLinkCard key={link.id} link={link} />
      ))}
    </div>
  )
}

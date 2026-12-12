import { useInfiniteQuery } from "@tanstack/react-query"

import { AuthorMark } from "@/components/author-mark"
import { savedAgentMark } from "@/lib/author"
import type { ObserveRequest } from "@/observe/queries"
import { savedAgentRunThreadsQuery, type SavedAgent } from "@/studio/queries"

import { clockTime } from "../message-model"
import { runLineText } from "./thread-model"

function Row({ label, value }: { label: string; value: string | null }) {
  if (value === null || value === "") return null
  return (
    <div className="grid grid-cols-[84px_minmax(0,1fr)] gap-3 py-1 text-13">
      <dt className="text-muted-foreground">{label}</dt>
      <dd className="m-0">{value}</dd>
    </div>
  )
}

export function WakeCard({
  agent,
  threadId,
  request,
}: {
  agent: SavedAgent
  threadId: string
  request: ObserveRequest | undefined
}) {
  const threads = useInfiniteQuery(savedAgentRunThreadsQuery(agent.id, "all"))
  const wake = threads.data?.pages
    .flatMap((page) => page.threads)
    .find((thread) => thread.thread_id === threadId)
  const told = [...agent.tell.users, ...agent.tell.teams].map(
    (person) => person.name
  )
  return (
    <article className="flex gap-2.5 py-2.5">
      <AuthorMark mark={savedAgentMark(agent.name)} />
      <div className="min-w-0 flex-1">
        <div className="mb-1.5 flex items-center gap-2 text-13">
          <span className="font-semibold">{agent.name}</span>
          <span className="text-muted-foreground">woke</span>
          {wake === undefined ? null : (
            <time
              dateTime={wake.at}
              className="ml-auto text-xs text-muted-foreground"
            >
              {clockTime(wake.at)}
            </time>
          )}
        </div>
        <dl className="m-0 rounded-card bg-muted px-3.5 py-2.5">
          <Row
            label="Trigger"
            value={wake?.root_kind === "wake" ? wake.text : null}
          />
          <Row label="Acts as" value={agent.owner.name} />
          <Row
            label="Run"
            value={request === undefined ? null : runLineText(request)}
          />
          <Row
            label="Tell"
            value={told.length === 0 ? null : `Told ${told.join(", ")}`}
          />
        </dl>
      </div>
    </article>
  )
}

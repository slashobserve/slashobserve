import { useState } from "react"
import { useInfiniteQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { BotIcon, MoonIcon } from "lucide-react"

import { withDayBreaks } from "@/activity/day-label"
import { DayBreakRow, useToday } from "@/activity/timeline-list"
import { loadProblemText } from "@/api/errors"
import { AuthorMark } from "@/components/author-mark"
import { LoadProblem } from "@/components/load-problem"
import { RelativeTime } from "@/components/relative-time"
import { StatusLabel, type StatusTone } from "@/components/status-label"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { personTint, type AuthorMarkModel } from "@/lib/author"
import { uniqueById } from "@/lib/unique-by-id"
import { initials } from "@/shell/initials"

import {
  savedAgentRunThreadsQuery,
  type RunThread,
  type RunThreadShow,
} from "./queries"
import { AgentQuestion } from "./agent-question"
import { Muted } from "./section"

const filters: readonly { value: RunThreadShow; label: string }[] = [
  { value: "all", label: "All" },
  { value: "findings", label: "Answers" },
  { value: "quiet", label: "Nothing to report" },
  { value: "not_woken", label: "Not woken" },
]

const emptyText: Record<RunThreadShow, string> = {
  all: "It has not run yet.",
  findings: "No run has reported an answer yet.",
  quiet: "No run has ended with nothing to report yet.",
  not_woken: "No wake has been refused.",
}

function isShow(value: unknown): value is RunThreadShow {
  return filters.some((filter) => filter.value === value)
}

type Run = NonNullable<RunThread["run"]>
type Finding = RunThread["finding"]

function status(run: Run, finding: Finding): [StatusTone, string] {
  if (finding !== null) {
    return finding.no_incident
      ? ["ok", "Nothing to report"]
      : ["warning", "Answer"]
  }
  switch (run.state) {
    case "queued":
      return ["running", "Waiting to start"]
    case "running":
      return ["running", "Running"]
    case "canceling":
      return ["running", "Stopping"]
    case "input_required":
      return ["running", "Waiting for input"]
    case "failed":
      return ["critical", "Failed"]
    case "canceled":
      return ["none", "Canceled"]
    default:
      return ["none", "Done"]
  }
}

function headline(run: Run, finding: Finding): string {
  if (finding !== null) return finding.title
  switch (run.state) {
    case "queued":
      return "Waiting for a worker to pick it up"
    case "running":
      return "Working on it"
    case "input_required":
      return "Waiting for an answer to its question"
    case "failed":
      return "The run stopped before it found an answer"
    case "canceling":
    case "canceled":
      return "Someone stopped the run"
    default:
      return "Ended without an answer"
  }
}

function personMark(name: string): AuthorMarkModel {
  return { kind: "person", text: initials(name), tint: personTint(name) }
}

function repliesText(count: number): string {
  return count === 1 ? "1 reply" : `${count} replies`
}

function AgentTile() {
  return (
    <span
      aria-hidden="true"
      className="grid size-6 flex-none place-items-center rounded-full bg-primary-container text-on-primary-container"
    >
      <BotIcon className="size-3.5" />
    </span>
  )
}

function ThreadStatus({ run, finding }: { run: Run; finding: Finding }) {
  const [tone, text] = status(run, finding)
  return <StatusLabel tone={tone}>{text}</StatusLabel>
}

type Asking = {
  chatId: string | null
  agentName: string
  mayAnswer: boolean
}

function ThreadEntry({
  thread,
  asking,
}: {
  thread: RunThread
  asking: Asking
}) {
  const woke = thread.root_kind === "wake"
  const by = thread.by ?? "Someone"
  return (
    <li className="flex gap-2.5 py-2.5">
      {woke ? <AgentTile /> : <AuthorMark mark={personMark(by)} />}
      <div className="flex min-w-0 flex-1 flex-col gap-1.5">
        <p className="flex flex-wrap items-baseline gap-x-2 text-13">
          <span className="font-semibold">{woke ? "Woke" : thread.text}</span>
          {woke ? (
            <span className="wrap-anywhere text-muted-foreground">
              {thread.text}
            </span>
          ) : null}
          <span className="text-xs text-muted-foreground">
            <RelativeTime iso={thread.at} />
          </span>
        </p>
        {thread.run === null ? null : (
          <Link
            to="/c/$requestId"
            params={{ requestId: thread.run.id }}
            className="flex flex-col gap-1 rounded-card border bg-card px-3 py-2.5 no-underline outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
          >
            <ThreadStatus run={thread.run} finding={thread.finding} />
            <span className="text-sm font-medium wrap-anywhere">
              {headline(thread.run, thread.finding)}
            </span>
            {thread.replies > 0 ? (
              <span className="text-xs text-muted-foreground">
                {repliesText(thread.replies)}
              </span>
            ) : null}
          </Link>
        )}
        {thread.question === null || thread.thread_id === null ? null : (
          <AgentQuestion
            chatId={asking.chatId}
            threadId={thread.thread_id}
            agentName={asking.agentName}
            question={thread.question}
            mayAnswer={asking.mayAnswer}
          />
        )}
      </div>
    </li>
  )
}

function NotWokenEntry({ thread }: { thread: RunThread }) {
  return (
    <li className="flex items-start gap-2 py-1.5 text-13 text-muted-foreground">
      <MoonIcon aria-hidden="true" className="mt-0.5 size-3.5 flex-none" />
      <span className="flex min-w-0 flex-1 flex-col gap-0.5">
        <span className="wrap-anywhere">Not woken: {thread.text}</span>
        {thread.reason_text === null ? null : (
          <span className="wrap-anywhere">{thread.reason_text}</span>
        )}
      </span>
      <span className="text-xs">
        <RelativeTime iso={thread.at} />
      </span>
    </li>
  )
}

function threadKey(thread: RunThread): string {
  return thread.thread_id ?? thread.firing_id ?? thread.at
}

function ThreadList({
  agentId,
  show,
  asking,
}: {
  agentId: string
  show: RunThreadShow
  asking: Asking
}) {
  const today = useToday()
  const query = useInfiniteQuery(savedAgentRunThreadsQuery(agentId, show))
  if (query.isError && query.data === undefined) {
    return (
      <LoadProblem
        title="Could not load the runs"
        detail={loadProblemText(query.error)}
        retrying={query.isFetching}
        onRetry={() => void query.refetch()}
      />
    )
  }
  if (query.data === undefined) {
    return (
      <div aria-busy="true" className="flex flex-col gap-3">
        <Skeleton className="h-16 rounded-card" />
        <Skeleton className="h-16 rounded-card" />
      </div>
    )
  }
  const entries = uniqueById(
    query.data.pages.map((page) => ({
      items: page.threads.map((thread) => ({
        ...thread,
        id: threadKey(thread),
        key: threadKey(thread),
      })),
    })),
    (page) => page.items
  )
  if (entries.length === 0) return <Muted>{emptyText[show]}</Muted>
  return (
    <div className="flex flex-col gap-2">
      <ol aria-label="Runs" className="flex flex-col">
        {withDayBreaks(entries, today).map((row) => {
          if (row.kind === "day") {
            return <DayBreakRow key={row.key} label={row.label} />
          }
          return row.entry.kind === "thread" ? (
            <ThreadEntry
              key={row.entry.key}
              thread={row.entry}
              asking={asking}
            />
          ) : (
            <NotWokenEntry key={row.entry.key} thread={row.entry} />
          )
        })}
      </ol>
      {query.hasNextPage ? (
        <Button
          variant="outline"
          size="sm"
          className="self-start"
          disabled={query.isFetchingNextPage}
          focusableWhenDisabled
          onClick={() => void query.fetchNextPage()}
        >
          {query.isFetchingNextPage ? "Loading…" : "Show more"}
        </Button>
      ) : null}
      {query.isFetchNextPageError ? (
        <LoadProblem
          title="Could not load more runs"
          detail={loadProblemText(query.error)}
          retrying={query.isFetchingNextPage}
          onRetry={() => void query.fetchNextPage()}
        />
      ) : null}
    </div>
  )
}

export function RunThreads({
  agentId,
  asking,
}: {
  agentId: string
  asking: Asking
}) {
  const [show, setShow] = useState<RunThreadShow>("all")
  return (
    <div className="flex flex-col gap-3">
      <Tabs
        value={show}
        onValueChange={(next) => {
          if (isShow(next)) setShow(next)
        }}
      >
        <TabsList aria-label="Show">
          {filters.map((filter) => (
            <TabsTrigger key={filter.value} value={filter.value}>
              {filter.label}
            </TabsTrigger>
          ))}
        </TabsList>
      </Tabs>
      <ThreadList agentId={agentId} show={show} asking={asking} />
    </div>
  )
}

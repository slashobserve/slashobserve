import { useRef, useState, type PointerEvent } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import {
  BuildingIcon,
  CrosshairIcon,
  LayoutDashboardIcon,
  MessageSquareIcon,
  SearchIcon,
  ServerIcon,
  UserIcon,
} from "lucide-react"

import { MessageReactions, ReactButton } from "@/comments/message-reactions"
import { AuthorMark } from "@/components/author-mark"
import { BylineName } from "@/components/byline-name"
import { buttonVariants } from "@/components/ui/button"
import { actingLine, markOf } from "@/lib/author"
import { chatThreadLink } from "@/lib/links"
import { cn } from "@/lib/utils"
import { observeRequestQuery } from "@/observe/queries"
import { CancelWaitingButton } from "@/observe/request-actions"
import type { components } from "@/api/schema.gen"
import { chatKeys } from "@/api/keys"

import type { ChatMessage } from "./chat-messages"
import { InlineAnswer } from "./inline-answer"
import {
  bodyParts,
  clockTime,
  durationText,
  messageKind,
  runKindWord,
} from "./message-model"
import { ThreadDigestCard } from "./thread-digest"

type ContextRef = components["schemas"]["ContextRef"]

const holdMs = 450

function ContextIcon({ kind }: { kind: ContextRef["kind"] }) {
  switch (kind) {
    case "dashboard":
      return <LayoutDashboardIcon aria-hidden="true" className="size-3" />
    case "service":
      return <CrosshairIcon aria-hidden="true" className="size-3" />
    case "datasource":
      return <ServerIcon aria-hidden="true" className="size-3" />
    case "person":
    case "agent":
      return <UserIcon aria-hidden="true" className="size-3" />
    case "saved_search":
      return <SearchIcon aria-hidden="true" className="size-3" />
    default:
      return <BuildingIcon aria-hidden="true" className="size-3" />
  }
}

function ContextToken({
  text,
  kind,
}: {
  text: string
  kind: ContextRef["kind"]
}) {
  return (
    <span className="inline-flex items-center gap-1 rounded-control bg-primary-container px-1.5 font-medium whitespace-nowrap text-on-primary-container">
      <ContextIcon kind={kind} />
      {text}
    </span>
  )
}

function MessageBodyText({ message }: { message: ChatMessage }) {
  const { parts, unplaced } = bodyParts(message.body, message.context)
  const tokens = unplaced.filter((ref) => ref.kind !== "time_range")
  return (
    <>
      <div className="text-sm leading-[1.55] wrap-anywhere whitespace-pre-wrap">
        {parts.map((part, index) =>
          part.kind === "text" ? (
            <span key={index}>{part.text}</span>
          ) : (
            <ContextToken key={index} text={part.text} kind={part.ref.kind} />
          )
        )}
      </div>
      {tokens.length === 0 ? null : (
        <ul
          aria-label="Context the message carries"
          className="mt-1 flex list-none flex-wrap gap-1.5 p-0 text-xs"
        >
          {tokens.map((ref) => (
            <li key={`${ref.kind}:${ref.id ?? ""}:${ref.parent_id ?? ""}`}>
              <ContextToken
                text={ref.name === "" ? (ref.id ?? ref.kind) : ref.name}
                kind={ref.kind}
              />
            </li>
          ))}
        </ul>
      )}
    </>
  )
}

function RunMeta({ message }: { message: ChatMessage }) {
  const run = message.run
  const request = useQuery({
    ...observeRequestQuery(run?.id ?? ""),
    enabled: run !== null,
    retry: false,
  }).data
  if (run === null) return null
  const kind = runKindWord(run.kind)
  const took =
    request === undefined
      ? null
      : durationText(request.started_at, request.finished_at)
  const text = [kind, took].filter((part) => part !== null).join(" · ")
  return text === "" ? null : (
    <span className="text-xs text-muted-foreground">{text}</span>
  )
}

function WaitingForAgent({ runId }: { runId: string }) {
  const request = useQuery({
    ...observeRequestQuery(runId),
    retry: false,
  }).data
  if (
    request === undefined ||
    request.assigned_to === null ||
    request.state !== "queued"
  ) {
    return null
  }
  return (
    <p
      role="status"
      className="mt-1.5 flex flex-wrap items-center gap-2 text-xs text-muted-foreground"
    >
      <span>
        Waiting for {request.assigned_to.name ?? "the agent"} to pick this up…
      </span>
      <CancelWaitingButton request={request} />
    </p>
  )
}

function useHold(onHold: () => void) {
  const timer = useRef<number | undefined>(undefined)
  const clear = () => window.clearTimeout(timer.current)
  return {
    onPointerDown: (event: PointerEvent) => {
      if (event.pointerType !== "touch") return
      clear()
      timer.current = window.setTimeout(onHold, holdMs)
    },
    onPointerUp: clear,
    onPointerCancel: clear,
    onPointerMove: clear,
  }
}

export function ChatMessageRow({
  chatId,
  message,
  highlighted,
  inThread = false,
}: {
  chatId: string
  message: ChatMessage
  highlighted: boolean
  inThread?: boolean
}) {
  const navigate = useNavigate()
  const [picking, setPicking] = useState(false)
  const hold = useHold(() => setPicking(true))
  const answer = messageKind(message) === "answer"
  const run = message.run
  const queryKey = chatKeys.messages(chatId)
  const toThread = () => void navigate(chatThreadLink(chatId, message.id))
  return (
    <article
      data-request={message.id}
      aria-label={`${message.actor.label}, ${clockTime(message.created_at)}`}
      {...hold}
      className={cn(
        "group/message relative -mx-3 flex gap-2.5 rounded-card px-3 py-2.5",
        (highlighted || picking) && "bg-muted"
      )}
    >
      <div
        role="toolbar"
        aria-label="Message actions"
        className={cn(
          "absolute -top-3.5 right-2 flex gap-0.5 rounded-card border bg-popover p-0.5 opacity-0 group-focus-within/message:opacity-100 group-hover/message:opacity-100 [@media(hover:none)]:opacity-100",
          picking && "opacity-100"
        )}
      >
        <ReactButton
          messageId={message.id}
          reactions={message.reactions}
          queryKey={queryKey}
          open={picking}
          onOpenChange={setPicking}
          className="size-[26px]"
        />
        {inThread ? null : (
          <Link
            {...chatThreadLink(chatId, message.id)}
            aria-label="Reply in thread"
            title="Reply in thread"
            className={cn(
              buttonVariants({ size: "icon-xs" }),
              "size-[26px] rounded-full"
            )}
          >
            <MessageSquareIcon aria-hidden="true" />
          </Link>
        )}
      </div>
      <div className="pt-px">
        <AuthorMark mark={markOf(message.actor)} />
      </div>
      <div className="min-w-0 flex-1">
        <div className="flex items-baseline gap-2">
          <BylineName
            name={message.actor.label}
            acting={actingLine(message.actor)}
            className="text-13 font-semibold"
          />
          {answer ? <RunMeta message={message} /> : null}
          <time
            dateTime={message.created_at}
            className="text-xs text-muted-foreground"
          >
            {clockTime(message.created_at)}
          </time>
        </div>
        {answer && run !== null ? (
          <InlineAnswer
            runId={run.id}
            body={message.body}
            onContinue={message.thread === null ? toThread : null}
          />
        ) : (
          <MessageBodyText message={message} />
        )}
        {message.run !== null && !answer ? (
          <WaitingForAgent runId={message.run.id} />
        ) : null}
        {message.thread === null || inThread ? null : (
          <ThreadDigestCard
            chatId={chatId}
            message={message}
            active={highlighted}
          />
        )}
        {message.reactions.length === 0 ? null : (
          <div className="mt-1.5">
            <MessageReactions
              messageId={message.id}
              reactions={message.reactions}
              queryKey={queryKey}
            />
          </div>
        )}
      </div>
    </article>
  )
}

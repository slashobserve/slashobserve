import {
  useCallback,
  useEffect,
  useImperativeHandle,
  useMemo,
  useRef,
  useState,
  type ReactNode,
  type Ref,
} from "react"
import { useRouteContext } from "@tanstack/react-router"
import { ChevronDownIcon, ChevronRightIcon } from "lucide-react"

import { withDayBreaks } from "@/activity/day-label"
import { EntryAction, EntryFrame, EntryMeta } from "@/activity/entry-frame"
import {
  DayBreakRow,
  useStickToBottom,
  useToday,
} from "@/activity/timeline-list"
import { sentence } from "@/api/errors"
import { threadKeys } from "@/api/keys"
import { AuthorStack } from "@/components/author-mark"
import { scrollParent } from "@/chat/chat-scroll"
import { ComposerDock } from "@/components/composer-dock"
import { LoadProblem } from "@/components/load-problem"
import { ScrollPane } from "@/components/scroll-pane"
import { Button } from "@/components/ui/button"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Skeleton } from "@/components/ui/skeleton"
import { threadParticipants } from "@/comments/mentions"
import { MessageReactions } from "@/comments/message-reactions"
import { MessageText } from "@/comments/message-text"
import { useThreads, type Message } from "@/comments/thread-queries"
import { useCommentAsk } from "@/conversation/comment-ask"
import { Composer } from "@/conversation/composer"
import { composerChipSelectClass } from "@/conversation/composer-parts"
import { threadPlace, ungated, type GateInput } from "@/conversation/delivery"
import {
  answerCoversBody,
  RunAnswer,
  RunLine,
  shownAnswer,
} from "@/conversation/run-answer"
import { subjectOf } from "@/conversation/send-plan"
import { SharedAskCaption } from "@/conversation/thread-answer"
import {
  participantsLabel,
  threadParticipantsOf,
} from "@/conversation/thread-participants"
import { askedAgentName, unansweredRun } from "@/conversation/thread-state"
import { useComposer } from "@/conversation/use-composer"
import { actingLine, actorText, markOf } from "@/lib/author"
import { liveRegionText } from "@/lib/live-region"
import { cn } from "@/lib/utils"

import {
  filterEntries,
  isFiltered,
  noFilter,
  type BlockRef,
  type DiscussionFilter,
} from "./discussion-filter"
import {
  discussionEntries,
  discussionModel,
  threadAllowsReply,
  quotedText,
  type DiscussionChange,
} from "./discussion-model"

type DiscussionFeedProps = {
  target: string
  emptyText: string
  changes?: {
    entries: readonly DiscussionChange[]
    onSelect: (subjectId: string) => void
  }
  blocks?: {
    items: readonly BlockRef[]
    noneLabel?: string
    anchor: string | null
    onAnchorChange: (blockId: string | null) => void
    onShow: (blockId: string) => void
  }
  view?: { filter: DiscussionFilter; onClear: () => void }
  messageActions?: (
    message: Message,
    tools: { reply: (() => void) | null }
  ) => ReactNode
  readOnlyAction?: ReactNode
  focusedThreadId?: string | undefined
  composerRef?: Ref<HTMLTextAreaElement | null>
  focus?: { wanted: boolean; onFocused: () => void }
  draft?: { value: string; onChange: (text: string) => void }
  gate?: Partial<GateInput>
  notice?: ReactNode
  runningRequestId?: string | undefined
  layout?: "pane" | "page"
}

type DiscussionProps = Omit<
  DiscussionFeedProps,
  "changes" | "blocks" | "view" | "readOnlyAction"
> & {
  className?: string
}

const noBlock = "none"

export function BlockSelect({
  id,
  label,
  noneLabel,
  optionPrefix = "",
  blocks,
  value,
  onChange,
  className,
}: {
  id?: string
  label: string
  noneLabel: string
  optionPrefix?: string
  blocks: readonly BlockRef[]
  value: string | null
  onChange: (blockId: string | null) => void
  className?: string
}) {
  const items = [
    { value: noBlock, label: noneLabel },
    ...blocks.map((block) => ({
      value: block.id,
      label: `${optionPrefix}${block.title}`,
    })),
  ]
  return (
    <Select
      items={items}
      value={value ?? noBlock}
      onValueChange={(next) => {
        if (next !== null) onChange(next === noBlock ? null : next)
      }}
    >
      <SelectTrigger id={id} size="sm" aria-label={label} className={className}>
        <SelectValue />
      </SelectTrigger>
      <SelectContent alignItemWithTrigger={false} align="start">
        {items.map((item) => (
          <SelectItem key={item.value} value={item.value}>
            {item.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

function LoadingRows() {
  return (
    <div aria-busy="true" className="flex flex-col gap-4 px-4 py-3">
      {[0, 1, 2].map((row) => (
        <div key={row} className="flex gap-2.5">
          <Skeleton className="size-6 flex-none rounded-full" />
          <div className="flex flex-1 flex-col gap-1.5">
            <Skeleton className="h-3.5 w-24" />
            <Skeleton className="h-3.5 w-full" />
          </div>
        </div>
      ))}
    </div>
  )
}

export function DiscussionFeed({
  target,
  emptyText,
  changes,
  blocks,
  view,
  messageActions,
  readOnlyAction,
  focusedThreadId,
  composerRef,
  focus,
  draft,
  gate,
  notice,
  runningRequestId,
  layout = "pane",
}: DiscussionFeedProps) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const {
    threads,
    canComment,
    isPending,
    isError,
    error,
    refetch,
    isFetching,
  } = useThreads(target)
  const [replyingTo, setReplyingTo] = useState<Message | null>(null)
  const filter = view?.filter ?? noFilter
  const today = useToday()
  const replying =
    replyingTo !== null && threadAllowsReply(threads, replyingTo.thread_id)
      ? replyingTo
      : null
  if (replyingTo !== null && replying === null && !isPending) {
    setReplyingTo(null)
  }
  const {
    messages,
    posting: { thread: posting, canWrite },
  } = useMemo(
    () => discussionModel(threads, canComment, replying),
    [threads, canComment, replying]
  )
  const people = useMemo(
    () => threadParticipants(messages.map((message) => message.actor)),
    [messages]
  )
  const panelOfThread = useMemo(
    () =>
      new Map(
        threads.map(({ thread }) => [thread.id, thread.panel_id] as const)
      ),
    [threads]
  )
  const entries = useMemo(
    () =>
      filterEntries(
        discussionEntries(messages, changes?.entries ?? []),
        filter,
        (message) =>
          message.block_id ?? panelOfThread.get(message.thread_id) ?? null
      ),
    [messages, changes, filter, panelOfThread]
  )
  const [resolvedShown, setResolvedShown] = useState(false)
  const foldedThreads = useMemo(
    () =>
      new Set(
        threads
          .filter(
            (entry) =>
              entry.thread.status === "resolved" &&
              entry.thread.id !== focusedThreadId
          )
          .map((entry) => entry.thread.id)
      ),
    [threads, focusedThreadId]
  )
  const shown = useMemo(
    () =>
      resolvedShown
        ? entries
        : entries.filter(
            (entry) =>
              entry.kind !== "message" ||
              !foldedThreads.has(entry.message.thread_id)
          ),
    [entries, resolvedShown, foldedThreads]
  )
  const anchor =
    blocks?.items.find((block) => block.id === blocks.anchor)?.id ?? null
  const stickRef = useStickToBottom(
    `${shown.length}:${shown.at(-1)?.key ?? ""}`
  )
  const stickPageRef = useCallback(
    (node: HTMLElement | null) =>
      stickRef(node === null ? null : scrollParent(node)),
    [stickRef]
  )

  const seen = useRef<Set<string> | null>(null)
  const [announcement, setAnnouncement] = useState({ text: "", count: 0 })
  useEffect(() => {
    if (isPending || isError) return
    if (seen.current === null) {
      seen.current = new Set(messages.map((message) => message.id))
      return
    }
    const known = seen.current
    const fresh = messages.filter((message) => !known.has(message.id))
    for (const message of fresh) known.add(message.id)
    const others = fresh.filter((message) => message.actor.id !== principal.id)
    if (others.length === 0) return
    setAnnouncement((previous) => ({
      text: others
        .map((message) => `New message from ${actorText(message.actor)}`)
        .join(". "),
      count: previous.count + 1,
    }))
  }, [isPending, isError, messages, principal.id])

  const subject = subjectOf(target)
  const opensOnPanel =
    replying === null && subject?.kind === "dashboard" && anchor !== null
  const gateInput = { ...ungated, ...gate, canComment: canWrite }
  const ask = useCommentAsk(
    subject,
    gateInput,
    opensOnPanel || posting === undefined
      ? null
      : { agent: posting.thread.agent, agentOff: posting.thread.agent_off }
  )
  const model = useComposer({
    ask,
    subject,
    place: opensOnPanel
      ? threadPlace(null)
      : threadPlace(posting?.thread.id ?? null, posting?.thread),
    target:
      anchor === null
        ? undefined
        : subject?.kind === "dashboard"
          ? opensOnPanel
            ? { panelId: anchor }
            : undefined
          : { blockId: anchor },
    gate: gateInput,
    people,
    replyToId: replying?.id,
    ...(draft === undefined ? {} : { draft }),
    runningRequestId,
    onSent: () => setReplyingTo(null),
  })
  const { field } = model
  useImperativeHandle<HTMLTextAreaElement | null, HTMLTextAreaElement | null>(
    composerRef,
    () => field.current
  )

  let disabledReason: string | null = null
  if (isPending) disabledReason = "Loading the discussion"
  else if (isError) disabledReason = "The discussion is not loaded"
  else if (!canWrite) {
    disabledReason =
      "You can read this discussion. People who can comment write here."
  }

  const focusWanted = focus?.wanted === true
  const onFocused = focus?.onFocused
  useEffect(() => {
    const element = field.current
    if (!focusWanted || disabledReason !== null || element === null) return
    element.focus()
    element.setSelectionRange(element.value.length, element.value.length)
    onFocused?.()
  }, [focusWanted, disabledReason, onFocused, field])

  let body: ReactNode
  if (isPending) {
    body = <LoadingRows />
  } else if (isError) {
    body = (
      <div className="px-4 py-3">
        <LoadProblem
          title="Could not load the discussion"
          detail={sentence(error instanceof Error ? error.message : "")}
          retrying={isFetching}
          onRetry={() => void refetch()}
        />
      </div>
    )
  } else if (entries.length === 0) {
    body = !isFiltered(filter) ? (
      <p className="px-4 py-3 text-13 text-muted-foreground">{emptyText}</p>
    ) : (
      <div className="px-4 py-8 text-center text-13 text-muted-foreground">
        <p>No entries match these filters.</p>
        <Button
          type="button"
          variant="outline"
          size="sm"
          className="mt-3"
          onClick={view?.onClear}
        >
          Clear filters
        </Button>
      </div>
    )
  } else {
    body = (
      <>
        {shown.length === 0 ? (
          <p className="px-4 py-3 text-13 text-muted-foreground">
            Every thread here is resolved.
          </p>
        ) : null}
        <ol aria-label="Discussion" className="flex flex-col px-4 pt-1 pb-4">
          {withDayBreaks(shown, today).map((row) => {
            if (row.kind === "day") {
              return <DayBreakRow key={row.key} label={row.label} />
            }
            const { entry } = row
            if (entry.kind === "message") {
              const { message } = entry
              const actions = messageActions?.(message, {
                reply: threadAllowsReply(threads, message.thread_id)
                  ? () => setReplyingTo(message)
                  : null,
              })
              const answerThread = threads.find(
                (item) => item.thread.id === message.thread_id
              )?.thread
              const answer = shownAnswer(message, answerThread)
              const waitingOn = unansweredRun(message, messages)
              const blockId =
                message.block_id ??
                (message.is_root ? (answerThread?.panel_id ?? null) : null)
              const block =
                blockId === null
                  ? undefined
                  : blocks?.items.find((item) => item.id === blockId)
              return (
                <EntryFrame
                  key={entry.key}
                  avatar={markOf(message.actor)}
                  who={message.actor.label}
                  acting={actingLine(message.actor)}
                  verb={entry.verb}
                  at={message.created_at}
                  edited={message.edited_at !== null}
                  focused={
                    focusedThreadId !== undefined &&
                    message.is_root &&
                    message.thread_id === focusedThreadId
                  }
                >
                  {message.reply_to === null ? null : (
                    <p className="border-l-2 pl-2 text-13 wrap-anywhere text-muted-foreground">
                      {quotedText(message.reply_to.excerpt)}
                    </p>
                  )}
                  <SharedAskCaption run={message.run ?? null} />
                  <MessageText
                    message={message}
                    people={people}
                    target={target}
                    queryKey={threadKeys.list(target)}
                    root={message.is_root}
                    bodyHidden={answerCoversBody(message, answer)}
                  />
                  {answer === null || answerThread === undefined ? null : (
                    <RunAnswer
                      answer={answer}
                      target={target}
                      thread={answerThread}
                      gate={{ kind: "allowed" }}
                      builtinRunId={message.actor.run_id ?? null}
                      actions={actions}
                    />
                  )}
                  {waitingOn === null ? null : (
                    <RunLine
                      run={waitingOn}
                      agentName={askedAgentName(message, waitingOn)}
                    />
                  )}
                  <MessageReactions
                    messageId={message.id}
                    reactions={message.reactions}
                    queryKey={threadKeys.list(target)}
                  />
                  {block === undefined ? null : (
                    <EntryMeta>
                      <span>On {block.title}</span>
                      <EntryAction
                        icon={null}
                        aria-label={`Show ${block.title}`}
                        onClick={() => blocks?.onShow(block.id)}
                      >
                        Show
                      </EntryAction>
                    </EntryMeta>
                  )}
                  {actions &&
                  (answer === null || answerThread === undefined) ? (
                    <span className="flex flex-wrap items-center gap-0.5">
                      {actions}
                    </span>
                  ) : null}
                </EntryFrame>
              )
            }
            const { change } = entry
            const { subject } = change
            return (
              <EntryFrame
                key={entry.key}
                avatar={markOf(change.actor)}
                who={change.actor.label}
                acting={actingLine(change.actor)}
                verb={change.verb}
                at={change.at}
                panel={
                  subject === null
                    ? undefined
                    : {
                        title: subject.title,
                        onSelect: () => changes?.onSelect(subject.id),
                      }
                }
              >
                {change.detail === null ? null : (
                  <EntryMeta>{change.detail}</EntryMeta>
                )}
              </EntryFrame>
            )
          })}
        </ol>
        {foldedThreads.size === 0 ? null : (
          <div className="px-4 pb-4">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              aria-expanded={resolvedShown}
              onClick={() => setResolvedShown(!resolvedShown)}
            >
              {resolvedShown ? (
                <ChevronDownIcon aria-hidden="true" />
              ) : (
                <ChevronRightIcon aria-hidden="true" />
              )}
              {foldedThreads.size === 1
                ? "1 resolved thread"
                : `${foldedThreads.size} resolved threads`}
            </Button>
          </div>
        )}
      </>
    )
  }

  const fieldLabel = replying === null ? "Write a comment" : "Reply in this thread"
  const anchored =
    replying === null
      ? blocks?.items.find((block) => block.id === anchor)
      : undefined
  const composer = (
    <>
      {isPending ||
      isError ||
      canWrite ||
      readOnlyAction === undefined ? null : (
        <div className="flex flex-col pb-2">{readOnlyAction}</div>
      )}
      <Composer
        model={model}
        size="comment"
        label={fieldLabel}
        placeholder={fieldLabel}
        context={anchored?.title}
        notice={notice}
        contextChips={
          replying === null
            ? []
            : [
                {
                  id: "replying",
                  label: `Replying to ${actorText(replying.actor)}`,
                  removeLabel: "Stop replying",
                  onRemove: () => {
                    setReplyingTo(null)
                    model.field.current?.focus()
                  },
                },
              ]
        }
        chips={
          blocks === undefined ||
          (replying !== null && subject?.kind === "dashboard") ? undefined : (
            <BlockSelect
              label="Write on"
              noneLabel={blocks.noneLabel ?? "On the whole page"}
              optionPrefix="On "
              blocks={blocks.items}
              value={anchor}
              onChange={blocks.onAnchorChange}
              className={cn("max-w-full min-w-0", composerChipSelectClass)}
            />
          )
        }
        disabledReason={disabledReason}
        runShown={(runId) =>
          entries.some(
            (entry) =>
              entry.kind === "message" &&
              unansweredRun(entry.message, messages)?.id === runId
          )
        }
      />
    </>
  )
  const status = (
    <p role="status" className="sr-only">
      {liveRegionText(announcement.text, announcement.count)}
    </p>
  )

  if (layout === "page") {
    return (
      <div className="flex min-h-full flex-1 flex-col items-center">
        <div ref={stickPageRef} className="w-full max-w-[820px] flex-1">
          <div className="-mx-4">{body}</div>
        </div>
        <ComposerDock>{composer}</ComposerDock>
        {status}
      </div>
    )
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <ScrollPane ref={stickRef} className="flex-1">
        {body}
      </ScrollPane>
      <div className="border-t px-4 pt-3 pb-4">{composer}</div>
      {status}
    </div>
  )
}

function DiscussionParticipants({ target }: { target: string }) {
  const { threads } = useThreads(target)
  const participants = useMemo(
    () =>
      threadParticipantsOf(
        threads.flatMap((entry) =>
          entry.messages.map((message) => message.actor)
        )
      ),
    [threads]
  )
  if (participants.length === 0) return null
  return (
    <AuthorStack marks={participants} label={participantsLabel(participants)} />
  )
}

export function Discussion({ className, ...feed }: DiscussionProps) {
  return (
    <aside
      aria-label="Discussion"
      className={cn(
        "flex min-h-0 flex-col rounded-card border border-border bg-card",
        className
      )}
    >
      <header className="flex items-center justify-between gap-2 border-b border-border px-4 py-2.5">
        <h2 className="text-13 font-semibold">Discussion</h2>
        <DiscussionParticipants target={feed.target} />
      </header>
      <DiscussionFeed {...feed} />
    </aside>
  )
}

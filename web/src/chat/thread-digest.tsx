import { useQuery } from "@tanstack/react-query"
import {
  ChevronRightIcon,
  CircleCheckIcon,
  CircleXIcon,
  GitBranchIcon,
  MessageSquareIcon,
} from "lucide-react"
import { toast } from "sonner"

import { AuthorMark } from "@/components/author-mark"
import { Button } from "@/components/ui/button"
import { applyHint, applyLabel } from "@/bench/proposal-model"
import { markOfParticipant } from "@/lib/author"
import { cn } from "@/lib/utils"
import { observeRequestQuery } from "@/observe/queries"
import { mergeProblems } from "@/proposals/merge-problem"
import { proposalQuery, useMergeProposal } from "@/proposals/queries"
import { problemText } from "@/api/errors"
import { useNow } from "@/components/relative-time"

import type { ChatMessage } from "./chat-messages"
import { MessageThreadLink } from "./message-thread-link"
import {
  digestMood,
  digestTitle,
  durationText,
  outcomeWord,
  repliesText,
  runKindWord,
  stepLine,
  type DigestMood,
} from "./message-model"

function MoodMark({ mood }: { mood: DigestMood }) {
  switch (mood) {
    case "working":
      return (
        <span
          aria-hidden="true"
          className="size-2 flex-none rounded-full bg-primary motion-safe:animate-pulse"
        />
      )
    case "done":
      return (
        <CircleCheckIcon
          aria-hidden="true"
          className="size-[15px] flex-none text-status-ok"
        />
      )
    case "proposal":
      return (
        <GitBranchIcon
          aria-hidden="true"
          className="size-[15px] flex-none text-primary"
        />
      )
    case "failed":
      return (
        <CircleXIcon
          aria-hidden="true"
          className="size-[15px] flex-none text-status-critical"
        />
      )
    case "idle":
      return (
        <MessageSquareIcon
          aria-hidden="true"
          className="size-[15px] flex-none text-muted-foreground"
        />
      )
  }
}

function ApplyProposal({ proposalId }: { proposalId: string }) {
  const proposal = useQuery(proposalQuery(proposalId)).data
  const merge = useMergeProposal(proposalId)
  if (proposal === undefined) return null
  const label = applyLabel(proposal)
  const canApply =
    proposal.state === "open" &&
    proposal.allowed_actions.includes("merge") &&
    applyHint(proposal) === null
  if (!canApply) return <span>{label}</span>
  return (
    <Button
      type="button"
      variant="ghost"
      size="xs"
      className="relative z-10 -ml-2"
      disabled={merge.isPending}
      onClick={() =>
        merge.mutate(
          { revision: proposal.revision, choices: [] },
          {
            onSuccess: (merged) =>
              toast.success(
                merged.merged_version === null
                  ? "Applied; the dashboard already had this change"
                  : `Applied as version ${merged.merged_version}`
              ),
            onError: (error) => toast.error(problemText(error, mergeProblems)),
          }
        )
      }
    >
      {label}
    </Button>
  )
}

export function ThreadDigestCard({
  chatId,
  message,
  active,
  savedAgentId,
}: {
  chatId: string
  message: ChatMessage
  active: boolean
  savedAgentId?: string | undefined
}) {
  const now = useNow()
  const thread = message.thread
  const runId = thread?.digest?.run?.id ?? message.run?.id ?? ""
  const request = useQuery({
    ...observeRequestQuery(runId),
    enabled: runId !== "",
    retry: false,
  }).data
  if (thread === null) return null
  const digest = thread.digest
  const mood = digestMood(digest)
  const title = digestTitle(message)
  const kind = runKindWord(message.run?.kind ?? request?.kind)
  const outcome = outcomeWord(digest)
  const took =
    request === undefined
      ? null
      : durationText(request.started_at, request.finished_at)
  const live =
    mood === "working" && request !== undefined
      ? stepLine(request.steps.length, request.usage?.call_limit)
      : null
  const head = [
    kind,
    live ?? outcome,
    thread.resolved_at === null ? null : "Resolved",
    took,
  ].filter((part) => part !== null)
  const proposalId = mood === "proposal" ? (request?.proposal_id ?? null) : null
  const participants = digest?.participants ?? []
  return (
    <div
      className={cn(
        "group/digest relative mt-2 flex flex-col gap-1 rounded-card border bg-card px-3 py-2.5 hover:bg-muted",
        active && "border-primary"
      )}
    >
      <span className="flex items-center gap-2">
        <MoodMark mood={mood} />
        <span className="text-xs font-medium text-muted-foreground">
          {head.join(" · ")}
        </span>
        <ChevronRightIcon
          aria-hidden="true"
          className="ml-auto size-3.5 text-muted-foreground"
        />
      </span>
      <MessageThreadLink
        chatId={chatId}
        messageId={message.id}
        savedAgentId={savedAgentId}
        aria-label={`Open thread: ${title}`}
        className="rounded-card text-sm leading-[1.4] font-medium outline-none after:absolute after:inset-0 after:rounded-card focus-visible:after:ring-2 focus-visible:after:ring-ring"
      >
        {title}
      </MessageThreadLink>
      <span className="flex items-center gap-2 text-xs text-muted-foreground">
        {participants.length === 0 ? null : (
          <span aria-hidden="true" className="inline-flex pl-1">
            {participants.map((participant) => (
              <AuthorMark
                key={`${participant.kind}:${participant.id ?? participant.name}`}
                mark={markOfParticipant(participant)}
                size={20}
                className="-ml-1"
              />
            ))}
          </span>
        )}
        {proposalId === null ? null : <ApplyProposal proposalId={proposalId} />}
        <span>
          {proposalId === null ? "" : "· "}
          {repliesText(thread.replies, thread.last_reply_at, now)}
        </span>
        {participants.length === 0 ? null : (
          <span className="sr-only">
            {participants.map((participant) => participant.name).join(", ")}
          </span>
        )}
      </span>
    </div>
  )
}

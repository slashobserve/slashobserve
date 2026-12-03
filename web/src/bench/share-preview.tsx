import { useContext, useEffect, useId, useState, type ReactNode } from "react"
import { queryOptions, useQuery } from "@tanstack/react-query"
import { useRouteContext } from "@tanstack/react-router"
import { FlagIcon, LockIcon, SearchIcon, ShareIcon } from "lucide-react"
import { toast } from "sonner"

import { api } from "@/api/client"
import { problemText, unwrap } from "@/api/errors"
import { sharePreviewKeys, type ShareTo } from "@/api/keys"
import type { components } from "@/api/schema.gen"
import { AuthorMark } from "@/components/author-mark"
import { StatusLabel } from "@/components/status-label"
import { Button } from "@/components/ui/button"
import { Textarea } from "@/components/ui/textarea"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { useHistoryPanel } from "@/chat/history-store"
import { markOfAuthor } from "@/lib/author"
import { agentZone } from "@/lib/time"
import {
  sharePreviewQuery,
  useShareAnswer,
  type ObserveRequest,
  type ShareInput,
} from "@/observe/queries"
import { PanelHostContext, SidePanel } from "@/shell/side-panel"

import { datasourceNames } from "./claims-model"
import { useRailStore } from "./rail-store"
import { windowClock } from "./scope"
import {
  notSharedItems,
  previewSummary,
  refusedTargetsText,
  restrictedText,
  shareNote,
  shareNoteLimit,
  shareTargetChoices,
  shareTargetText,
  type SharePick,
} from "./share-model"

export type { SharePick } from "./share-model"

type SharePreview = components["schemas"]["SharePreview"]

const shareTargetLimit = 50

function shareTargetsQuery(requestId: string) {
  return queryOptions({
    queryKey: sharePreviewKeys.targets(requestId),
    queryFn: ({ signal }) =>
      api
        .GET("/observe/{id}/share-targets", {
          params: {
            path: { id: requestId },
            query: { state: "open", limit: shareTargetLimit },
          },
          signal,
        })
        .then(unwrap),
    staleTime: 0,
    gcTime: 0,
    retry: false,
  })
}

const shareProblems = {
  codes: {
    already_shared: "This answer is already shared.",
    not_shareable: "This answer cannot be shared.",
    no_answer: "This run has no answer to share.",
    restricted_answer:
      "This answer read a datasource only Admins can query, so it stays here.",
    restricted_content:
      "This answer read a datasource only Admins can query, so it stays here.",
    invalid_thread: "That thread cannot take this answer.",
  },
  fallback: "The answer could not be shared.",
}

function Section({
  title,
  labelId,
  children,
}: {
  title: string
  labelId?: string
  children: ReactNode
}) {
  return (
    <div className="flex flex-col gap-2">
      <h3 id={labelId} className="text-[13px] font-medium">
        {title}
      </h3>
      {children}
    </div>
  )
}

function ObservationChoice({
  requestId,
  value,
  onChange,
}: {
  requestId: string
  value: string | null
  onChange: (id: string) => void
}) {
  const labelId = useId()
  const list = useQuery(shareTargetsQuery(requestId))
  if (list.data === undefined) {
    return (
      <Section title="Share into">
        <p className="text-muted-foreground">
          {list.isError
            ? problemText(list.error, { codes: shareProblems.codes })
            : "Loading the observations you can share into..."}
        </p>
      </Section>
    )
  }
  const choices = shareTargetChoices(list.data)
  const refused = refusedTargetsText(list.data)
  if (choices.length === 0) {
    return (
      <Section title="Share into">
        <p className="text-muted-foreground">
          There is no open observation you can comment in. Create one from the
          answer first.
        </p>
      </Section>
    )
  }
  return (
    <Section title="Share into" labelId={labelId}>
      <Select
        value={value}
        onValueChange={(next) => {
          if (typeof next === "string") onChange(next)
        }}
        items={choices}
      >
        <SelectTrigger aria-labelledby={labelId} className="w-full">
          <FlagIcon aria-hidden="true" className="text-muted-foreground" />
          <SelectValue
            className="flex-1 text-left"
            placeholder="Choose an observation"
          />
        </SelectTrigger>
        <SelectContent>
          {choices.map((choice) => (
            <SelectItem
              key={choice.value}
              value={choice.value}
              disabled={choice.disabled}
            >
              {choice.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {refused === null ? null : (
        <p className="text-xs text-muted-foreground">{refused}</p>
      )}
    </Section>
  )
}

function Sharer() {
  const context = useRouteContext({ strict: false })
  const principal = "principal" in context ? context.principal : undefined
  if (principal === undefined) return null
  return (
    <p className="flex items-center gap-1.5 text-xs text-muted-foreground">
      <AuthorMark mark={markOfAuthor(principal)} size={20} />
      Shared by {principal.name} · answered by Observe Agent
    </p>
  )
}

function PreviewBody({ data }: { data: SharePreview }) {
  const names = datasourceNames({
    checked_datasources: data.shared.checked_datasources,
    not_checked: data.shared.not_checked,
  })
  const notShared = notSharedItems(data, names)
  const restricted =
    data.restricted?.refused === true ? restrictedText(data.restricted) : null
  const window = windowClock({
    from: data.from,
    to: data.to,
    timeZone: agentZone(undefined),
    asOf: data.as_of,
  })
  return (
    <>
      <Section title="What people there will see">
        <div className="flex flex-col gap-2 rounded-control bg-muted/60 p-3">
          <p className="flex flex-wrap items-center gap-2 text-xs">
            <span className="inline-flex h-[22px] items-center gap-1 rounded-chip bg-muted px-1.5 text-muted-foreground">
              <SearchIcon aria-hidden="true" className="size-3" />
              Ask
            </span>
            <span className="font-mono text-muted-foreground">{window}</span>
          </p>
          <p className="font-medium wrap-anywhere">{data.question}</p>
          <p className="wrap-anywhere">{data.shared.lead}</p>
          <p className="text-xs text-muted-foreground">
            {previewSummary(data.shared, names)}
          </p>
          <Sharer />
        </div>
      </Section>
      {notShared.length === 0 ? null : (
        <Section title="Not shared">
          <ul className="flex flex-col gap-1.5 text-muted-foreground">
            {notShared.map((item) => (
              <li key={item} className="flex items-start gap-2">
                <LockIcon
                  aria-hidden="true"
                  className="mt-0.5 size-3.5 flex-none"
                />
                <span>{item}</span>
              </li>
            ))}
          </ul>
        </Section>
      )}
      {restricted === null ? null : (
        <StatusLabel tone="critical">
          <span>{restricted}</span>
        </StatusLabel>
      )}
    </>
  )
}

function Preview({ requestId, to }: { requestId: string; to: ShareTo }) {
  const preview = useQuery(sharePreviewQuery(requestId, to))
  if (preview.data === undefined) {
    return (
      <p className="text-muted-foreground">
        {preview.isError
          ? problemText(preview.error, shareProblems)
          : "Loading what people will see..."}
      </p>
    )
  }
  return <PreviewBody data={preview.data} />
}

function useRefused(requestId: string, to: ShareTo | null): boolean | null {
  const preview = useQuery({
    ...sharePreviewQuery(requestId, to ?? {}),
    enabled: to !== null,
  })
  if (to === null || preview.data === undefined) return null
  return preview.data.restricted?.refused === true
}

function useHoldRail(held: boolean) {
  const hold = useRailStore((state) => state.hold)
  const release = useRailStore((state) => state.release)
  useEffect(() => {
    if (!held) return
    hold()
    return release
  }, [held, hold, release])
}

export function SharePreviewCard({
  requestId,
  pick,
  sharing,
  problem,
  onShare,
  onCancel,
}: {
  requestId: ObserveRequest["id"]
  pick: SharePick
  sharing: boolean
  problem: unknown
  onShare: (share: ShareInput) => void
  onCancel: () => void
}) {
  const host = useContext(PanelHostContext)
  const noteId = useId()
  const [note, setNote] = useState("")
  const historyOpen = useHistoryPanel((state) => state.open)
  const [observationId, setObservationId] = useState<string | null>(null)
  const to: ShareTo | null =
    "observation" in pick
      ? observationId === null
        ? null
        : { observationId }
      : pick
  const refused = useRefused(requestId, to)
  useHoldRail(host !== null)

  const body = (
    <>
      {"observation" in pick ? (
        <ObservationChoice
          requestId={requestId}
          value={observationId}
          onChange={setObservationId}
        />
      ) : null}
      {to === null ? null : (
        <>
          {"observation" in pick ? null : (
            <TargetLine requestId={requestId} to={to} />
          )}
          <Preview requestId={requestId} to={to} />
        </>
      )}
      <div className="flex flex-col gap-2">
        <label htmlFor={noteId} className="text-[13px] font-medium">
          Note (optional)
        </label>
        <Textarea
          id={noteId}
          value={note}
          rows={3}
          maxLength={shareNoteLimit}
          placeholder="Add a line for the thread"
          autoComplete="off"
          onChange={(event) => setNote(event.target.value)}
          className="min-h-[72px] resize-none"
        />
      </div>
      {problem === null || problem === undefined ? null : (
        <p role="alert" className="text-xs text-destructive">
          {problemText(problem, shareProblems)}
        </p>
      )}
    </>
  )
  const footer = (
    <>
      <Button variant="outline" size="sm" onClick={onCancel}>
        Cancel
      </Button>
      <Button
        size="sm"
        disabled={to === null || refused !== false || sharing}
        focusableWhenDisabled
        aria-busy={sharing || undefined}
        onClick={() => {
          if (to !== null) onShare({ ...to, ...shareNote(note) })
        }}
      >
        <ShareIcon aria-hidden="true" />
        Share answer
      </Button>
    </>
  )

  if (host === null) {
    return (
      <section
        aria-label="Share this answer"
        className="flex flex-col gap-3 rounded-card border px-3.5 py-3 text-[13px]"
      >
        <h3 className="font-medium">Share this answer</h3>
        {body}
        <div className="flex flex-wrap justify-end gap-2">{footer}</div>
      </section>
    )
  }
  return (
    <SidePanel
      title="Share this answer"
      panelKey="share-answer"
      hidden={historyOpen}
      onClose={onCancel}
      footer={footer}
    >
      <div className="flex flex-col gap-5 text-[13px]">{body}</div>
    </SidePanel>
  )
}

function TargetLine({ requestId, to }: { requestId: string; to: ShareTo }) {
  const preview = useQuery(sharePreviewQuery(requestId, to))
  if (preview.data === undefined) return null
  const text = shareTargetText(preview.data.target)
  return (
    <Section title="Share into">
      <p className="flex items-center gap-2 rounded-control border px-3 py-1.5">
        <FlagIcon
          aria-hidden="true"
          className="size-4 flex-none text-muted-foreground"
        />
        {text.charAt(0).toUpperCase() + text.slice(1)}
      </p>
    </Section>
  )
}

export function HeaderSharePanel({
  requestId,
  pick,
  target,
  onClose,
}: {
  requestId: string
  pick: SharePick
  target: string | null
  onClose: () => void
}) {
  const share = useShareAnswer(requestId, target ?? "")
  return (
    <SharePreviewCard
      requestId={requestId}
      pick={pick}
      sharing={share.isPending}
      problem={share.error}
      onCancel={onClose}
      onShare={(to) =>
        share.mutate(to, {
          onSuccess: (result) => {
            onClose()
            toast.success(
              result.replayed
                ? "This answer is already shared in its thread"
                : to.threadId === undefined && to.observationId === undefined
                  ? "Everyone here can see this answer now"
                  : "Shared to the thread"
            )
          },
        })
      }
    />
  )
}

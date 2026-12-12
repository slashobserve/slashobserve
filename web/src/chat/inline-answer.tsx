import { lazy, Suspense, useId, useMemo, useState } from "react"
import { Link, useNavigate, useRouteContext } from "@tanstack/react-router"
import { CheckIcon, MessageSquareIcon, XIcon } from "lucide-react"
import { toast } from "sonner"

import { EvidencePanel } from "@/answers/evidence-panel"
import { evidencePanels, type Answer } from "@/answers/queries"
import { evidenceItems, type EvidenceItem } from "@/bench/claims-model"
import { useRailRoute } from "@/bench/evidence-context"
import { citeButtonClass } from "@/components/cite-chip"
import { Button } from "@/components/ui/button"
import {
  coverageLineText,
  evidenceNumeral,
} from "@/conversation/thread-answer-model"
import { observationLink } from "@/lib/links"
import { cn } from "@/lib/utils"
import {
  useObserveRequest,
  useSaveAnswer,
  type ObserveRequest,
} from "@/observe/queries"
import { windowText } from "@/bench/run-record"

import { isWorking } from "./chat-messages"
import { stepLine } from "./message-model"

const AnswerMarkdown = lazy(() =>
  import("@/answers/answer-markdown").then((module) => ({
    default: module.AnswerMarkdown,
  }))
)

const evidenceHeight = 180

function CiteChip({
  item,
  picked,
  onPick,
}: {
  item: EvidenceItem | undefined
  picked: boolean
  onPick: () => void
}) {
  const numeral = evidenceNumeral(item?.label ?? "")
  return (
    <button
      type="button"
      aria-pressed={picked}
      aria-label={
        item === undefined
          ? `Evidence ${numeral}`
          : `Evidence ${numeral}: ${item.title}`
      }
      onClick={onPick}
      className={cn(citeButtonClass, "mx-0.5 align-[1px]")}
    >
      {numeral}
    </button>
  )
}

function AnswerText({
  finding,
  items,
  picked,
  onPick,
}: {
  finding: Answer
  items: readonly EvidenceItem[]
  picked: string | null
  onPick: (id: string) => void
}) {
  const claims = finding.claims ?? []
  if (claims.length === 0) {
    return (
      <div className="text-sm leading-[1.6]">
        <Suspense
          fallback={<p className="whitespace-pre-wrap">{finding.markdown}</p>}
        >
          <AnswerMarkdown markdown={finding.markdown} agent />
        </Suspense>
      </div>
    )
  }
  return (
    <p className="text-sm leading-[1.6] wrap-anywhere">
      {claims.map((claim, index) => (
        <span key={index}>
          {index === 0 ? "" : " "}
          {claim.text}
          {claim.inferred
            ? null
            : claim.evidence.map((id) => (
                <CiteChip
                  key={id}
                  item={items.find((entry) => entry.id === id)}
                  picked={picked === id}
                  onPick={() => onPick(id)}
                />
              ))}
        </span>
      ))}
    </p>
  )
}

function Coverage({
  finding,
  request,
}: {
  finding: Answer
  request: ObserveRequest
}) {
  const line = coverageLineText(
    finding,
    windowText({
      from: finding.from,
      to: finding.to,
      as_of: finding.as_of,
      scope: request.scope ?? null,
    })
  )
  const checked = (finding.checked ?? []).length > 0
  const notChecked = (finding.not_checked ?? []).length > 0
  if (line === null) return null
  return (
    <p className="flex flex-wrap items-center gap-x-3.5 gap-y-1 text-xs text-muted-foreground">
      {checked ? (
        <CheckIcon aria-hidden="true" className="size-3 text-status-ok" />
      ) : null}
      {notChecked && !checked ? (
        <XIcon aria-hidden="true" className="size-3" />
      ) : null}
      <span>{line}</span>
    </p>
  )
}

function SaveAsObservation({ requestId }: { requestId: string }) {
  const navigate = useNavigate()
  const save = useSaveAnswer(requestId)
  const busy = save.isPending || save.isSuccess
  return (
    <Button
      type="button"
      variant="ghost"
      size="sm"
      disabled={busy}
      aria-busy={busy}
      onClick={() =>
        save.mutate(undefined, {
          onSuccess: (saved) =>
            void navigate(observationLink(saved.observation_id)),
          onError: () => toast.error("The observation could not be saved"),
        })
      }
    >
      Save as observation
    </Button>
  )
}

export function InlineAnswer({
  runId,
  body,
  onContinue,
}: {
  runId: string
  body: string
  onContinue: (() => void) | null
}) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const request = useObserveRequest(runId).data
  const [shown, setShown] = useState<string | null>(null)
  const evidenceId = useId()
  const rail = useRailRoute()
  const finding = request?.finding ?? null
  const panels = useMemo(
    () => (finding === null ? [] : evidencePanels(finding)),
    [finding]
  )
  const items = useMemo(
    () => (finding === null ? [] : evidenceItems(finding)),
    [finding]
  )

  if (request === undefined) {
    return <p className="text-sm leading-[1.55] whitespace-pre-wrap">{body}</p>
  }
  if (isWorking(request.state)) {
    return (
      <p
        role="status"
        className="flex items-center gap-2 text-sm text-muted-foreground"
      >
        <span
          aria-hidden="true"
          className="size-2 rounded-full bg-primary motion-safe:animate-pulse"
        />
        Working, {stepLine(request.steps.length, request.usage?.call_limit)}
      </p>
    )
  }
  if (finding === null) {
    return (
      <p className="text-sm leading-[1.55] wrap-anywhere whitespace-pre-wrap">
        {request.error ?? body}
      </p>
    )
  }
  const visible = panels.flatMap((panel, index) =>
    items[index]?.id === shown ? [{ panel, item: items[index] }] : []
  )
  const pick = (id: string) => {
    if (rail !== null) rail.pick(request.id, id)
    else setShown(shown === id ? null : id)
  }
  const own = request.requested_by.id === principal.id
  const saves = own && finding.observation_id === null && !request.read_only
  return (
    <div className="mt-1 flex flex-col gap-2">
      <AnswerText
        finding={finding}
        items={items}
        picked={shown}
        onPick={pick}
      />
      {items.length === 0 ? null : (
        <div className="flex flex-wrap gap-1.5">
          {items.map((item) => (
            <button
              key={item.id}
              type="button"
              aria-pressed={shown === item.id}
              aria-controls={evidenceId}
              onClick={() => pick(item.id)}
              className="inline-flex h-[26px] items-center gap-1.5 rounded-control bg-muted px-2 text-xs outline-none hover:bg-accent focus-visible:ring-2 focus-visible:ring-ring aria-pressed:bg-primary-container"
            >
              <span className="font-mono font-semibold text-on-primary-container">
                {evidenceNumeral(item.label)}
              </span>
              {item.title}
            </button>
          ))}
        </div>
      )}
      {visible.length === 0 ? null : (
        <div id={evidenceId} className="flex flex-col gap-2">
          {visible.map(({ panel, item }) => (
            <EvidencePanel
              key={panel.id}
              answerId={finding.id}
              panel={panel}
              from={item.from}
              to={item.to}
              height={evidenceHeight}
            />
          ))}
        </div>
      )}
      <Coverage finding={finding} request={request} />
      <div className="-ml-1.5 flex flex-wrap items-center gap-1.5">
        {onContinue === null ? null : (
          <Button
            type="button"
            variant="outline"
            size="sm"
            onClick={onContinue}
          >
            <MessageSquareIcon aria-hidden="true" />
            Continue in a thread
          </Button>
        )}
        {saves ? <SaveAsObservation requestId={request.id} /> : null}
        {finding.observation_id === null ? null : (
          <Link
            {...observationLink(finding.observation_id)}
            className="text-13 underline underline-offset-2"
          >
            Open the observation
          </Link>
        )}
      </div>
    </div>
  )
}

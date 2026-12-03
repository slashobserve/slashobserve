import { lazy, Suspense, useId, useMemo, useState, type ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { ChevronDownIcon, ChevronUpIcon } from "lucide-react"

import type { components } from "@/api/schema.gen"
import { Button, buttonVariants } from "@/components/ui/button"
import { DuplicateAction } from "@/dashboards/duplicate-action"
import { useLatestChange } from "@/dashboards/permissions"
import { EvidencePanel } from "@/findings/evidence-panel"
import { evidencePanels, type Finding } from "@/findings/queries"
import { observeRequestQuery, type ObserveRequest } from "@/observe/queries"
import { cn } from "@/lib/utils"

import { evidenceItems, type EvidenceItem } from "@/bench/claims-model"
import { RunKindChip } from "@/bench/run-parts"
import { runKindOf, windowText } from "@/bench/run-record"
import { tookText } from "@/chat/turn-model"

import {
  CreateObservation,
  evidenceChipText,
  starterCardNote,
  type RevisionAsked,
} from "./answer-card"
import { useRevisionsAsked } from "./revisions-asked"
import {
  answerKind,
  answerMetaText,
  citesEvidence,
  coverageLineText,
  evidenceNumeral,
  isSharedAsk,
  runSummaryText,
  runToolsText,
} from "./thread-answer-model"
import { SharedAskChip, threadCardClass } from "./thread-chips"

const FindingMarkdown = lazy(() =>
  import("@/findings/finding-markdown").then((module) => ({
    default: module.FindingMarkdown,
  }))
)

const evidenceHeight = 180

type Claim = components["schemas"]["FindingClaim"]
type RunSummary = components["schemas"]["AnswerRunSummary"]

export type ThreadRevise = {
  onRevise: () => Promise<RevisionAsked>
  pending: boolean
  blocked: string | null
  dashboardId: string
}

const chipClass =
  "mx-0.5 inline-grid h-[17px] min-w-[17px] place-items-center rounded-chip bg-primary-container px-1 align-[1px] font-mono text-[11px] leading-none font-semibold text-on-primary-container outline-none hover:bg-primary hover:text-primary-foreground focus-visible:ring-2 focus-visible:ring-ring aria-pressed:bg-primary aria-pressed:text-primary-foreground"

function ThreadClaims({
  claims,
  items,
  picked,
  onPick,
}: {
  claims: readonly Claim[]
  items: readonly EvidenceItem[]
  picked: string | null
  onPick: (evidenceId: string) => void
}) {
  return (
    <ul
      aria-label="Claims"
      className="flex list-disc flex-col gap-0.5 pl-4 text-[13px] leading-normal"
    >
      {claims.map((claim, index) => (
        <li key={index} className="wrap-anywhere">
          {claim.text}
          {claim.inferred || claim.evidence.length === 0 ? (
            <span className="ml-1.5 rounded-chip border border-dashed px-1.5 text-xs text-muted-foreground">
              Inferred
            </span>
          ) : (
            claim.evidence.map((id) => {
              const item = items.find((entry) => entry.id === id)
              const label = item?.label ?? id
              return (
                <button
                  key={id}
                  type="button"
                  aria-pressed={picked === id}
                  aria-label={
                    item === undefined
                      ? `Evidence ${evidenceNumeral(label)}`
                      : `Evidence ${evidenceNumeral(label)}: ${item.title}`
                  }
                  onClick={() => onPick(id)}
                  className={cn(chipClass, "first-of-type:ml-1.5")}
                >
                  {evidenceNumeral(label)}
                </button>
              )
            })
          )}
        </li>
      ))}
    </ul>
  )
}

function ReviseAction({
  finding,
  revise,
}: {
  finding: Finding
  revise: ThreadRevise
}) {
  const [refusal, setRefusal] = useState<string | null>(null)
  const asked = useRevisionsAsked((state) => state.findingIds.has(finding.id))
  const markAsked = useRevisionsAsked((state) => state.markAsked)
  const latest = useLatestChange(revise.dashboardId)
  const blockedId = useId()
  const refusalId = useId()
  if (latest?.content === "none") {
    return latest.provisioned ? (
      <div className="flex flex-wrap items-center gap-2">
        <p className="text-xs text-muted-foreground">{starterCardNote}</p>
        <DuplicateAction dashboardId={revise.dashboardId} />
      </div>
    ) : null
  }
  const describedBy =
    [
      revise.blocked === null ? null : blockedId,
      refusal === null ? null : refusalId,
    ]
      .filter((id) => id !== null)
      .join(" ") || undefined
  return (
    <div className="flex flex-col gap-1">
      <Button
        type="button"
        size="sm"
        className="self-start"
        disabled={revise.pending || asked || revise.blocked !== null}
        focusableWhenDisabled
        aria-busy={revise.pending}
        aria-describedby={describedBy}
        onClick={() => {
          setRefusal(null)
          void revise.onRevise().then((result) => {
            if (typeof result === "string" && result !== "") {
              setRefusal(result)
            } else if (result) {
              markAsked(finding.id)
            }
          })
        }}
      >
        {asked ? "Revision asked for" : "Revise the dashboard"}
      </Button>
      <span role="status" className="sr-only">
        {asked ? "The revision was asked for." : ""}
      </span>
      {revise.blocked === null ? null : (
        <p id={blockedId} className="text-xs text-muted-foreground">
          {revise.blocked}
        </p>
      )}
      {refusal === null ? null : (
        <p id={refusalId} role="alert" className="text-xs text-destructive">
          {refusal}
        </p>
      )}
    </div>
  )
}

function RunSummaryLine({
  finding,
  summary,
}: {
  finding: Finding
  summary: RunSummary
}) {
  return (
    <div className="flex flex-wrap items-center gap-x-1.5 gap-y-1">
      <RunKindChip kind={answerKind(finding)} />
      <span className="font-mono text-xs text-muted-foreground">
        {runSummaryText(summary)}
      </span>
    </div>
  )
}

export function ThreadAnswer({
  finding,
  requestId,
  run,
  summary = null,
  openable,
  canSave,
  revise,
  actions,
}: {
  finding: Finding
  requestId: string
  run: ObserveRequest | undefined
  summary?: RunSummary | null | undefined
  openable: boolean
  canSave: boolean
  revise?: ThreadRevise | undefined
  actions?: ReactNode
}) {
  const panels = useMemo(() => evidencePanels(finding), [finding])
  const items = useMemo(() => evidenceItems(finding), [finding])
  const claims = finding.claims ?? []
  const [shown, setShown] = useState<string | null>(null)
  const evidenceId = useId()
  const shared = run !== undefined && isSharedAsk(run)
  const chipped = citesEvidence(claims)
  const change = finding.suggested_change
  const coverage = shared
    ? null
    : coverageLineText(
        finding,
        windowText({
          from: finding.from,
          to: finding.to,
          as_of: finding.as_of,
          scope: run?.scope ?? null,
        })
      )
  const visible =
    shown === "all"
      ? panels.map((panel, index) => ({ panel, item: items[index] }))
      : panels.flatMap((panel, index) =>
          items[index]?.id === shown ? [{ panel, item: items[index] }] : []
        )
  const createObservation = canSave && finding.observation_id === null
  const tools = shared || summary === null ? null : runToolsText(summary)
  const actionRow =
    (openable && !shared) ||
    createObservation ||
    (panels.length > 0 && !chipped) ||
    actions != null

  return (
    <div className={threadCardClass}>
      {shared ? (
        <div className="flex flex-wrap items-center gap-x-1.5 gap-y-1">
          <SharedAskChip />
          <span className="text-[11px] text-muted-foreground">
            answer and evidence only, not the conversation
          </span>
        </div>
      ) : run === undefined ? (
        summary === null ? null : (
          <RunSummaryLine finding={finding} summary={summary} />
        )
      ) : (
        <div className="flex flex-wrap items-center gap-x-1.5 gap-y-1">
          <RunKindChip kind={runKindOf(run)} />
          <span className="font-mono text-xs text-muted-foreground">
            {answerMetaText(
              run.steps.length,
              tookText(run.started_at, run.finished_at)
            )}
          </span>
        </div>
      )}
      {shared ? null : (
        <p className="text-[13px] font-medium wrap-anywhere">{finding.title}</p>
      )}
      {claims.length === 0 ? (
        <div className="text-[13px] leading-normal">
          <Suspense
            fallback={<p className="whitespace-pre-wrap">{finding.markdown}</p>}
          >
            <FindingMarkdown markdown={finding.markdown} agent />
          </Suspense>
        </div>
      ) : (
        <ThreadClaims
          claims={claims}
          items={items}
          picked={shown}
          onPick={(id) => setShown(shown === id ? null : id)}
        />
      )}
      {change === null ? null : (
        <p className="text-[13px] wrap-anywhere text-muted-foreground">
          Suggested change: {change}
        </p>
      )}
      {visible.length === 0 ? null : (
        <div id={evidenceId} className="flex flex-col gap-2">
          {visible.map(({ panel, item }) => (
            <figure key={panel.id} className="flex min-w-0 flex-col gap-1">
              {item === undefined ? null : (
                <figcaption className="font-mono text-xs font-medium">
                  {item.label}
                </figcaption>
              )}
              <EvidencePanel
                findingId={finding.id}
                panel={panel}
                from={item?.from ?? finding.from}
                to={item?.to ?? finding.to}
                height={evidenceHeight}
              />
            </figure>
          ))}
        </div>
      )}
      {coverage === null ? null : (
        <p className="text-[11.5px] wrap-anywhere text-muted-foreground">
          {coverage}
        </p>
      )}
      {tools === null ? null : (
        <p className="text-[11.5px] wrap-anywhere text-muted-foreground">
          {tools}
        </p>
      )}
      {change === null || revise === undefined ? null : (
        <ReviseAction finding={finding} revise={revise} />
      )}
      {actionRow ? (
        <div className="-ml-1.5 flex flex-wrap items-center gap-1.5">
          {openable && !shared ? (
            <Link
              to="/c/$requestId"
              params={{ requestId }}
              className={cn(
                buttonVariants({ variant: "ghost", size: "xs" }),
                "text-xs"
              )}
            >
              Open chat
            </Link>
          ) : null}
          {panels.length > 0 && !chipped ? (
            <Button
              type="button"
              variant="ghost"
              size="xs"
              aria-expanded={shown === "all"}
              aria-controls={evidenceId}
              onClick={() => setShown(shown === "all" ? null : "all")}
            >
              {evidenceChipText(panels.length)}
              {shown === "all" ? (
                <ChevronUpIcon aria-hidden="true" />
              ) : (
                <ChevronDownIcon aria-hidden="true" />
              )}
            </Button>
          ) : null}
          {createObservation ? (
            <CreateObservation requestId={requestId} variant="outline" />
          ) : null}
          {actions}
        </div>
      ) : null}
    </div>
  )
}

export function SharedAskCaption({
  run,
}: {
  run: { id: string; status: string; assigned_kind: string } | null
}) {
  const builtin = run !== null && run.assigned_kind === "builtin"
  const request = useQuery({
    ...observeRequestQuery(run?.id ?? ""),
    enabled: builtin && run.status === "succeeded",
    retry: false,
  }).data
  if (request === undefined || !isSharedAsk(request)) return null
  return <p className="text-[13px]">Shared from a private ask:</p>
}

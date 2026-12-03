import { useContext, useMemo, useState, type ReactNode } from "react"

import type { components } from "@/api/schema.gen"
import { useQuery } from "@tanstack/react-query"

import { Button } from "@/components/ui/button"
import { datasourcesQuery } from "@/datasources/queries"
import { describeRange } from "@/lib/time"
import { cn } from "@/lib/utils"
import type { Panel } from "@/spec"

import {
  checkedText,
  claimEvidenceLabel,
  notCheckedText,
  refusedText,
  strengthText,
  type EvidenceItem,
  datasourceNames,
} from "./claims-model"
import { EvidenceActions } from "./evidence-actions"
import {
  RunEvidenceContext,
  useEvidenceTarget,
  useRailPicked,
  useRailRoute,
} from "./evidence-context"
import { evidenceDataPanel, railFigureId } from "./evidence-rail-model"
import { PinEvidence, PinStatus } from "./pin-evidence"
import { evidenceElementId } from "./run-record"

type Finding = components["schemas"]["Finding"]

export function revealEvidence(requestId: string, evidenceId: string) {
  requestAnimationFrame(() => {
    const element = document.getElementById(
      evidenceElementId(requestId, evidenceId)
    )
    if (element === null) return
    element.scrollIntoView({ block: "nearest" })
    element.focus({ preventScroll: true })
  })
}

export function Claims({
  claims,
  items,
  selected: ownSelected,
  onPick: ownPick,
}: {
  claims: components["schemas"]["FindingClaim"][]
  items: readonly EvidenceItem[]
  selected: string | null
  onPick: (evidenceId: string) => void
}) {
  const { selected, onPick } = useEvidenceTarget(ownSelected, ownPick)
  const [claimPicked, setClaimPicked] = useState<number | null>(null)
  return (
    <ol aria-label="Claims" className="flex flex-col gap-1.5 text-sm">
      {claims.map((claim, index) => {
        const tinted =
          claimPicked === index &&
          selected !== null &&
          claim.evidence.includes(selected)
        return (
          <li
            key={index}
            aria-current={tinted || undefined}
            className={cn(
              "-mx-1.5 flex flex-wrap items-baseline gap-x-2 rounded-control px-1.5 py-0.5",
              tinted && "bg-muted"
            )}
          >
            <span className="min-w-0 wrap-anywhere">{claim.text}</span>
            {claim.inferred || claim.evidence.length === 0 ? (
              <span className="rounded-chip border border-dashed px-1.5 text-xs text-muted-foreground">
                Inferred
              </span>
            ) : (
              claim.evidence.map((id) => {
                const label = claimEvidenceLabel(id, items)
                const title = items.find((item) => item.id === id)?.title
                return (
                  <button
                    key={id}
                    type="button"
                    aria-pressed={selected === id}
                    aria-label={
                      title === undefined
                        ? `Evidence ${label}`
                        : `Evidence ${label}: ${title}`
                    }
                    onClick={() => {
                      setClaimPicked(index)
                      onPick(id)
                    }}
                    className="rounded-chip border px-1.5 font-mono text-xs outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring aria-pressed:bg-foreground aria-pressed:text-background"
                  >
                    {label}
                  </button>
                )
              })
            )}
          </li>
        )
      })}
    </ol>
  )
}

function EvidenceCaption({
  item,
  zone,
  children,
}: {
  item: EvidenceItem
  zone?: string | undefined
  children?: ReactNode
}) {
  return (
    <figcaption className="flex flex-wrap items-center gap-x-2 text-xs">
      <span className="font-mono font-medium">{item.label}</span>
      <span className="min-w-0 wrap-anywhere">{item.title}</span>
      <span className="text-muted-foreground">
        {describeRange(item.from, item.to, [], zone)}
        {item.own ? ", its own window" : ""}
      </span>
      {children}
    </figcaption>
  )
}

const figureClass =
  "flex min-w-0 scroll-mt-4 flex-col gap-1 rounded-card outline-none focus-visible:ring-2 focus-visible:ring-ring"

const selectedClass =
  "ring-2 ring-foreground ring-offset-2 ring-offset-background"

const railSelectedClass = "bg-muted"

export function ShowEvidenceInRail({
  requestId,
  items,
}: {
  requestId: string
  items: readonly EvidenceItem[]
}) {
  const rail = useRailRoute()
  const first = items[0]
  if (rail === null || first === undefined) return null
  return (
    <>
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={() => rail.pick(requestId, first.id)}
      >
        {items.length === 1
          ? "Show the evidence in the rail"
          : `Show ${String(items.length)} evidence panels in the rail`}
      </Button>
      <PinEvidence requestId={requestId} items={items} />
      <PinStatus requestId={requestId} items={items} />
    </>
  )
}

export function EvidenceFigure({
  item,
  requestId,
  selected,
  zone,
  placement = "inline",
  panel,
  children,
}: {
  item: EvidenceItem
  requestId: string
  selected: boolean
  zone?: string | undefined
  placement?: "inline" | "rail"
  panel?: Panel | undefined
  children: ReactNode
}) {
  const run = useContext(RunEvidenceContext)
  const railPicked = useRailPicked(requestId) === item.id
  const inRail = placement === "rail"
  const dataPanel =
    run === null
      ? null
      : evidenceDataPanel(panel === undefined ? run.panels : [panel], item.id)
  const shown = inRail ? railPicked : selected
  return (
    <figure
      id={
        inRail
          ? railFigureId(requestId, item.id)
          : evidenceElementId(requestId, item.id)
      }
      tabIndex={-1}
      aria-current={shown || undefined}
      className={cn(
        figureClass,
        inRail ? "-mx-2 p-2" : null,
        shown && (inRail ? railSelectedClass : selectedClass)
      )}
    >
      <EvidenceCaption item={item} zone={zone}>
        {run === null || dataPanel === null ? null : (
          <EvidenceActions
            panel={dataPanel}
            item={item}
            finding={run.finding}
          />
        )}
      </EvidenceCaption>
      {children}
    </figure>
  )
}

function useDatasourceNames(enabled: boolean): ReadonlyMap<string, string> {
  const datasources = useQuery({
    ...datasourcesQuery(),
    staleTime: 60_000,
    enabled,
  })
  return useMemo(
    () =>
      new Map(
        (datasources.data ?? []).map((datasource) => [
          datasource.uid,
          datasource.name,
        ])
      ),
    [datasources.data]
  )
}

export function Coverage({
  finding,
}: {
  finding: Pick<
    Finding,
    | "checked"
    | "checked_datasources"
    | "not_checked"
    | "reads_refused"
    | "strength"
    | "confidence"
  >
}) {
  const checked = finding.checked ?? []
  const notChecked = finding.not_checked ?? []
  const fallback = useDatasourceNames(checked.length + notChecked.length > 0)
  const names = useMemo(
    () => datasourceNames(finding, fallback),
    [finding, fallback]
  )
  const refused = refusedText(finding.reads_refused ?? 0)
  const strength = strengthText(finding)
  if (
    checked.length === 0 &&
    notChecked.length === 0 &&
    refused === null &&
    strength === null
  )
    return null
  return (
    <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1 border-t pt-2 text-[13px]">
      {strength === null ? null : (
        <>
          <dt className="text-muted-foreground">Strength</dt>
          <dd>{strength}</dd>
        </>
      )}
      <dt className="text-muted-foreground">Checked</dt>
      <dd className="wrap-anywhere">
        {checked.length === 0 ? "Nothing listed" : checkedText(checked, names)}
      </dd>
      <dt className="text-muted-foreground">Not checked</dt>
      <dd className="wrap-anywhere">
        {notChecked.length === 0
          ? "Nothing listed"
          : notChecked.map((item) => notCheckedText(item, names)).join(" · ")}
        {refused === null ? null : (
          <span className="block text-xs text-muted-foreground">{refused}</span>
        )}
      </dd>
    </dl>
  )
}

export function RuledOut({
  finding,
  items,
  onPick: ownPick,
}: {
  finding: Pick<Finding, "hypotheses">
  items: readonly EvidenceItem[]
  onPick: (evidenceId: string) => void
}) {
  const { onPick } = useEvidenceTarget(null, ownPick)
  const hypotheses = finding.hypotheses ?? []
  if (hypotheses.length === 0) return null
  return (
    <ul
      aria-label="Hypotheses tested"
      className="flex flex-col gap-1 text-[13px]"
    >
      {hypotheses.map((hypothesis, index) => (
        <li key={index} className="flex flex-wrap items-baseline gap-x-2">
          <span
            className={cn(
              "text-xs font-medium",
              hypothesis.status === "ruled_out" && "text-muted-foreground"
            )}
          >
            {hypothesis.status === "confirmed" ? "Confirmed" : "Ruled out"}
          </span>
          <span className="min-w-0 wrap-anywhere">{hypothesis.text}</span>
          {hypothesis.evidence.map((id) => (
            <button
              key={id}
              type="button"
              onClick={() => onPick(id)}
              className="rounded-chip border px-1.5 font-mono text-xs outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
            >
              {claimEvidenceLabel(id, items)}
            </button>
          ))}
          {hypothesis.detail === null ? null : (
            <span className="basis-full text-xs wrap-anywhere text-muted-foreground">
              {hypothesis.detail}
            </span>
          )}
        </li>
      ))}
    </ul>
  )
}

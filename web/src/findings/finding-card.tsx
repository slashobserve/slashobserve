import { lazy, Suspense, useMemo, useState, type ReactNode } from "react"
import { Link } from "@tanstack/react-router"

import { CopyButton } from "@/components/copy-button"
import { RelativeTime } from "@/components/relative-time"
import { buttonVariants } from "@/components/ui/button"
import { observationLink } from "@/lib/links"
import { describeRange } from "@/lib/time"
import { cn } from "@/lib/utils"

import {
  Claims,
  Coverage,
  EvidenceFigure,
  revealEvidence,
  RuledOut,
  ShowEvidenceInRail,
} from "@/bench/claims"
import { evidenceItems } from "@/bench/claims-model"
import { useEvidenceInRail } from "@/bench/evidence-context"
import { CreateObservation } from "@/conversation/answer-card"

import { EvidencePanel } from "./evidence-panel"
import { MakeDashboardAction, PinAction } from "./finding-actions"
import { evidencePanels, type Finding } from "./queries"

const FindingMarkdown = lazy(() =>
  import("./finding-markdown").then((module) => ({
    default: module.FindingMarkdown,
  }))
)

const evidenceHeight = 220

const variants = {
  card: {
    frame: "gap-3 rounded-card border px-3.5 py-3",
    text: "text-sm leading-normal",
    grid: "@[640px]:grid-cols-2",
  },
  page: {
    frame: "gap-4",
    text: "max-w-[680px] text-[15px] leading-relaxed",
    grid: "@[760px]:grid-cols-2",
  },
}

type FindingVariant = keyof typeof variants

export function FindingCard({
  finding,
  showOpenLink,
  chatId,
  actions,
  variant = "card",
  canSave = false,
}: {
  finding: Finding
  showOpenLink: boolean
  chatId?: string | undefined
  actions?: ReactNode
  variant?: FindingVariant | undefined
  canSave?: boolean | undefined
}) {
  const panels = useMemo(() => evidencePanels(finding), [finding])
  const items = useMemo(() => evidenceItems(finding), [finding])
  const [picked, setPicked] = useState<string | null>(null)
  const layout = variants[variant]
  const observationId = finding.observation_id
  const requestId = finding.agent_request_id ?? finding.id
  const inRail = useEvidenceInRail(requestId)
  const claims = finding.claims ?? []

  function pick(id: string) {
    setPicked(id)
    revealEvidence(requestId, id)
  }

  const written = (
    <Suspense
      fallback={<p className="whitespace-pre-wrap">{finding.markdown}</p>}
    >
      <FindingMarkdown markdown={finding.markdown} agent />
    </Suspense>
  )
  return (
    <div className={cn("flex flex-col", layout.frame)}>
      {claims.length === 0 ? (
        <div className={layout.text}>{written}</div>
      ) : (
        <>
          <Claims
            claims={claims}
            items={items}
            selected={picked}
            onPick={pick}
          />
          <details className="text-[13px]">
            <summary className="cursor-pointer text-muted-foreground">
              Show the finding as written
            </summary>
            <div className={cn("pt-2", layout.text)}>{written}</div>
          </details>
        </>
      )}
      <RuledOut finding={finding} items={items} onPick={pick} />
      <Coverage finding={finding} />
      {panels.length > 0 && !inRail ? (
        <div className="@container">
          <div className={cn("grid grid-cols-1 gap-2.5", layout.grid)}>
            {panels.map((panel, index) => {
              const item = items[index]
              const chart = (
                <EvidencePanel
                  findingId={finding.id}
                  panel={panel}
                  from={item?.from ?? finding.from}
                  to={item?.to ?? finding.to}
                  height={evidenceHeight}
                />
              )
              return item === undefined ? (
                <div key={panel.id}>{chart}</div>
              ) : (
                <EvidenceFigure
                  key={panel.id}
                  item={item}
                  requestId={requestId}
                  selected={picked === item.id}
                  panel={panel}
                >
                  {chart}
                </EvidenceFigure>
              )
            })}
          </div>
        </div>
      ) : null}
      {panels.length > 0 && inRail ? (
        <div>
          <ShowEvidenceInRail requestId={requestId} items={items} />
        </div>
      ) : null}
      <p className="text-xs text-muted-foreground">
        {variant === "page" ? (
          `Evidence from ${describeRange(finding.from, finding.to)}.`
        ) : (
          <>
            Found <RelativeTime iso={finding.created_at} />,{" "}
            {describeRange(finding.from, finding.to)}
          </>
        )}
      </p>
      <div className="flex flex-wrap items-center gap-2">
        {observationId === null &&
        canSave &&
        finding.agent_request_id !== null ? (
          <CreateObservation
            requestId={finding.agent_request_id}
            variant="outline"
          />
        ) : null}
        {observationId !== null ? <PinAction finding={finding} /> : null}
        {panels.length > 0 && observationId !== null ? (
          <MakeDashboardAction finding={finding} chatId={chatId} />
        ) : null}
        <CopyButton
          text={finding.markdown}
          label="Copy answer"
          variant="ghost"
          size="sm"
        >
          Copy answer
        </CopyButton>
        {actions}
        {showOpenLink && observationId !== null ? (
          <Link
            {...observationLink(observationId)}
            className={cn(buttonVariants({ variant: "ghost", size: "sm" }))}
          >
            Open observation
          </Link>
        ) : null}
      </div>
    </div>
  )
}

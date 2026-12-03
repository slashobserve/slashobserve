import type { ReactNode } from "react"

import type { ObserveRequest } from "@/observe/queries"
import { cn } from "@/lib/utils"

import { RunHeaderLine, StageTrack } from "@/bench/run-parts"

import { stepMarks, stepsLabel, type StepMark } from "./thread-answer-model"
import { threadCardClass } from "./thread-chips"

const markClasses: Record<StepMark, string> = {
  ok: "bg-status-ok",
  error: "bg-status-critical",
  live: "bg-primary",
}

function StepStrip({ run }: { run: ObserveRequest }) {
  const running = run.status === "queued" || run.status === "running"
  const marks = stepMarks(run.steps, running)
  if (marks.length === 0) return null
  return (
    <span
      role="img"
      aria-label={`Steps: ${stepsLabel(run.steps.length, running)}`}
      className="flex flex-wrap gap-[3px]"
    >
      {marks.map((mark, index) => (
        <span
          key={index}
          className={cn("h-3.5 w-1.5 rounded-full", markClasses[mark])}
        />
      ))}
    </span>
  )
}

export function ThreadRunCard({
  run,
  status,
}: {
  run: ObserveRequest
  status: ReactNode
}) {
  return (
    <div className={threadCardClass}>
      <RunHeaderLine run={run} detail={run} />
      <p className="text-[13px] font-medium wrap-anywhere">{run.title}</p>
      <StageTrack stage={run.usage?.stage} finished={false} />
      <StepStrip run={run} />
      {status}
    </div>
  )
}

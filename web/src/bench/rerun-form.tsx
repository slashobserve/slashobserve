import { useId, useState, type SubmitEvent } from "react"

import { problemText } from "@/api/errors"
import { Button } from "@/components/ui/button"
import { Input } from "@/components/ui/input"
import { Label } from "@/components/ui/label"
import { RadioGroup, RadioGroupItem } from "@/components/ui/radio-group"
import {
  TimeRangeControl,
  type TimeRangeValue,
} from "@/dashboards/time-range-picker"
import { isOneOf } from "@/lib/parse"
import { agentZone } from "@/lib/time"
import type { ObserveRequest, RerunInput } from "@/observe/queries"

import { readAsOf } from "./scope"
import { ZoneControl } from "./scope-bar"
import { sameWindowDayBefore } from "./versions"

const windowChoices = ["hour", "day-before", "six-hours", "custom"] as const
type WindowChoice = (typeof windowChoices)[number]

const clockChoices = ["live", "replay"] as const

const rerunProblems = {
  codes: {
    invalid_transition: "This question can no longer be run again.",
    forbidden_role: "Only an Admin can replay a past time.",
    assignee_unavailable: "The agent that answered it cannot take it again.",
  },
  fallback: "The question could not be run again.",
}

export function RerunForm({
  request,
  admin,
  pending,
  problem,
  onSubmit,
  onCancel,
}: {
  request: Pick<ObserveRequest, "from" | "to" | "as_of" | "scope">
  admin: boolean
  pending: boolean
  problem: unknown
  onSubmit: (input: RerunInput) => void
  onCancel: () => void
}) {
  const ids = useId()
  const dayBefore = sameWindowDayBefore(request)
  const [choice, setChoice] = useState<WindowChoice>("hour")
  const [custom, setCustom] = useState<TimeRangeValue>({
    from: "now-1h",
    to: "now",
  })
  const [zone, setZone] = useState(
    request.scope?.time_zone ?? agentZone(undefined)
  )
  const [clock, setClock] = useState<(typeof clockChoices)[number]>(
    request.as_of === null ? "live" : "replay"
  )
  const [asOfText, setAsOfText] = useState("")
  const [asOfProblem, setAsOfProblem] = useState<string | null>(null)

  function window(): TimeRangeValue {
    switch (choice) {
      case "hour":
        return { from: "now-1h", to: "now" }
      case "six-hours":
        return { from: "now-6h", to: "now" }
      case "day-before":
        return dayBefore ?? { from: "now-1h", to: "now" }
      case "custom":
        return custom
    }
  }

  function submit(event: SubmitEvent) {
    event.preventDefault()
    let asOf: string | null | undefined
    if (admin) {
      if (clock === "live") {
        asOf = null
      } else if (asOfText.trim() === "") {
        asOf = undefined
      } else {
        const read = readAsOf(asOfText, zone)
        if ("problem" in read) {
          setAsOfProblem(read.problem)
          return
        }
        asOf = read.value
      }
    }
    onSubmit({
      ...window(),
      timeZone: zone,
      ...(asOf === undefined ? {} : { asOf }),
    })
  }

  return (
    <form
      aria-label="Re-run the same question"
      onSubmit={submit}
      className="flex flex-col gap-3 rounded-card border px-3.5 py-3 text-[13px]"
    >
      <p id={`${ids}-window`} className="font-medium">
        Re-run the same question
      </p>
      <RadioGroup
        aria-labelledby={`${ids}-window`}
        value={choice}
        disabled={pending}
        onValueChange={(next) => {
          if (isOneOf(windowChoices, next)) setChoice(next)
        }}
      >
        <label className="flex items-center gap-2">
          <RadioGroupItem value="hour" />
          Last 1 hour
        </label>
        <label className="flex items-center gap-2">
          <RadioGroupItem value="day-before" disabled={dayBefore === null} />
          Same window the day before
        </label>
        <label className="flex items-center gap-2">
          <RadioGroupItem value="six-hours" />
          Last 6 hours
        </label>
        <label className="flex flex-wrap items-center gap-2">
          <RadioGroupItem value="custom" />
          Custom
          {choice === "custom" ? (
            <TimeRangeControl value={custom} zone={zone} onChange={setCustom} />
          ) : null}
        </label>
      </RadioGroup>
      <div className="flex flex-wrap items-center gap-2">
        <span className="text-muted-foreground">Time zone</span>
        <ZoneControl value={zone} disabled={pending} onChange={setZone} />
      </div>
      {admin ? (
        <div className="flex flex-col gap-1.5">
          <p id={`${ids}-clock`} className="text-muted-foreground">
            Clock, for Admins
          </p>
          <RadioGroup
            aria-labelledby={`${ids}-clock`}
            value={clock}
            disabled={pending}
            onValueChange={(next) => {
              if (isOneOf(clockChoices, next)) setClock(next)
            }}
          >
            <label className="flex items-center gap-2">
              <RadioGroupItem value="live" />
              Live
            </label>
            <label className="flex items-center gap-2">
              <RadioGroupItem value="replay" />
              As of a past time
            </label>
          </RadioGroup>
          {clock === "replay" ? (
            <div className="flex flex-col gap-1">
              <Label htmlFor={`${ids}-as-of`} className="text-[13px]">
                As of, in {zone}
                {request.as_of === null ? "" : "; empty keeps the original's"}
              </Label>
              <Input
                id={`${ids}-as-of`}
                value={asOfText}
                placeholder="2026-11-14 09:00"
                aria-invalid={asOfProblem !== null || undefined}
                onChange={(event) => {
                  setAsOfText(event.target.value)
                  setAsOfProblem(null)
                }}
              />
              {asOfProblem === null ? null : (
                <p role="alert" className="text-xs text-destructive">
                  {asOfProblem}
                </p>
              )}
            </div>
          ) : null}
        </div>
      ) : null}
      <p className="text-xs text-muted-foreground">
        A re-run joins this chat as a new version of the question. Compare marks
        the claims whose numbers moved.
      </p>
      {problem === null || problem === undefined ? null : (
        <p role="alert" className="text-xs text-destructive">
          {problemText(problem, rerunProblems)}
        </p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          type="submit"
          size="sm"
          disabled={pending}
          aria-busy={pending || undefined}
        >
          Re-run
        </Button>
        <Button
          type="button"
          variant="outline"
          size="sm"
          disabled={pending}
          onClick={onCancel}
        >
          Cancel
        </Button>
      </div>
    </form>
  )
}

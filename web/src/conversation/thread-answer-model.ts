import type { components } from "@/api/schema.gen"

import { datasourceNames } from "@/bench/claims-model"

type Finding = components["schemas"]["Finding"]
type AgentStep = components["schemas"]["AgentStep"]
type Claim = components["schemas"]["FindingClaim"]

export function evidenceNumeral(label: string): string {
  return /^E([0-9]+)$/.exec(label)?.[1] ?? label
}

export function citesEvidence(claims: readonly Claim[]): boolean {
  return claims.some((claim) => !claim.inferred && claim.evidence.length > 0)
}

export function answerMetaText(steps: number, took: string | undefined) {
  return [`${steps} ${steps === 1 ? "step" : "steps"}`, took]
    .filter((part) => part !== undefined)
    .join(" · ")
}

export function coverageLineText(
  finding: Pick<Finding, "checked" | "checked_datasources" | "not_checked">,
  window: string | null
): string | null {
  const names = datasourceNames(finding)
  const checked = (finding.checked ?? []).map((uid) => names.get(uid) ?? uid)
  const notChecked = (finding.not_checked ?? []).map((item) =>
    item.datasource === null
      ? item.name
      : (names.get(item.datasource) ?? item.name)
  )
  const parts = [
    window === null ? null : `Window ${window}`,
    checked.length === 0 ? null : `Checked ${checked.join(", ")}`,
    notChecked.length === 0 ? null : `Not checked ${notChecked.join(", ")}`,
  ].filter((part) => part !== null)
  return parts.length === 0 ? null : parts.join(" · ")
}

export function isSharedAsk(run: {
  shared_thread_id: string | null
  trigger: string
}): boolean {
  return run.shared_thread_id !== null && run.trigger !== "mention"
}

export type StepMark = "ok" | "error" | "live"

export const shownStepMarks = 24

export function stepMarks(
  steps: readonly Pick<AgentStep, "status">[],
  running: boolean
): StepMark[] {
  const marks: StepMark[] = steps.map((step) =>
    step.status === "error" ? "error" : "ok"
  )
  if (running) marks.push("live")
  return marks.slice(-shownStepMarks)
}

export function stepsLabel(steps: number, running: boolean): string {
  const count = `${steps} ${steps === 1 ? "step" : "steps"}`
  return running ? `${count}, working on the next` : count
}

import type { PageCommand } from "./send-plan"

export type RunKind = "ask" | "investigate" | "revise"

export const runKinds: readonly RunKind[] = ["ask", "investigate", "revise"]

export const runKindLabels: Record<RunKind, string> = {
  ask: "Ask",
  investigate: "Investigate",
  revise: "Revise",
}

export function allowedKinds(input: {
  canInvestigate: boolean
  onDashboard: boolean
}): RunKind[] {
  return runKinds.filter(
    (kind) =>
      kind === "ask" ||
      (kind === "investigate" && input.canInvestigate) ||
      (kind === "revise" && input.onDashboard)
  )
}

export function kindUnavailableText(kind: RunKind): string | undefined {
  switch (kind) {
    case "ask":
      return undefined
    case "investigate":
      return "Starting an investigation here needs the Editor role."
    case "revise":
      return "Revise changes a dashboard, so it needs a chat about one."
  }
}

export function chosenKind(
  picked: RunKind | null,
  fallback: RunKind,
  allowed: readonly RunKind[]
): RunKind {
  if (picked !== null && allowed.includes(picked)) return picked
  return allowed.includes(fallback) ? fallback : "ask"
}

export function sentCommand(
  kind: RunKind | null,
  command: PageCommand | null
): PageCommand | null {
  if (command === "import") return command
  return kind === "investigate" ? "investigate" : command
}

export function agentModelText(
  agent: { model: string | null; effort: string | null } | undefined
): string | null {
  if (agent === undefined || agent.model === null) return null
  return agent.effort === null ? agent.model : `${agent.model}, ${agent.effort}`
}

import type { ProblemTexts } from "@/api/errors"

import type { SavedAgentDraft } from "./queries"

export const maxDescribeLength = 2000

export const describeExamples = [
  "Tell me when checkout errors rise above 2% and find out which dependency it follows",
  "After every deploy to payment, compare p99 and error rate with the hour before",
  "Every morning at 9, summarise the slowest endpoints of the last day into Cart health",
] as const

export const describeProblems: ProblemTexts = {
  codes: {
    agent_unavailable:
      "No model is configured on this server, so Describe is off. Use Manual instead.",
  },
}

const changedText: Record<SavedAgentDraft["changed"][number], string> = {
  name: "name",
  instructions: "brief",
  datasources: "datasources",
  folders: "folders",
  tools: "tools",
  triggers: "triggers",
  budget: "budget",
}

export function changedLine(draft: Pick<SavedAgentDraft, "changed">): string {
  return draft.changed.length === 0
    ? ""
    : `Changed: ${draft.changed.map((field) => changedText[field]).join(", ")}`
}

export function requestProblem(request: string): string | null {
  const trimmed = request.trim()
  if (trimmed === "") return "Say what the agent should watch first."
  if (Array.from(trimmed).length > maxDescribeLength) {
    return `Use at most ${maxDescribeLength} characters.`
  }
  return null
}

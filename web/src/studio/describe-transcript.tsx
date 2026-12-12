import { AgentMark } from "@/components/agent-mark"

import { changedLine } from "./describe-state"
import type { SavedAgentDraft } from "./queries"

export function Request({ text }: { text: string }) {
  return (
    <p className="max-w-[60ch] self-end rounded-card bg-muted px-3 py-2 text-13 whitespace-pre-wrap">
      {text}
    </p>
  )
}

export function ObserverSays({ children }: { children: string }) {
  return (
    <div className="flex items-start gap-2.5">
      <AgentMark variant="tile" />
      <div className="flex min-w-0 flex-col gap-0.5 text-13">
        <span className="font-semibold">Observer</span>
        <p className="wrap-anywhere">{children}</p>
      </div>
    </div>
  )
}

export function replyText(draft: SavedAgentDraft, first: boolean): string {
  const head = !first
    ? `Made draft ${draft.number}.`
    : draft.change === undefined
      ? `Drafted ${draft.name}.`
      : `Drafted a change to ${draft.name}.`
  const changed = changedLine(draft)
  return changed === "" ? head : `${head} ${changed}.`
}

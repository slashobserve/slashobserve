import { StatusLabel, type StatusTone } from "@/components/status-label"
import { cn } from "@/lib/utils"

import { claimEvidenceLabel, type EvidenceItem } from "./claims-model"
import type { LedgerRow } from "./evidence-rail-model"

const tones: Record<LedgerRow["word"], StatusTone> = {
  Testing: "running",
  Open: "none",
  Supported: "ok",
  Confirmed: "ok",
  "Ruled out": "none",
}

export function RailLedger({
  rows,
  live,
  items,
  onPick,
}: {
  rows: readonly LedgerRow[]
  live: boolean
  items: readonly EvidenceItem[]
  onPick: (evidenceId: string) => void
}) {
  return (
    <div className="flex flex-col gap-3">
      <p className="text-xs text-muted-foreground">
        Ruled-out rows stay: what it is not is part of the answer.
        {live ? " Only you and Admins see this ledger." : ""}
      </p>
      <ol aria-label="Hypothesis ledger" className="flex flex-col gap-3">
        {rows.map((row) => (
          <li key={row.key} className="flex flex-col gap-1 text-[13px]">
            <span className="flex flex-wrap items-baseline gap-x-2 gap-y-1">
              <span className="font-mono text-xs">{row.label}</span>
              <span className="rounded-chip border px-1.5 py-px text-xs">
                <StatusLabel tone={tones[row.word]}>{row.word}</StatusLabel>
              </span>
            </span>
            <span
              className={cn(
                "wrap-anywhere",
                row.struck && "text-muted-foreground line-through"
              )}
            >
              {row.text}
            </span>
            {row.lines.map((line, index) => (
              <span
                key={index}
                className="text-xs wrap-anywhere text-muted-foreground"
              >
                {line}
              </span>
            ))}
            {row.next === null ? null : (
              <span className="text-xs wrap-anywhere text-muted-foreground">
                Next: {row.next}
              </span>
            )}
            {row.evidence.length === 0 ? null : (
              <span className="flex flex-wrap gap-1">
                {row.evidence.map((id) => {
                  const title = items.find((item) => item.id === id)?.title
                  const label = claimEvidenceLabel(id, items)
                  return (
                    <button
                      key={id}
                      type="button"
                      aria-label={
                        title === undefined
                          ? `Evidence ${label}`
                          : `Evidence ${label}: ${title}`
                      }
                      onClick={() => onPick(id)}
                      className="rounded-chip border px-1.5 font-mono text-xs outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"
                    >
                      {label}
                    </button>
                  )
                })}
              </span>
            )}
          </li>
        ))}
      </ol>
    </div>
  )
}

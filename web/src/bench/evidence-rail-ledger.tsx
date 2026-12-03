import { CheckIcon, XIcon, type LucideIcon } from "lucide-react"

import { cn } from "@/lib/utils"

import { CiteChips } from "./claims"
import type { EvidenceItem } from "./claims-model"
import type { LedgerRow } from "./evidence-rail-model"

const chipClasses: Record<LedgerRow["word"], string> = {
  Testing: "bg-primary-container text-on-primary-container",
  Open: "bg-muted text-foreground",
  Supported: "bg-status-ok-container text-status-ok",
  Confirmed: "bg-status-ok-container text-status-ok",
  "Ruled out": "bg-muted text-muted-foreground",
}

const chipIcons: Partial<Record<LedgerRow["word"], LucideIcon>> = {
  Supported: CheckIcon,
  Confirmed: CheckIcon,
  "Ruled out": XIcon,
}

function LedgerChip({ word }: { word: LedgerRow["word"] }) {
  const Icon = chipIcons[word]
  return (
    <span
      className={cn(
        "inline-flex h-[22px] items-center gap-1 rounded-chip px-[7px] text-xs whitespace-nowrap",
        chipClasses[word]
      )}
    >
      {Icon === undefined ? null : (
        <Icon aria-hidden="true" className="size-3" />
      )}
      {word}
    </span>
  )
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
    <div className="-mx-4 flex flex-col">
      <p className="border-b px-4 py-3 text-xs text-muted-foreground">
        Ruled-out rows stay: what it is not is part of the answer.
        {live ? " Only you and Admins see this ledger." : ""}
      </p>
      <ol aria-label="Hypothesis ledger" className="flex flex-col">
        {rows.map((row) => {
          const lines = [
            ...row.lines,
            ...(row.next === null ? [] : [`Next: ${row.next}`]),
          ]
          const chips = (
            <CiteChips evidence={row.evidence} items={items} onPick={onPick} />
          )
          return (
            <li
              key={row.key}
              className="flex flex-col gap-[5px] border-b px-4 py-3"
            >
              <span className="flex items-center gap-2">
                <span className="font-mono text-[11px] text-muted-foreground">
                  {row.label}
                </span>
                <LedgerChip word={row.word} />
              </span>
              <span
                className={cn(
                  "text-[13.5px] font-medium wrap-anywhere",
                  row.struck && "text-muted-foreground line-through"
                )}
              >
                {row.text}
              </span>
              {lines.map((line, index) => (
                <span
                  key={index}
                  className="text-[12.5px] wrap-anywhere text-muted-foreground"
                >
                  {line}
                  {index === lines.length - 1 ? chips : null}
                </span>
              ))}
              {lines.length === 0 && row.evidence.length > 0 ? (
                <span className="text-[12.5px]">{chips}</span>
              ) : null}
            </li>
          )
        })}
      </ol>
    </div>
  )
}

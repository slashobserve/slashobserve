import { LockIcon } from "lucide-react"

export function SharedAskChip() {
  return (
    <span className="inline-flex h-6 items-center gap-1 rounded-chip bg-muted px-1.5 text-[13px] whitespace-nowrap text-muted-foreground">
      <LockIcon aria-hidden="true" className="size-3.5" />
      Shared ask
    </span>
  )
}

export const threadCardClass =
  "flex min-w-0 flex-col gap-2 rounded-card bg-canvas px-3 py-2.5"

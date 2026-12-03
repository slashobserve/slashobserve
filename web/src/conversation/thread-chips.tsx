import type { ReactNode } from "react"
import {
  FilePenIcon,
  LayoutDashboardIcon,
  LockIcon,
  SearchIcon,
  TargetIcon,
} from "lucide-react"

import type { RunKind } from "@/bench/run-record"
import { cn } from "@/lib/utils"

const chipClass =
  "inline-flex h-[22px] flex-none items-center gap-[5px] rounded-chip px-[7px] text-xs whitespace-nowrap"

const kindIcons: Record<RunKind, ReactNode> = {
  Ask: <SearchIcon aria-hidden="true" className="size-3" />,
  Investigate: <TargetIcon aria-hidden="true" className="size-3" />,
  Revise: <FilePenIcon aria-hidden="true" className="size-3" />,
  Build: <LayoutDashboardIcon aria-hidden="true" className="size-3" />,
}

export function KindChip({ kind }: { kind: RunKind }) {
  return (
    <span className={cn(chipClass, "bg-muted text-muted-foreground")}>
      {kindIcons[kind]}
      {kind}
    </span>
  )
}

export function SharedAskChip() {
  return (
    <span className={cn(chipClass, "bg-muted text-muted-foreground")}>
      <LockIcon aria-hidden="true" className="size-3" />
      Shared ask
    </span>
  )
}

export function StateChip({ children }: { children: ReactNode }) {
  return (
    <span
      className={cn(
        chipClass,
        "bg-primary-container text-on-primary-container"
      )}
    >
      {children}
    </span>
  )
}

export const threadCardClass =
  "flex min-w-0 flex-col gap-2 rounded-card bg-canvas px-3 py-2.5"

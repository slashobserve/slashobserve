import { LockIcon } from "lucide-react"
import { Badge } from "@/components/ui/badge"

export function SharedAskChip() {
  return (
    <Badge>
      <LockIcon aria-hidden="true" />
      Shared ask
    </Badge>
  )
}

export const threadCardClass =
  "flex min-w-0 flex-col gap-2 rounded-card bg-canvas px-3 py-2.5"

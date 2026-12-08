import type { InboxReason } from "./inbox-item"
import { reasonLabel } from "./inbox-item"
import { Badge } from "@/components/ui/badge"

export function ReasonChip({ reason }: { reason: InboxReason }) {
  return (
    <Badge variant="accent" className="h-5 text-[11px] leading-4 font-semibold">
      {reasonLabel(reason)}
    </Badge>
  )
}

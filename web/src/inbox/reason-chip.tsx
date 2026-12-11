import type { InboxReason } from "./inbox-item"
import { reasonLabel } from "./inbox-item"
import { Badge } from "@/components/ui/badge"

export function ReasonChip({ reason }: { reason: InboxReason }) {
  return <Badge variant="accent">{reasonLabel(reason)}</Badge>
}

import { useState, type ReactNode } from "react"

import { HeaderSharePanel } from "@/bench/share-preview"
import { headerShare } from "@/bench/share-model"
import type { Subject } from "@/conversation/send-plan"
import type { ObserveRequest } from "@/observe/queries"

export function useShareFinding(
  request: ObserveRequest | undefined,
  about: Subject | null,
  own: boolean
): { onShare: (() => void) | undefined; panel: ReactNode } {
  const [open, setOpen] = useState(false)
  if (request === undefined || !own || !request.investigation) {
    return { onShare: undefined, panel: null }
  }
  const share = headerShare(request, about)
  if ("reason" in share) return { onShare: undefined, panel: null }
  return {
    onShare: () => setOpen(true),
    panel: open ? (
      <HeaderSharePanel
        requestId={request.id}
        pick={share.pick}
        target={share.target}
        onClose={() => setOpen(false)}
      />
    ) : null,
  }
}

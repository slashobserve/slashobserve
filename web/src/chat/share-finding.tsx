import { useState } from "react"
import { ShareIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { HeaderSharePanel } from "@/bench/share-preview"
import { headerShare } from "@/bench/share-model"
import type { Subject } from "@/conversation/send-plan"
import type { ObserveRequest } from "@/observe/queries"

export function ShareFinding({
  request,
  about,
}: {
  request: ObserveRequest
  about: Subject | null
}) {
  const [open, setOpen] = useState(false)
  if (!request.investigation) return null
  const share = headerShare(request, about)
  if ("reason" in share) return null
  return (
    <>
      <Button
        type="button"
        variant="outline"
        size="sm"
        onClick={() => setOpen(true)}
      >
        <ShareIcon aria-hidden="true" />
        Share into a thread
      </Button>
      {open ? (
        <HeaderSharePanel
          requestId={request.id}
          pick={share.pick}
          target={share.target}
          onClose={() => setOpen(false)}
        />
      ) : null}
    </>
  )
}

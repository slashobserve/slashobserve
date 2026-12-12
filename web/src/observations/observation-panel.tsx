import { useContext, useId, type ReactNode, type RefObject } from "react"
import { createPortal } from "react-dom"

import { DockHeader } from "@/components/dock/dock-header"
import { DockPanel } from "@/components/dock/dock-panel"
import { PanelHostContext } from "@/shell/side-panel"

export function ObservationPanel({
  hidden,
  headingRef,
  onClose,
  children,
}: {
  hidden: boolean
  headingRef: RefObject<HTMLHeadingElement | null>
  onClose: () => void
  children: ReactNode
}) {
  const host = useContext(PanelHostContext)
  const headingId = useId()
  if (!host) return null
  return createPortal(
    <DockPanel
      panelKey="observation"
      labelledBy={headingId}
      size={{ kind: "observation", name: "the observation", initial: 640 }}
      stacked="container"
      hidden={hidden}
    >
      <DockHeader
        headingId={headingId}
        headingRef={headingRef}
        title="Observation"
        onClose={onClose}
        closeLabel="Hide the observation"
      />
      <div className="flex min-h-0 flex-1 flex-col gap-8 overflow-auto p-4">
        {children}
      </div>
    </DockPanel>,
    host
  )
}

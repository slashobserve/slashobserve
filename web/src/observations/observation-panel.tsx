import { useContext, useId, type ReactNode, type RefObject } from "react"
import { createPortal } from "react-dom"

import { DockHeader } from "@/components/dock/dock-header"
import { DockPanel } from "@/components/dock/dock-panel"
import { ScrollPane } from "@/components/scroll-pane"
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
      size={{ kind: "observation", name: "the observation" }}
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
      <ScrollPane className="flex-1">
        <div className="flex flex-col gap-8 px-4 pt-4 pb-6">{children}</div>
      </ScrollPane>
    </DockPanel>,
    host
  )
}

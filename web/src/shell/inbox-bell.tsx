import { BellIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { useInboxPanelStore } from "@/inbox/inbox-panel-store"
import { Count } from "@/components/ui/count"
import { useInboxCount } from "@/inbox/queries"

import { unreadBadge } from "./nav"

function inboxBellLabel(unread: string | null): string {
  return unread === null ? "Inbox" : `Inbox, ${unread} unread`
}

export function InboxBell({
  size = "icon",
  className,
}: {
  size?: "icon" | "icon-touch"
  className?: string
}) {
  const open = useInboxPanelStore((state) => state.open)
  const toggle = useInboxPanelStore((state) => state.toggle)
  const count = useInboxCount()
  const unread = unreadBadge(count)
  return (
    <Button
      size={size}
      data-inbox-bell=""
      aria-label={inboxBellLabel(unread)}
      aria-expanded={open}
      onClick={toggle}
      className={className}
    >
      <span className="relative grid">
        <BellIcon aria-hidden="true" className="size-4" strokeWidth={1.8} />
        <Count value={count ?? 0} tone="unread" placement="overlay" />
      </span>
    </Button>
  )
}

export function TopRowInboxBell() {
  return <InboxBell className="narrow:hidden" />
}

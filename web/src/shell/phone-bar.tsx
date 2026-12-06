import { useRef, useState } from "react"
import { Link, useRouterState } from "@tanstack/react-router"
import { MenuIcon } from "lucide-react"

import { Wordmark } from "@/components/brand/wordmark"
import { PhoneSourceTitle } from "@/datasources/source-menu"
import { useRouteSource } from "@/datasources/use-sources"

import { useCrumbs } from "./crumbs"
import { InboxBell } from "./inbox-bell"
import { PaletteButton } from "./palette-button"
import { useRouteHasPhoneHeader } from "./phone-header"
import { phoneTitle } from "./phone-title"
import { SidebarSheet } from "./sidebar-sheet"
import { useWorkspaceSubtitle } from "./workspace-switcher"

const iconButton =
  "grid size-11 flex-none place-items-center rounded-control text-foreground outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring"

export function PhoneBar({ title: pageTitle }: { title?: string } = {}) {
  const [menuOpen, setMenuOpen] = useState(false)
  const menuRef = useRef<HTMLButtonElement>(null)
  const pathname = useRouterState({
    select: (state) => state.location.pathname,
  })
  const { crumbs } = useCrumbs()
  const title = phoneTitle(pathname, crumbs, pageTitle)
  const exploreKind = pathname.startsWith("/traces/")
    ? "traces"
    : pathname.startsWith("/explore/metrics/")
      ? "metrics"
      : "logs"
  const source = useRouteSource(exploreKind).current
  const ownHeader = useRouteHasPhoneHeader()
  const workspaceName = useWorkspaceSubtitle()
  if (ownHeader) return null
  const workspaceSubtitle =
    workspaceName === null ? null : (
      <span className="max-w-full truncate text-xs leading-4 text-muted-foreground">
        {workspaceName}
      </span>
    )
  return (
    <header className="sticky top-0 z-10 hidden h-14 flex-none items-center gap-0.5 border-b bg-background px-1 narrow:flex">
      <button
        ref={menuRef}
        type="button"
        aria-label="Menu"
        aria-haspopup="dialog"
        aria-expanded={menuOpen}
        onClick={() => setMenuOpen(true)}
        className={iconButton}
      >
        <MenuIcon aria-hidden="true" className="size-5" />
      </button>
      <SidebarSheet
        open={menuOpen}
        onOpenChange={setMenuOpen}
        returnFocus={menuRef}
      />
      <div className="flex min-w-0 flex-1 items-center px-1">
        {title.kind === "wordmark" ? (
          <div className="flex min-w-0 flex-col items-start">
            <Link
              to="/"
              aria-label="/observe home"
              className="flex items-center rounded-control outline-none focus-visible:ring-2 focus-visible:ring-ring"
            >
              <Wordmark size={17} />
            </Link>
            {workspaceSubtitle}
          </div>
        ) : source ? (
          <PhoneSourceTitle
            kind={exploreKind}
            label={title.label}
            source={source}
          />
        ) : (
          <div className="flex min-w-0 flex-col">
            <span className="truncate text-base leading-5 font-semibold">
              {title.label}
            </span>
            {workspaceSubtitle}
          </div>
        )}
      </div>
      <PaletteButton variant="phone" />
      <InboxBell
        className={`${iconButton} [&_svg]:size-5`}
        badgeClassName="top-1.5 right-1 border-background"
      />
    </header>
  )
}

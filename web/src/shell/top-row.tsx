import { Breadcrumb } from "./breadcrumb"
import { useCrumbs } from "./crumbs"
import { TopRowInboxBell } from "./inbox-bell"

export function TopRow({
  setActionsHost,
  setTitleHost,
  setLeadHost,
  crumbHidden,
}: {
  setActionsHost: (element: HTMLDivElement | null) => void
  setLeadHost: (element: HTMLSpanElement | null) => void
  setTitleHost: (element: HTMLSpanElement | null) => void
  crumbHidden: boolean
}) {
  const { crumbs } = useCrumbs()
  const hidden = crumbHidden || crumbs.length === 0
  return (
    <header className="@container/top flex flex-wrap items-center justify-between gap-x-4 gap-y-1.5 px-6 py-[9px] narrow:justify-end narrow:px-4 narrow:has-[[data-slot=top-row-actions]:empty]:hidden">
      {hidden ? null : (
        <div className="flex min-w-32 flex-1 items-center gap-2 narrow:hidden">
          <span
            ref={setLeadHost}
            data-slot="top-row-lead"
            className="flex flex-none items-center empty:hidden"
          />
          <Breadcrumb setTitleHost={setTitleHost} />
        </div>
      )}
      <div
        ref={setActionsHost}
        data-slot="top-row-actions"
        className="ml-auto flex max-w-full flex-wrap items-center justify-end gap-1.5"
      />
      <TopRowInboxBell />
    </header>
  )
}

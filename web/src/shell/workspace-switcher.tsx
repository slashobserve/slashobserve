import { useQuery } from "@tanstack/react-query"
import { useRouteContext } from "@tanstack/react-router"
import { ChevronsUpDownIcon } from "lucide-react"

import { instanceQuery } from "@/api/instance"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { base, slugOf } from "@/lib/workspace-base"
import { myWorkspacesQuery, type MemberWorkspace } from "@/workspaces/queries"
import { WorkspaceList } from "@/workspaces/workspace-list"
import { WorkspaceMark } from "@/workspaces/workspace-mark"

import { RailFlyout } from "./rail-flyout"

type Switch =
  | { kind: "pending" }
  | { kind: "hidden" }
  | { kind: "single"; current: MemberWorkspace }
  | {
      kind: "multi"
      current: MemberWorkspace | undefined
      workspaces: readonly MemberWorkspace[]
      manage: boolean
    }

function useWorkspaceSwitch(workspaceBase: string): Switch {
  const { principal } = useRouteContext({ from: "/_authed" })
  const mode = useQuery({
    ...instanceQuery(),
    select: (instance) => instance.workspace_mode,
  })
  const mine = useQuery(myWorkspacesQuery())
  if (mode.isPending || mine.isPending) return { kind: "pending" }
  if (mode.data === undefined || mine.data === undefined) {
    return { kind: "hidden" }
  }
  const { workspaces } = mine.data
  if (mode.data === "single") {
    const [only] = workspaces
    return only === undefined
      ? { kind: "hidden" }
      : { kind: "single", current: only }
  }
  const slug = slugOf(workspaceBase)
  return {
    kind: "multi",
    current: workspaces.find((workspace) => workspace.slug === slug),
    workspaces,
    manage: principal.install_admin === true,
  }
}

export function useWorkspaceSubtitle(workspaceBase = base): string | null {
  const shown = useWorkspaceSwitch(workspaceBase)
  return shown.kind === "multi" ? (shown.current?.name ?? null) : null
}

export function WorkspaceSwitcher({
  workspaceBase = base,
}: {
  workspaceBase?: string
}) {
  const shown = useWorkspaceSwitch(workspaceBase)
  if (shown.kind === "pending") {
    return <div aria-hidden="true" className="h-9 narrow:h-11" />
  }
  if (shown.kind === "hidden") return null
  if (shown.kind === "single") {
    return (
      <div className="flex h-9 min-w-0 items-center gap-2.5 px-2 text-sm font-medium narrow:h-11">
        <WorkspaceMark name={shown.current.name} />
        <span className="min-w-0 flex-1 truncate">{shown.current.name}</span>
        <ChevronsUpDownIcon
          aria-hidden="true"
          className="size-4 flex-none text-muted-foreground opacity-40"
          strokeWidth={1.8}
        />
      </div>
    )
  }
  const name = shown.current?.name ?? "Workspaces"
  return (
    <DropdownMenu modal={false}>
      <DropdownMenuTrigger
        render={
          <button
            type="button"
            aria-label={`Workspace: ${name}`}
            className="flex h-9 w-full min-w-0 items-center gap-2.5 rounded-control border border-transparent px-2 text-left text-sm font-medium outline-none hover:bg-nav-active focus-visible:ring-2 focus-visible:ring-ring aria-expanded:border-border aria-expanded:bg-nav-active narrow:h-11"
          />
        }
      >
        {shown.current ? <WorkspaceMark name={shown.current.name} /> : null}
        <span className="min-w-0 flex-1 truncate">{name}</span>
        <ChevronsUpDownIcon
          aria-hidden="true"
          className="size-4 flex-none text-muted-foreground"
          strokeWidth={1.8}
        />
      </DropdownMenuTrigger>
      <DropdownMenuContent
        side="bottom"
        align="start"
        aria-label="Workspaces"
        className="w-[272px]"
      >
        <WorkspaceList
          workspaces={shown.workspaces}
          currentSlug={shown.current?.slug ?? null}
          manage={shown.manage}
        />
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export function RailWorkspaceSwitcher({
  workspaceBase = base,
}: {
  workspaceBase?: string
}) {
  const shown = useWorkspaceSwitch(workspaceBase)
  if (shown.kind !== "multi" || shown.current === undefined) return null
  return (
    <RailFlyout
      label={`Workspace: ${shown.current.name}`}
      menuLabel="Workspaces"
      icon={<WorkspaceMark name={shown.current.name} />}
      active={false}
    >
      <WorkspaceList
        workspaces={shown.workspaces}
        currentSlug={shown.current.slug}
        manage={shown.manage}
      />
    </RailFlyout>
  )
}

import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query"
import { useRouteContext } from "@tanstack/react-router"

import { api, installApi } from "@/api/client"
import { type ProblemTexts, unwrap } from "@/api/errors"
import { userKeys } from "@/api/keys"
import { instanceQuery } from "@/api/instance"
import { base, slugOf } from "@/lib/workspace-base"
import { myWorkspacesQuery } from "@/workspaces/queries"

import type { User } from "./queries"

type PersonalItems = NonNullable<User["personal_items"]>

export type PersonAction =
  "remove_from_workspace" | "deactivate" | "reactivate" | "remove"

export type PeopleScope = {
  workspace: string | null
  installActions: boolean
}

export function isDeactivated(user: User): boolean {
  return user.deactivated_at !== null
}

function installActionsFor(user: User, signedInId: string): PersonAction[] {
  if (isDeactivated(user)) return ["reactivate", "remove"]
  return user.id === signedInId ? [] : ["deactivate"]
}

export function actionsFor(
  user: User,
  signedInId: string,
  scope: PeopleScope
): PersonAction[] {
  const fromWorkspace: PersonAction[] =
    scope.workspace === null || user.id === signedInId || user.role_locked
      ? []
      : ["remove_from_workspace"]
  return scope.installActions
    ? [...fromWorkspace, ...installActionsFor(user, signedInId)]
    : fromWorkspace
}

export function usePeopleScope(workspaceBase = base): PeopleScope {
  const { principal } = useRouteContext({ from: "/_authed" })
  const slug = slugOf(workspaceBase)
  const multi =
    useQuery({
      ...instanceQuery(),
      select: (instance) => instance.workspace_mode === "multi",
    }).data === true
  const name = useQuery({
    ...myWorkspacesQuery(),
    enabled: multi && slug !== null,
    select: (mine) =>
      mine.workspaces.find((workspace) => workspace.slug === slug)?.name,
  }).data
  return {
    workspace: multi && slug !== null ? (name ?? "this workspace") : null,
    installActions: principal.install_admin === true,
  }
}

export const lifecycleProblems: ProblemTexts = {
  codes: {
    not_deactivated:
      "Someone reactivated this person. Deactivate them before removing them.",
    role_locked:
      "This membership comes from a setting or a group, and the next sign-in would add it again.",
    last_admin: "At least one active Admin must remain in this workspace.",
    workspace_deleting: "This workspace is being deleted.",
  },
  notFound: "This person no longer exists.",
}

function runAction(id: string, action: PersonAction): Promise<unknown> {
  const params = { params: { path: { id } } }
  switch (action) {
    case "remove_from_workspace":
      return api.DELETE("/users/{id}/membership", params).then(unwrap)
    case "deactivate":
      return installApi.POST("/users/{id}/deactivate", params).then(unwrap)
    case "reactivate":
      return installApi.POST("/users/{id}/reactivate", params).then(unwrap)
    case "remove":
      return installApi.DELETE("/users/{id}", params).then(unwrap)
  }
}

export function removalText(items: PersonalItems): string {
  const parts = [
    count(items.dashboards, "dashboard"),
    count(items.observations, "observation"),
    count(items.saved_searches, "saved search", "saved searches"),
  ].filter((part) => part !== null)
  if (parts.length === 0) return "Their My Dashboards is empty."
  const list =
    parts.length === 1
      ? parts[0]
      : `${parts.slice(0, -1).join(", ")} and ${parts.at(-1)}`
  return `Their My Dashboards holds ${list}, deleted with them.`
}

function count(n: number, one: string, many = `${one}s`): string | null {
  if (n === 0) return null
  return n === 1 ? `1 ${one}` : `${n} ${many}`
}

export function usePersonAction() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, action }: { id: string; action: PersonAction }) =>
      runAction(id, action),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: userKeys.list() }),
  })
}

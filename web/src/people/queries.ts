import {
  queryOptions,
  useMutation,
  useQueryClient,
} from "@tanstack/react-query"

import { api, installApi } from "@/api/client"
import { type ProblemTexts, unwrap } from "@/api/errors"
import { userKeys } from "@/api/keys"
import type { paths } from "@/api/schema.gen"
import { followCursor } from "@/lib/follow-cursor"
import { pageOffset, type PageSize } from "@/lib/paging"
import type { Role } from "@/lib/roles"

export type User =
  paths["/users"]["get"]["responses"][200]["content"]["application/json"]["users"][number]

const pageSize = 100
const maxPages = 100

function byNameThenId(a: User, b: User): number {
  return (
    a.name.localeCompare(b.name, undefined, { sensitivity: "base" }) ||
    a.email.localeCompare(b.email, undefined, { sensitivity: "base" }) ||
    a.id.localeCompare(b.id)
  )
}

async function fetchAllUsers(signal: AbortSignal): Promise<User[]> {
  const users = await followCursor(
    (cursor) =>
      api
        .GET("/users", {
          params: {
            query: {
              limit: pageSize,
              ...(cursor === undefined ? {} : { cursor }),
            },
          },
          signal,
        })
        .then(unwrap)
        .then((page) => ({
          items: page.users,
          next: page.next_cursor ?? null,
        })),
    maxPages
  )
  return users.sort(byNameThenId)
}

export function usersQuery() {
  return queryOptions({
    queryKey: userKeys.list(),
    queryFn: ({ signal }) => fetchAllUsers(signal),
    staleTime: 30_000,
    refetchInterval: 60_000,
  })
}

export function usersPageQuery(page: number, pageSize: PageSize) {
  return queryOptions({
    queryKey: userKeys.page(page, pageSize),
    queryFn: ({ signal }) =>
      api
        .GET("/users", {
          params: {
            query: { limit: pageSize, offset: pageOffset(page, pageSize) },
          },
          signal,
        })
        .then(unwrap),
    staleTime: 30_000,
    refetchInterval: 60_000,
    placeholderData: (previous) => previous,
  })
}

export function useSignOutEverywhere(signedInUserId: string) {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: (id: string) =>
      installApi
        .DELETE("/users/{id}/sessions", { params: { path: { id } } })
        .then(unwrap),
    onSettled: (_data, _error, id) =>
      id === signedInUserId
        ? undefined
        : queryClient.invalidateQueries({ queryKey: userKeys.list() }),
  })
}

export function useSetRole() {
  const queryClient = useQueryClient()
  return useMutation({
    mutationFn: ({ id, role }: { id: string; role: Role }) =>
      api
        .PATCH("/users/{id}", {
          params: { path: { id } },
          body: { role },
        })
        .then(unwrap),
    onSettled: () =>
      queryClient.invalidateQueries({ queryKey: userKeys.list() }),
  })
}

export const setRoleProblems: ProblemTexts = {
  codes: { last_admin: "At least one Admin must remain." },
  notFound: "This person no longer exists.",
}

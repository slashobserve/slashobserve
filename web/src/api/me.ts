import { queryOptions, useQuery } from "@tanstack/react-query"

import { api } from "@/api/client"
import { unwrap } from "@/api/errors"
import { meKeys } from "@/api/keys"
import type { paths } from "@/api/schema.gen"

type Me = paths["/me"]["get"]["responses"][200]["content"]["application/json"]

export type ServerOffers = Pick<Me, "builtin_agent" | "studio">

export const everythingOffered: ServerOffers = {
  builtin_agent: true,
  studio: true,
}

export function studioName(studio: boolean): string {
  return studio ? "Agent Studio" : "Agents"
}

export function meQuery() {
  return queryOptions({
    queryKey: meKeys.current(),
    queryFn: ({ signal }) => api.GET("/me", { signal }).then(unwrap),
    staleTime: Infinity,
  })
}

export function useServerOffers(): ServerOffers {
  const me = useQuery(meQuery()).data
  return me === undefined
    ? everythingOffered
    : { builtin_agent: me.builtin_agent, studio: me.studio }
}

import { createContext } from "react"
import { useQuery } from "@tanstack/react-query"
import { useMatches } from "@tanstack/react-router"

import { meQuery, studioName } from "@/api/me"

import type { NavPath } from "./nav"

export type Crumb = {
  label: string
  to?: NavPath | "/ask" | "/import" | "/chats"
}

type CrumbParams = Record<string, string | undefined>

declare module "@tanstack/react-router" {
  interface StaticDataRouteOption {
    crumbs?: Crumb[] | ((params: CrumbParams) => Crumb[])
    pageTitle?: boolean
    phoneHeader?: boolean
  }
}

type RouteCrumbs = { crumbs: Crumb[]; pageTitle: boolean }

export function useCrumbs(): RouteCrumbs {
  const studio =
    useQuery({ ...meQuery(), enabled: false }).data?.studio !== false
  const shown = useMatches({
    select: (matches): RouteCrumbs => {
      const match = matches.findLast((candidate) => candidate.staticData.crumbs)
      if (match === undefined) return { crumbs: [], pageTitle: false }
      const { crumbs } = match.staticData
      return {
        crumbs:
          typeof crumbs === "function" ? crumbs(match.params) : (crumbs ?? []),
        pageTitle: match.staticData.pageTitle ?? false,
      }
    },
  })
  return {
    crumbs: shown.crumbs.map((crumb) =>
      crumb.label === studioName(true)
        ? { ...crumb, label: studioName(studio) }
        : crumb
    ),
    pageTitle: shown.pageTitle,
  }
}

export const HideCrumbContext = createContext<(hidden: boolean) => void>(
  () => undefined
)

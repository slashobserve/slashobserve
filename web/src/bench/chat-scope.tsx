import { useRouteContext } from "@tanstack/react-router"
import { toast } from "sonner"

import { loadProblemText } from "@/api/errors"
import type { components } from "@/api/schema.gen"
import { agentZone } from "@/lib/time"

import { useSetChatScope } from "./queries"
import { draftOf, scopeInputOf } from "./scope"
import { ReplayBanner, ScopeBar } from "./scope-bar"

export function ChatScope({
  chatId,
  scope,
  editable,
}: {
  chatId: string
  scope: components["schemas"]["Scope"] | null
  editable: boolean
}) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const save = useSetChatScope(chatId)
  const saved = draftOf(scope, agentZone(undefined))
  const shown = save.isPending
    ? draftOf(
        {
          from: save.variables.from ?? null,
          to: save.variables.to ?? null,
          time_zone: save.variables.time_zone ?? null,
          as_of: save.variables.as_of ?? null,
          datasource_uids: save.variables.datasource_uids ?? [],
          services: save.variables.services ?? [],
        },
        saved.timeZone
      )
    : saved
  const bar = {
    value: shown,
    editable,
    pending: save.isPending,
    onChange: (next: typeof shown) =>
      save.mutate(scopeInputOf(next), {
        onError: (error) =>
          toast.error(`Could not change the scope. ${loadProblemText(error)}`),
      }),
  }
  return (
    <>
      <div className="px-6 pt-2.5 pb-2 narrow:px-4 narrow:pt-[9px] narrow:pb-[17px]">
        <div className="mx-auto w-full max-w-[820px]">
          <ScopeBar
            {...bar}
            admin={principal.role === "admin"}
            banner={false}
          />
        </div>
      </div>
      <ReplayBanner
        {...bar}
        className="mb-3 rounded-none px-6 py-2.5 narrow:px-4"
      />
    </>
  )
}

import { useState } from "react"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { useNavigate, useRouteContext } from "@tanstack/react-router"

import { ScopeBar } from "@/bench/scope-bar"
import { draftOf, turnScopeOf, type ScopeDraft } from "@/bench/scope"
import { StartSignals, useStartFromHome } from "@/bench/start-signals"
import { agentZone } from "@/lib/time"

import { Button } from "@/components/ui/button"
import { Composer } from "@/conversation/composer"
import { ungated } from "@/conversation/delivery"
import { useComposer } from "@/conversation/use-composer"
import { latestDashboardQuery } from "@/dashboards/queries"
import { DashboardsSection } from "@/home/dashboards-section"
import { noDatasourcePlaceholder, useNoDatasource } from "@/home/no-datasources"
import { askLink } from "@/lib/links"
import { SavedPrompts } from "@/prompts/saved-prompts"
import { dashboardTitlesQuery } from "@/shell/palette-queries"

import { useOpenSentTurn } from "./open-sent"
import { composerPlaceholder } from "./prompt-length"
import { RecentChats } from "./recent-chats"
import { useExamples } from "./use-examples"

type Props = {
  initialPrompt?: string | undefined
  dashboardId?: string | undefined
}

function HomeComposer({
  initialPrompt,
  about,
  scope,
  disabled,
  onRemoveDashboard,
}: {
  initialPrompt?: string | undefined
  about: { id: string; title: string } | undefined
  scope: ScopeDraft
  disabled: boolean
  onRemoveDashboard: () => void
}) {
  const noDatasource = useNoDatasource()
  const model = useComposer({
    subject: about === undefined ? null : { kind: "dashboard", id: about.id },
    place: { kind: "chat", chatId: null },
    scope: turnScopeOf(scope),
    gate: ungated,
    initialText: initialPrompt,
    onSent: useOpenSentTurn(),
  })
  return (
    <Composer
      model={model}
      layout="page"
      rows={3}
      disabled={disabled || noDatasource}
      contextChips={
        about === undefined
          ? []
          : [
              {
                id: "dashboard",
                label: about.title,
                onRemove: onRemoveDashboard,
              },
            ]
      }
      placeholder={noDatasource ? noDatasourcePlaceholder : composerPlaceholder}
      autoFocus
      promptPicker
    />
  )
}

export function ChatHome({ initialPrompt, dashboardId }: Props) {
  const { principal } = useRouteContext({ from: "/_authed" })
  const [scope, setScope] = useState(() => draftOf(null, agentZone(undefined)))
  const { examples, agentReady, agentOff } = useExamples()
  const noDatasource = useNoDatasource()
  const dashboards = useQuery(dashboardTitlesQuery())
  const queryClient = useQueryClient()
  const { chooseExample, pending } = useStartFromHome(scope)
  const navigate = useNavigate()

  const listed = dashboards.data?.find(
    (dashboard) => dashboard.id === dashboardId
  )
  const lookup = useQuery({
    ...latestDashboardQuery(queryClient, dashboardId ?? ""),
    enabled:
      dashboardId !== undefined &&
      !dashboards.isPending &&
      listed === undefined,
    retry: false,
  })
  const found =
    listed ??
    (lookup.data === undefined
      ? undefined
      : {
          id: lookup.data.dashboard.id,
          title: lookup.data.dashboard.title,
          canComment: lookup.data.dashboard.permissions.comment,
        })
  const about = found?.canComment === true ? found : undefined
  const unaskable = found?.canComment === false ? found : undefined
  const resolving =
    dashboardId !== undefined &&
    found === undefined &&
    (dashboards.isPending || lookup.isLoading)

  return (
    <div className="flex min-h-full flex-col items-center justify-center gap-3.5 pt-10 pb-20">
      <h1 className="mb-1.5 text-center text-[26px] font-semibold tracking-[-0.01em]">
        What do you want to see?
      </h1>
      {agentOff ? <DashboardsSection /> : null}
      <div className="flex w-full max-w-[720px] flex-col gap-2 min-[1800px]:max-w-[960px]">
        <ScopeBar
          value={scope}
          onChange={setScope}
          editable
          admin={principal.role === "admin"}
        />
        <HomeComposer
          key={initialPrompt ?? ""}
          initialPrompt={initialPrompt}
          about={about}
          scope={scope}
          disabled={resolving}
          onRemoveDashboard={() =>
            void navigate({ ...askLink(initialPrompt ?? ""), replace: true })
          }
        />
        {unaskable === undefined ? null : (
          <p className="mt-1.5 text-center text-xs text-muted-foreground">
            You cannot ask about {unaskable.title}, because you cannot comment
            on it; this message asks without it.
          </p>
        )}
      </div>
      {agentReady && !noDatasource ? (
        <StartSignals
          scope={scope}
          admin={principal.role === "admin"}
          examples={
            examples.length === 0 ? null : (
              <div
                role="group"
                aria-label="Example prompts"
                className="flex max-w-[720px] flex-wrap justify-center gap-2 min-[1800px]:max-w-[960px]"
              >
                {examples.map((example) => (
                  <Button
                    key={example.label}
                    type="button"
                    variant="outline"
                    className="font-normal text-muted-foreground"
                    disabled={pending}
                    onClick={() => chooseExample(example)}
                  >
                    {example.label}
                  </Button>
                ))}
              </div>
            )
          }
        />
      ) : null}
      {agentReady ? <DashboardsSection /> : null}
      <SavedPrompts />
      <RecentChats />
    </div>
  )
}

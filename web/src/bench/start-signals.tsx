import type { ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import { toast } from "sonner"

import type { components } from "@/api/schema.gen"
import { useOpenSent } from "@/chat/open-sent"
import type { Example } from "@/chat/examples"
import { Button } from "@/components/ui/button"
import { askLink } from "@/lib/links"
import {
  describeSubmitError,
  useCreateObserveRequest,
  useCreatePending,
} from "@/observe/queries"

import { signalChangesQuery, suggestionsQuery } from "./queries"
import { turnScopeOf, windowText, type ScopeDraft } from "./scope"
import {
  clockText,
  liveSignalWindow,
  movePrompts,
  moveText,
  suggestionStart,
} from "./start-model"

type Suggested =
  components["schemas"]["SuggestedQuestions"]["suggestions"][number]

export function useStartFromHome(scope: ScopeDraft) {
  const create = useCreateObserveRequest()
  const openSent = useOpenSent()
  const navigate = useNavigate()
  const pending = useCreatePending()

  async function start(kind: "ask" | "investigate", prompt: string) {
    try {
      const request = await create.mutateAsync({
        prompt,
        kind,
        ...turnScopeOf(scope),
      })
      await openSent(request, "chat")
    } catch (cause) {
      toast.error(describeSubmitError(cause).message)
    }
  }

  function fill(prompt: string, dashboardId: string) {
    void navigate(askLink(prompt, dashboardId))
  }

  function chooseExample(example: Example) {
    if (example.dashboardId === undefined) void start("ask", example.prompt)
    else fill(example.prompt, example.dashboardId)
  }

  function chooseSuggestion(suggestion: Suggested) {
    const next = suggestionStart(suggestion)
    if (next.kind === "revise") fill(next.prompt, next.dashboardId)
    else void start(next.kind, next.prompt)
  }

  return { start, chooseExample, chooseSuggestion, pending }
}

const kindWords = { ask: null, investigate: "Investigate", revise: "Change" }

export function StartSignals({
  scope,
  examples,
}: {
  scope: ScopeDraft
  examples: ReactNode
}) {
  const window = liveSignalWindow(scope)
  const params = {
    ...(window === null ? {} : { window }),
    services: scope.services,
    datasources: scope.datasourceUids,
    tz: scope.timeZone,
  }
  const suggested = useQuery({
    ...suggestionsQuery(params),
    enabled: window !== null,
  })
  const changed = useQuery({
    ...signalChangesQuery(params),
    enabled: window !== null,
  })
  const { start, chooseSuggestion, pending } = useStartFromHome(scope)
  const suggestions = window === null ? [] : (suggested.data?.suggestions ?? [])
  const moves = window === null ? [] : (changed.data?.moves ?? [])

  return (
    <>
      {suggestions.length === 0 ? (
        examples
      ) : (
        <div
          role="group"
          aria-label="Suggested questions"
          className="flex max-w-[720px] flex-wrap justify-center gap-2 min-[1800px]:max-w-[960px]"
        >
          {suggestions.map((suggestion) => {
            const word = kindWords[suggestion.kind]
            return (
              <Button
                key={`${suggestion.kind}:${suggestion.text}`}
                type="button"
                variant="outline"
                className="h-auto min-h-8 py-1.5 font-normal whitespace-normal text-muted-foreground narrow:min-h-11"
                disabled={pending}
                onClick={() => chooseSuggestion(suggestion)}
              >
                {word === null ? null : (
                  <span className="font-medium text-foreground">{word}</span>
                )}
                {word === null ? null : " "}
                {suggestion.text}
              </Button>
            )
          })}
        </div>
      )}
      {moves.length === 0 ? null : (
        <section
          aria-label="What changed"
          className="flex w-full max-w-[720px] flex-col gap-1.5 min-[1800px]:max-w-[960px]"
        >
          <h2 className="text-xs text-muted-foreground">
            What changed · {windowText(scope)} against the window before
          </h2>
          <ul className="flex flex-col divide-y rounded-card border">
            {moves.map((move) => {
              const prompts = movePrompts(move, scope.timeZone)
              return (
                <li
                  key={`${move.datasource}:${move.service}:${move.measure}`}
                  className="flex flex-wrap items-center gap-x-3 gap-y-1.5 px-3 py-2 text-[13px]"
                >
                  <span className="font-medium wrap-anywhere">
                    {move.service}
                  </span>
                  <span className="text-muted-foreground">
                    {moveText(move)}
                    {move.since === undefined
                      ? null
                      : ` since ${clockText(move.since, scope.timeZone)}`}
                  </span>
                  <span className="ml-auto flex gap-1.5">
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      className="narrow:h-11"
                      aria-label={`Investigate: ${prompts.investigate}`}
                      disabled={pending}
                      onClick={() =>
                        void start("investigate", prompts.investigate)
                      }
                    >
                      Investigate
                    </Button>
                    <Button
                      type="button"
                      variant="ghost"
                      size="sm"
                      className="narrow:h-11"
                      aria-label={`Ask: ${prompts.ask}`}
                      disabled={pending}
                      onClick={() => void start("ask", prompts.ask)}
                    >
                      Ask
                    </Button>
                  </span>
                </li>
              )
            })}
          </ul>
        </section>
      )}
    </>
  )
}

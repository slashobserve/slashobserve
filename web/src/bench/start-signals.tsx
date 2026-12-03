import type { ReactNode } from "react"
import { queryOptions, useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import { toast } from "sonner"

import { api } from "@/api/client"
import { unwrap } from "@/api/errors"
import type { SignalParams } from "@/api/keys"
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
import { turnScopeOf, type ScopeDraft } from "./scope"
import {
  changedHeading,
  clockText,
  movePrompts,
  moveText,
  signalQueryOf,
  signalReadOf,
  suggestedCaption,
  suggestionStart,
  suggestionWord,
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

// A replay keys its reads by as_of, so live and replayed answers never share a cache entry, and leaves out limit, whose server defaults are the live reads' limits.
function replayedSuggestions(params: SignalParams, asOf: string) {
  const keyed = { ...params, asOf }
  return queryOptions({
    ...suggestionsQuery(keyed),
    queryFn: ({ signal }) =>
      api
        .GET("/signals/suggestions", {
          params: {
            query: {
              ...signalQueryOf(params, asOf),
              ...(params.tz === undefined ? {} : { tz: params.tz }),
            },
          },
          signal,
        })
        .then(unwrap),
  })
}

function replayedChanges(params: SignalParams, asOf: string) {
  const keyed = { ...params, asOf }
  return queryOptions({
    ...signalChangesQuery(keyed),
    queryFn: ({ signal }) =>
      api
        .GET("/signals/changed", {
          params: { query: signalQueryOf(params, asOf) },
          signal,
        })
        .then(unwrap),
    refetchInterval: false,
  })
}

export function useScopeSuggestions(
  scope: ScopeDraft,
  admin: boolean,
  wanted = true
): Suggested[] {
  const read = signalReadOf(scope, admin)
  const live = suggestionsQuery(read?.params ?? {})
  const suggested = useQuery({
    ...(read === null || read.asOf === null
      ? live
      : replayedSuggestions(read.params, read.asOf)),
    enabled: wanted && read !== null,
  })
  return !wanted || read === null ? [] : (suggested.data?.suggestions ?? [])
}

export function SuggestionText({ suggestion }: { suggestion: Suggested }) {
  const word = suggestionWord(suggestion)
  return (
    <>
      {word === null ? null : (
        <span className="font-medium text-foreground">{word}</span>
      )}
      {word === null ? null : " "}
      {suggestion.text}
    </>
  )
}

export function StartSignals({
  scope,
  admin,
  examples,
}: {
  scope: ScopeDraft
  admin: boolean
  examples: ReactNode
}) {
  const read = signalReadOf(scope, admin)
  const live = signalChangesQuery(read?.params ?? {})
  const changed = useQuery({
    ...(read === null || read.asOf === null
      ? live
      : replayedChanges(read.params, read.asOf)),
    enabled: read !== null,
  })
  const suggestions = useScopeSuggestions(scope, admin)
  const { start, chooseSuggestion, pending } = useStartFromHome(scope)
  const moves = read === null ? [] : (changed.data?.moves ?? [])
  const caption = suggestedCaption(scope)

  return (
    <>
      {suggestions.length === 0 ? (
        examples
      ) : (
        <div className="flex max-w-[720px] flex-col items-center gap-1.5 min-[1800px]:max-w-[960px]">
          {caption === null ? null : (
            <p className="text-xs text-muted-foreground">{caption}</p>
          )}
          <div
            role="group"
            aria-label={caption ?? "Suggested questions"}
            className="flex flex-wrap justify-center gap-2"
          >
            {suggestions.map((suggestion) => (
              <Button
                key={`${suggestion.kind}:${suggestion.text}`}
                type="button"
                variant="outline"
                className="h-auto min-h-8 py-1.5 font-normal whitespace-normal text-muted-foreground narrow:min-h-11"
                disabled={pending}
                onClick={() => chooseSuggestion(suggestion)}
              >
                <SuggestionText suggestion={suggestion} />
              </Button>
            ))}
          </div>
        </div>
      )}
      {moves.length === 0 ? null : (
        <section
          aria-label="What changed"
          className="flex w-full max-w-[720px] flex-col gap-1.5 min-[1800px]:max-w-[960px]"
        >
          <h2 className="text-xs text-muted-foreground">
            {changedHeading(scope)}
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

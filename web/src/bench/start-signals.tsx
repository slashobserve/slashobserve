import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { useNavigate } from "@tanstack/react-router"
import {
  ChevronRightIcon,
  PanelsTopLeftIcon,
  SearchIcon,
  TargetIcon,
} from "lucide-react"
import { toast } from "sonner"

import type { components } from "@/api/schema.gen"
import { useOpenSent } from "@/chat/open-sent"
import type { Example } from "@/chat/examples"
import { useViewportWidth } from "@/activity/activity-store"
import { useDatasources } from "@/datasources/queries"
import { askLink } from "@/lib/links"
import { useNarrow } from "@/lib/use-narrow"
import { useSidebarStore } from "@/shell/sidebar-store"
import { useFoldedByWidth } from "@/shell/use-folded"
import {
  describeSubmitError,
  useCreateObserveRequest,
  useCreatePending,
} from "@/observe/queries"

import { signalChangesQuery, suggestionsQuery } from "./queries"
import { turnScopeOf, type ScopeDraft } from "./scope"
import { railDocks, shownSidebarWidth } from "./evidence-rail-model"
import { MoveCard, StartRail } from "./start-rail"
import {
  changedCaption,
  signalReadOf,
  startKindWords,
  suggestedCaption,
  suggestionStart,
  type StartKind,
} from "./start-model"

type Suggested =
  components["schemas"]["SuggestedQuestions"]["suggestions"][number]

function useStartFromHome(scope: ScopeDraft) {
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
    void navigate(askLink(prompt, dashboardId, "revise"))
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

export function useScopeSuggestions(
  scope: ScopeDraft,
  admin: boolean,
  wanted = true
): Suggested[] {
  const read = signalReadOf(scope, admin)
  const suggested = useQuery({
    ...suggestionsQuery(read ?? {}),
    enabled: wanted && read !== null,
  })
  return !wanted || read === null ? [] : (suggested.data?.suggestions ?? [])
}

const kindIcons = {
  ask: SearchIcon,
  investigate: TargetIcon,
  revise: PanelsTopLeftIcon,
} satisfies Record<StartKind, unknown>

function KindIcon({
  kind,
  className,
}: {
  kind: StartKind
  className?: string
}) {
  const Icon = kindIcons[kind]
  return <Icon aria-hidden="true" className={className ?? "size-3"} />
}

function KindChip({ kind }: { kind: StartKind }) {
  return (
    <span className="inline-flex h-[22px] min-w-24 flex-none items-center justify-center gap-1 rounded-chip bg-muted px-1.5 text-xs text-muted-foreground">
      <KindIcon kind={kind} />
      {startKindWords[kind]}
    </span>
  )
}

type StartRow = {
  key: string
  kind: StartKind
  text: string
  onChoose: () => void
}

function StartRows({
  heading,
  caption,
  label,
  rows,
  disabled,
}: {
  heading: string
  caption: string | null
  label: string
  rows: readonly StartRow[]
  disabled: boolean
}) {
  const headingId = useId()
  return (
    <section aria-labelledby={headingId} className="flex flex-col gap-1">
      <p className="flex flex-wrap items-baseline gap-x-2 px-3 narrow:px-0">
        <span id={headingId} className="text-[13px] font-medium">
          {heading}
        </span>
        {caption === null ? null : (
          <span className="text-xs text-muted-foreground">{caption}</span>
        )}
      </p>
      <ul
        role="group"
        aria-label={label}
        className="flex flex-col gap-1 narrow:gap-0"
      >
        {rows.map((row) => (
          <li key={row.key} className="narrow:border-b">
            <button
              type="button"
              disabled={disabled}
              onClick={row.onChoose}
              className="flex min-h-11 w-full items-center gap-3 rounded-control px-3 py-2 text-left text-sm outline-none hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring disabled:opacity-60 narrow:min-h-[52px] narrow:rounded-none narrow:px-0 narrow:hover:bg-transparent"
            >
              <KindChip kind={row.kind} />
              <span className="min-w-0 flex-1 wrap-anywhere">{row.text}</span>
              <ChevronRightIcon
                aria-hidden="true"
                className="size-4 flex-none text-muted-foreground"
              />
            </button>
          </li>
        ))}
      </ul>
    </section>
  )
}

function useRailFits(): boolean {
  const viewport = useViewportWidth()
  const folded = useFoldedByWidth()
  const width = useSidebarStore((state) => state.width)
  const collapsed = useSidebarStore((state) => state.collapsed)
  return railDocks(viewport, shownSidebarWidth({ width, collapsed, folded }))
}

export function StartSignals({
  scope,
  admin,
  examples,
  railCovered = false,
  onUncoverRail,
}: {
  scope: ScopeDraft
  admin: boolean
  examples: readonly Example[]
  railCovered?: boolean
  onUncoverRail?: () => void
}) {
  const read = signalReadOf(scope, admin)
  const changed = useQuery({
    ...signalChangesQuery(read ?? {}),
    enabled: read !== null,
  })
  const suggestions = useScopeSuggestions(scope, admin)
  const { start, chooseExample, chooseSuggestion, pending } =
    useStartFromHome(scope)
  const datasources = useDatasources().data ?? []
  const narrow = useNarrow()
  const docks = useRailFits()
  const [railClosed, setRailClosed] = useState(false)
  const moves = read === null ? [] : (changed.data?.moves ?? [])
  const names = (changed.data?.read ?? []).map(
    (entry) =>
      datasources.find((datasource) => datasource.uid === entry.datasource)
        ?.name ?? entry.datasource
  )
  const caption =
    read === null
      ? ""
      : changedCaption(scope, names, changed.data?.refresh_seconds ?? 300)
  const heading = narrow
    ? "Start from what is happening"
    : "Suggested for this scope"

  const rows: StartRow[] =
    suggestions.length > 0
      ? suggestions.map((suggestion) => ({
          key: `${suggestion.kind}:${suggestion.text}`,
          kind: suggestionStart(suggestion).kind,
          text: suggestion.text,
          onChoose: () => chooseSuggestion(suggestion),
        }))
      : examples.map((example) => ({
          key: example.label,
          kind: example.dashboardId === undefined ? "ask" : "revise",
          text: example.label,
          onChoose: () => chooseExample(example),
        }))

  return (
    <>
      {rows.length === 0 ? null : (
        <StartRows
          heading={suggestions.length > 0 ? heading : "Try one of these"}
          caption={
            suggestions.length > 0 && !narrow ? suggestedCaption(scope) : null
          }
          label={
            suggestions.length > 0 ? "Suggested questions" : "Example prompts"
          }
          rows={rows}
          disabled={pending}
        />
      )}
      {read !== null && docks ? (
        <StartRail
          scope={scope}
          moves={moves}
          caption={caption}
          reading={changed.isPending}
          pending={pending}
          closed={railClosed}
          covered={railCovered}
          onStart={(kind, prompt) => void start(kind, prompt)}
          onClosedChange={setRailClosed}
          onUncover={() => onUncoverRail?.()}
        />
      ) : null}
      {(docks && !railClosed) || moves.length === 0 ? null : (
        <section aria-label="What changed" className="flex flex-col gap-1.5">
          <p className="flex flex-col gap-0.5 px-3 narrow:px-0">
            <span className="text-[13px] font-medium">What changed</span>
            <span className="text-xs text-muted-foreground">{caption}</span>
          </p>
          <ul className="flex flex-col divide-y rounded-card border">
            {moves.map((move) => (
              <li
                key={`${move.datasource}:${move.service}:${move.measure}`}
                className="px-3 py-3"
              >
                <MoveCard
                  move={move}
                  zone={scope.timeZone}
                  pending={pending}
                  onStart={(kind, prompt) => void start(kind, prompt)}
                />
              </li>
            ))}
          </ul>
        </section>
      )}
    </>
  )
}

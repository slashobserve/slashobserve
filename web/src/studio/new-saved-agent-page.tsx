import { useEffect, useRef, useState } from "react"
import { useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"

import { problemText } from "@/api/errors"
import { savedAgentKeys } from "@/api/keys"
import { AgentMark } from "@/components/agent-mark"
import { ComposerDock } from "@/components/composer-dock"
import { PageHeader } from "@/components/page-header"
import { Button } from "@/components/ui/button"

import { DescribeComposer } from "./describe-composer"
import { DescribeStarters } from "./describe-starters"
import { changedLine } from "./describe-state"
import { DraftPanel } from "./draft-panel"
import { createBody, extrasOfDraft, formOfDraft } from "./form-state"
import {
  savedAgentProblems,
  useCreateSavedAgent,
  type SavedAgentDraft,
} from "./queries"
import { SavedAgentStatus, savedAgentLink } from "./state"
import { useDescribe, type Existing } from "./use-describe"

function ExistingAgents({
  existing,
  pending,
  onBuildNew,
}: {
  existing: Existing
  pending: boolean
  onBuildNew: () => void
}) {
  return (
    <section
      aria-label="Saved agents that already watch this"
      className="flex flex-col gap-3 rounded-card border p-4"
    >
      <div className="flex flex-col gap-1">
        <h2 className="text-base font-semibold">
          {existing.agents.length === 1
            ? "A saved agent already watches this"
            : "Saved agents already watch this"}
        </h2>
        <p className="text-13 text-muted-foreground">
          No new draft was made, because one of these has the same{" "}
          {existing.agents.some((a) => a.trigger_kind === "rule")
            ? "rule"
            : "events"}{" "}
          on the same datasources.
        </p>
      </div>
      <ul className="flex flex-col gap-2">
        {existing.agents.map((agent) => (
          <li
            key={agent.id}
            className="flex flex-wrap items-center justify-between gap-2"
          >
            <Link
              {...savedAgentLink(agent.id)}
              className="text-13 font-medium wrap-anywhere no-underline hover:underline"
            >
              {agent.name}
            </Link>
            <SavedAgentStatus state={agent.state} />
          </li>
        ))}
      </ul>
      <div className="flex justify-end">
        <Button variant="outline" disabled={pending} onClick={onBuildNew}>
          Build a new one anyway
        </Button>
      </div>
    </section>
  )
}

function Request({ text }: { text: string }) {
  return (
    <p className="max-w-[60ch] self-end rounded-card bg-muted px-3 py-2 text-13 whitespace-pre-wrap">
      {text}
    </p>
  )
}

function ObserverSays({ children }: { children: string }) {
  return (
    <div className="flex items-start gap-2.5">
      <AgentMark variant="tile" />
      <div className="flex min-w-0 flex-col gap-0.5 text-13">
        <span className="font-semibold">Observer</span>
        <p className="wrap-anywhere">{children}</p>
      </div>
    </div>
  )
}

function replyText(draft: SavedAgentDraft, first: boolean): string {
  if (first) return `Drafted ${draft.name}.`
  const changed = changedLine(draft)
  return changed === ""
    ? `Made draft ${draft.number}.`
    : `Made draft ${draft.number}. ${changed}.`
}

export function NewSavedAgentPage() {
  const session = useDescribe()
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const create = useCreateSavedAgent()
  const [saveProblem, setSaveProblem] = useState<string | null>(null)
  const [seed, setSeed] = useState({ text: "", count: 0 })
  const [handed, setHanded] = useState<string | null>(
    () =>
      queryClient.getQueryData<string>(savedAgentKeys.requestHandoff) ?? null
  )
  const asked = useRef(false)
  const { turns, latest, existing } = session

  useEffect(() => {
    if (handed === null || asked.current) return
    asked.current = true
    queryClient.removeQueries({ queryKey: savedAgentKeys.requestHandoff })
    const text = handed
    void session.ask(text).then((drafted) => {
      setHanded(null)
      if (!drafted) setSeed((current) => ({ text, count: current.count + 1 }))
    })
  }, [handed, queryClient, session])

  function save(draft: SavedAgentDraft) {
    setSaveProblem(null)
    create.mutate(createBody(formOfDraft(draft), extrasOfDraft(draft)), {
      onSuccess: (saved) =>
        void navigate({
          to: "/agents/saved/$savedAgentId",
          params: { savedAgentId: saved.id },
          search: { tab: "setup" },
        }),
      onError: (error) =>
        setSaveProblem(problemText(error, savedAgentProblems)),
    })
  }

  const fresh =
    turns.length === 0 &&
    existing === null &&
    handed === null &&
    !session.pending

  return (
    <>
      <PageHeader title="New agent" />
      <div className="flex min-h-full w-full flex-col items-center">
        <div className="flex w-full max-w-[820px] flex-1 flex-col gap-5 pb-8">
          {fresh ? (
            <>
              <h2 className="pt-[38px] text-[28px] font-semibold tracking-[-0.01em] narrow:pt-3 narrow:text-[24px]">
                What should it watch?
              </h2>
              <DescribeStarters
                onPick={(text) =>
                  setSeed((current) => ({ text, count: current.count + 1 }))
                }
              />
            </>
          ) : null}
          {turns.map((turn, index) => (
            <div key={turn.draft.number} className="flex flex-col gap-3">
              <Request text={turn.request} />
              <ObserverSays>{replyText(turn.draft, index === 0)}</ObserverSays>
            </div>
          ))}
          {existing === null ? null : (
            <>
              <Request text={existing.request} />
              <ExistingAgents
                existing={existing}
                pending={session.pending}
                onBuildNew={() => void session.buildNew()}
              />
            </>
          )}
          {handed === null ? null : <Request text={handed} />}
          <DraftPanel
            draft={latest}
            drafting={session.pending}
            saving={create.isPending}
            problem={saveProblem}
            onSave={() => {
              if (latest !== null) save(latest)
            }}
            onDiscard={() => {
              setSaveProblem(null)
              session.discard()
            }}
          />
          {session.pending ? (
            <p role="status" className="text-13 text-muted-foreground">
              Observer is drafting the agent.
            </p>
          ) : null}
        </div>
        <ComposerDock>
          <DescribeComposer
            key={seed.count}
            initialText={seed.text}
            revising={latest !== null}
            pending={session.pending || create.isPending}
            problem={session.problem}
            onSend={(request) => {
              setSaveProblem(null)
              return session.ask(request)
            }}
          />
        </ComposerDock>
      </div>
    </>
  )
}

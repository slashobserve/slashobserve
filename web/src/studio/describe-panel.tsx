import { useState, type ReactNode } from "react"
import { Link, useNavigate } from "@tanstack/react-router"

import { problemText } from "@/api/errors"
import { Button } from "@/components/ui/button"

import { DescribeComposer } from "./describe-composer"
import { DraftCard } from "./draft-card"
import { createBody, extrasOfDraft, formOfDraft } from "./form-state"
import {
  savedAgentProblems,
  useCreateSavedAgent,
  type SavedAgentDraft,
} from "./queries"
import type { DescribeSession, Existing } from "./use-describe"
import { SavedAgentStatus, savedAgentLink } from "./state"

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

type Props = {
  session: DescribeSession
  intro?: ReactNode
  examples?: boolean
  asking?: string | null
  restoredText?: string
  onEdit: (draft: SavedAgentDraft) => void
}

export function DescribePanel({
  session,
  intro,
  examples = false,
  asking = null,
  restoredText = "",
  onEdit,
}: Props) {
  const navigate = useNavigate()
  const create = useCreateSavedAgent()
  const [saveProblem, setSaveProblem] = useState<string | null>(null)
  const { turns, latest, existing } = session

  function save(draft: SavedAgentDraft) {
    setSaveProblem(null)
    create.mutate(createBody(formOfDraft(draft), extrasOfDraft(draft)), {
      onSuccess: (saved) =>
        void navigate({
          to: "/agents/saved/$savedAgentId",
          params: { savedAgentId: saved.id },
        }),
      onError: (error) =>
        setSaveProblem(problemText(error, savedAgentProblems)),
    })
  }

  return (
    <div className="flex max-w-3xl flex-col gap-4">
      {intro === undefined || turns.length > 0 ? null : intro}
      {turns.map((turn) => (
        <div key={turn.draft.number} className="flex flex-col gap-3">
          <p className="max-w-[60ch] self-end rounded-card bg-muted px-3 py-2 text-13 whitespace-pre-wrap">
            {turn.request}
          </p>
          {turn.draft === latest ? (
            <DraftCard
              draft={turn.draft}
              saving={create.isPending}
              problem={saveProblem}
              onSave={() => save(turn.draft)}
              onEdit={() => onEdit(turn.draft)}
              onDiscard={() => {
                setSaveProblem(null)
                session.discard()
              }}
            />
          ) : (
            <p className="text-13 text-muted-foreground">
              Draft {turn.draft.number}: {turn.draft.name}
            </p>
          )}
        </div>
      ))}
      {existing === null ? null : (
        <>
          <p className="max-w-[60ch] self-end rounded-card bg-muted px-3 py-2 text-13 whitespace-pre-wrap">
            {existing.request}
          </p>
          <ExistingAgents
            existing={existing}
            pending={session.pending}
            onBuildNew={() => void session.buildNew()}
          />
        </>
      )}
      {asking === null ? null : (
        <p className="max-w-[60ch] self-end rounded-card bg-muted px-3 py-2 text-13 whitespace-pre-wrap">
          {asking}
        </p>
      )}
      <DescribeComposer
        key={restoredText}
        initialText={restoredText}
        revising={latest !== null}
        pending={session.pending || create.isPending}
        problem={session.problem}
        onSend={session.ask}
        examples={
          examples &&
          !session.pending &&
          turns.length === 0 &&
          existing === null
        }
      />
    </div>
  )
}

import { useEffect, useRef, useState } from "react"
import { useQuery, useQueryClient } from "@tanstack/react-query"
import { Link, useLocation, useNavigate } from "@tanstack/react-router"

import { ApiError, loadProblemText, problemText } from "@/api/errors"
import { ComposerDock } from "@/components/composer-dock"
import { EmptyState } from "@/components/empty-state"
import { LoadProblem } from "@/components/load-problem"
import { PageHeader } from "@/components/page-header"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button, buttonVariants } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { cn } from "@/lib/utils"

import { ChangeSummary } from "./change-summary"
import { DescribeComposer } from "./describe-composer"
import { versionConflictCode } from "./describe-state"
import { ObserverSays, Request, replyText } from "./describe-transcript"
import { DraftPanel } from "./draft-panel"
import {
  savedAgentProblems,
  savedAgentQuery,
  useApplySavedAgentDraft,
  type SavedAgent,
  type SavedAgentDraft,
} from "./queries"
import { carriedOf, carriedSession } from "./modify-carry"
import { mayDo, savedAgentLink } from "./state"
import { useDescribe, type DescribeSession, type Outcome } from "./use-describe"

function versionText(base: number): string {
  return `Version ${base} to ${base + 1} · not applied`
}

type BodyProps = {
  agent: SavedAgent
  session: DescribeSession
  variant: "page" | "panel"
  onApplied: (saved: SavedAgent) => void
  onApplying?: (applying: boolean) => void
}

export function ModifyBody({
  agent,
  session,
  variant,
  onApplied,
  onApplying,
}: BodyProps) {
  const queryClient = useQueryClient()
  const apply = useApplySavedAgentDraft(agent.id)
  const [applyProblem, setApplyProblem] = useState<string | null>(null)
  const [composerFocus, setComposerFocus] = useState(0)
  const redraftButton = useRef<HTMLButtonElement>(null)
  const { turns, latest } = session

  useEffect(() => {
    if (session.stale) redraftButton.current?.focus()
  }, [session.stale])

  useEffect(() => {
    onApplying?.(apply.isPending)
  }, [apply.isPending, onApplying])

  function applyDraft(draft: SavedAgentDraft) {
    setApplyProblem(null)
    apply.mutate(draft, {
      onSuccess: onApplied,
      onError: (error) => {
        if (error instanceof ApiError && error.code === versionConflictCode) {
          session.markStale()
          return
        }
        setApplyProblem(problemText(error, savedAgentProblems))
      },
    })
  }

  async function redraft(extra?: string): Promise<Outcome> {
    try {
      const current = await queryClient.query({
        ...savedAgentQuery(agent.id),
        staleTime: 0,
      })
      setApplyProblem(null)
      const outcome = await session.redraft(
        { agentId: current.id, baseVersion: current.version },
        extra
      )
      if (outcome === "drafted") setComposerFocus((count) => count + 1)
      return outcome
    } catch (error) {
      setApplyProblem(problemText(error, savedAgentProblems))
      return "failed"
    }
  }

  const empty = turns.length === 0 && !session.pending && !session.stale

  const column = (
    <>
      {empty && variant === "page" ? (
        <h2 className="pt-[38px] text-[28px] font-semibold tracking-[-0.01em] narrow:pt-3 narrow:text-[24px]">
          What should change?
        </h2>
      ) : null}
      {empty && variant === "panel" ? (
        <p className="text-13 text-muted-foreground">
          Say what should change on {agent.name} and Observer drafts it for you
          to apply.
        </p>
      ) : null}
      {turns.map((turn, index) => (
        <div key={turn.draft.number} className="flex flex-col gap-3">
          <Request text={turn.request} />
          <ObserverSays>{replyText(turn.draft, index === 0)}</ObserverSays>
        </div>
      ))}
      {session.stale ? (
        <Alert variant="destructive">
          <AlertDescription>
            <p>
              {agent.name} changed after this draft was made, so the draft no
              longer fits it. Draft the change again from the agent as it is
              now.
            </p>
            <Button
              ref={redraftButton}
              variant="outline"
              size="sm"
              className="text-foreground"
              disabled={session.pending}
              onClick={() => void redraft()}
            >
              Draft again
            </Button>
          </AlertDescription>
        </Alert>
      ) : null}
      {latest === null ? null : (
        <DraftPanel
          draft={latest}
          drafting={session.pending}
          saving={apply.isPending}
          problem={applyProblem}
          title={`Modify ${agent.name}`}
          description={versionText(
            latest.change?.base_version ?? agent.version
          )}
          saveLabel="Apply"
          saveDisabled={session.stale}
          inline={variant === "panel"}
          changes={
            latest.change === undefined ? null : (
              <ChangeSummary change={latest.change} />
            )
          }
          onSave={() => applyDraft(latest)}
          onDiscard={() => {
            setApplyProblem(null)
            session.discard()
          }}
        />
      )}
      {session.pending ? (
        <p role="status" className="text-13 text-muted-foreground">
          Observer is drafting the change.
        </p>
      ) : null}
      {session.notice === null ? null : (
        <p role="status" className="text-13 text-muted-foreground">
          {session.notice}
        </p>
      )}
    </>
  )
  const composer = (
    <DescribeComposer
      revising={latest !== null}
      changing
      pending={session.pending || apply.isPending}
      problem={session.problem}
      focusToken={composerFocus}
      onSend={(request) => {
        setApplyProblem(null)
        return session.stale
          ? redraft(request).then((outcome) => outcome !== "failed")
          : session.ask(request)
      }}
    />
  )

  if (variant === "panel") {
    return (
      <>
        <div className="flex flex-1 flex-col gap-5">{column}</div>
        <div className="sticky -bottom-4 -mx-4 -mb-4 bg-background px-4 pt-2 pb-3">
          {composer}
        </div>
      </>
    )
  }

  return (
    <div className="flex min-h-full w-full flex-col items-center">
      <div className="flex w-full max-w-[820px] flex-1 flex-col gap-5 pb-8">
        {column}
      </div>
      <ComposerDock>{composer}</ComposerDock>
    </div>
  )
}

function ModifyPage({ agent }: { agent: SavedAgent }) {
  const navigate = useNavigate()
  const state = useLocation({
    select: (location) => carriedOf(location.state),
  })
  const [carried] = useState(() => carriedSession(state, agent))
  const session = useDescribe(
    { agentId: agent.id, baseVersion: agent.version },
    carried
  )
  return (
    <ModifyBody
      agent={agent}
      session={session}
      variant="page"
      onApplied={() =>
        void navigate({
          ...savedAgentLink(agent.id),
          search: { tab: "setup" },
        })
      }
    />
  )
}

export function ModifySavedAgentPage({ id }: { id: string }) {
  const query = useQuery(savedAgentQuery(id))
  const agent = query.data
  if (agent === undefined) {
    if (query.isError) {
      const gone = query.error instanceof ApiError && query.error.status === 404
      return (
        <LoadProblem
          title={
            gone ? "Saved agent not found" : "Could not load this saved agent"
          }
          detail={
            gone
              ? "It does not exist or is not yours to see."
              : loadProblemText(query.error)
          }
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      )
    }
    return <Skeleton aria-busy="true" className="h-40 rounded-card" />
  }
  if (agent.a2a !== null || !mayDo(agent, "update")) {
    return (
      <>
        <PageHeader title={agent.name} />
        <EmptyState
          title="This agent cannot be modified here"
          action={
            <Link
              {...savedAgentLink(agent.id)}
              className={cn(buttonVariants({ variant: "outline" }))}
            >
              Back to {agent.name}
            </Link>
          }
        >
          {agent.a2a !== null
            ? "A connected agent is changed one field at a time."
            : "Only its owner or an Admin may change it."}
        </EmptyState>
      </>
    )
  }
  return (
    <>
      <PageHeader title={`Modify ${agent.name}`} />
      <ModifyPage key={agent.id} agent={agent} />
    </>
  )
}

import { useRef, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { toast } from "sonner"

import { ApiError, loadProblemText, problemText } from "@/api/errors"
import { LoadProblem } from "@/components/load-problem"
import { PageHeader } from "@/components/page-header"
import { RelativeTime } from "@/components/relative-time"
import { StatusLabel } from "@/components/status-label"
import { Alert, AlertDescription } from "@/components/ui/alert"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button, buttonVariants } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { datasourcesQuery } from "@/datasources/queries"
import { foldersQuery } from "@/folders/queries"
import { observationLink } from "@/lib/links"
import { cn } from "@/lib/utils"

import {
  savedAgentProblems,
  savedAgentQuery,
  useDeleteSavedAgent,
  usePauseSavedAgent,
  useResumeSavedAgent,
  type SavedAgent,
  type SavedAgentRun,
} from "./queries"
import {
  authKindText,
  roleText,
  writeModeText,
  type A2AConnection,
} from "./a2a"
import { A2ACardSummary } from "./a2a-card"
import { EditA2AButton } from "./a2a-edit"
import { RunNowButton } from "./run-now-button"
import { Muted, Section } from "./section"
import { budgetText, mayDo, monthText, SavedAgentStatus } from "./state"
import { TriggersSection, WakeHistory } from "./triggers-section"

function Names({ items, none }: { items: readonly string[]; none: string }) {
  if (items.length === 0) return <Muted>{none}</Muted>
  return (
    <ul className="flex flex-wrap gap-x-4 gap-y-1 text-13">
      {items.map((item) => (
        <li key={item} className="wrap-anywhere">
          {item}
        </li>
      ))}
    </ul>
  )
}

const runTone = {
  queued: "running",
  running: "running",
  canceling: "running",
  succeeded: "ok",
  failed: "critical",
  canceled: "none",
} as const

function runLabel(run: SavedAgentRun): string {
  if (run.state === "failed" && run.failure_code === "saved_agent_refused") {
    return "Refused: the agent was paused or stopped"
  }
  return run.state.charAt(0).toUpperCase() + run.state.slice(1)
}

function Runs({ runs }: { runs: readonly SavedAgentRun[] }) {
  if (runs.length === 0) return <Muted>It has not run yet.</Muted>
  return (
    <ul className="flex flex-col divide-y rounded-card border">
      {runs.map((run) => (
        <li
          key={run.id}
          className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 px-3 py-2 text-13"
        >
          <StatusLabel tone={runTone[run.state]}>{runLabel(run)}</StatusLabel>
          <span className="flex items-center gap-3 text-muted-foreground">
            <RelativeTime iso={run.created_at} />
            <Link
              to="/c/$requestId"
              params={{ requestId: run.id }}
              className="text-foreground underline underline-offset-4"
            >
              Open run
            </Link>
          </span>
        </li>
      ))}
    </ul>
  )
}

function DeleteButton({ agent }: { agent: SavedAgent }) {
  const navigate = useNavigate()
  const trigger = useRef<HTMLButtonElement>(null)
  const remove = useDeleteSavedAgent()
  const [open, setOpen] = useState(false)
  const [problem, setProblem] = useState<string | null>(null)

  function changeOpen(next: boolean) {
    if (!next && remove.isPending) return
    setOpen(next)
    if (!next) {
      setProblem(null)
      remove.reset()
    }
  }

  function confirm() {
    setProblem(null)
    remove.mutateAsync(agent.id).then(
      () => {
        toast.success(`Deleted ${agent.name}`)
        void navigate({ to: "/agents" })
      },
      (error: unknown) => setProblem(problemText(error, savedAgentProblems))
    )
  }

  return (
    <>
      <Button ref={trigger} variant="outline" onClick={() => setOpen(true)}>
        Delete
      </Button>
      <AlertDialog open={open} onOpenChange={changeOpen}>
        <AlertDialogContent finalFocus={trigger}>
          <AlertDialogHeader>
            <AlertDialogTitle className="wrap-anywhere">
              Delete {agent.name}?
            </AlertDialogTitle>
            <AlertDialogDescription>
              The agent and its run history are removed. Its observation and the
              findings in it stay. This cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          {problem === null ? null : (
            <Alert variant="destructive">
              <AlertDescription>{problem}</AlertDescription>
            </Alert>
          )}
          <AlertDialogFooter>
            <AlertDialogCancel aria-disabled={remove.isPending}>
              Cancel
            </AlertDialogCancel>
            <AlertDialogAction
              variant="destructive"
              disabled={remove.isPending}
              focusableWhenDisabled
              aria-busy={remove.isPending}
              onClick={confirm}
            >
              Delete agent
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}

function Actions({ agent }: { agent: SavedAgent }) {
  const pause = usePauseSavedAgent()
  const resume = useResumeSavedAgent()
  const fail = (error: unknown) =>
    toast.error(problemText(error, savedAgentProblems))
  return (
    <>
      <SavedAgentStatus state={agent.state} />
      {!mayDo(agent, "update") ? null : agent.a2a !== null ? (
        <EditA2AButton agent={agent} />
      ) : (
        <Link
          to="/agents/saved/$savedAgentId/edit"
          params={{ savedAgentId: agent.id }}
          className={cn(buttonVariants({ variant: "outline" }))}
        >
          Edit
        </Link>
      )}
      {mayDo(agent, "pause") ? (
        <Button
          variant="outline"
          disabled={pause.isPending}
          onClick={() => pause.mutate(agent.id, { onError: fail })}
        >
          Pause
        </Button>
      ) : null}
      {mayDo(agent, "resume") ? (
        <Button
          variant="outline"
          disabled={resume.isPending}
          onClick={() => resume.mutate(agent.id, { onError: fail })}
        >
          Resume
        </Button>
      ) : null}
      {mayDo(agent, "delete") ? <DeleteButton agent={agent} /> : null}
      {mayDo(agent, "run") ? (
        <RunNowButton agent={agent} size="default" />
      ) : null}
    </>
  )
}

function A2ABody({ agent, a2a }: { agent: SavedAgent; a2a: A2AConnection }) {
  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <A2ACardSummary agent={agent} />
      <Section title="Agent card">
        <p className="font-mono text-13 wrap-anywhere">{a2a.card_url}</p>
      </Section>
      <Section title="Sign-in">
        <Muted>
          {authKindText(a2a.auth_kind)}
          {a2a.secret_set ? ", with a stored secret" : ""}
        </Muted>
      </Section>
      <Section title="Role in this workspace">
        <Muted>{roleText(a2a.role)}</Muted>
      </Section>
      <Section title="Its changes">
        <Muted>{writeModeText(a2a.write_mode)}</Muted>
      </Section>
      <Section title="Network">
        <Muted>
          {a2a.allow_private
            ? "It may be reached at a private address or over plain http."
            : "It is reached only at a public https address."}
        </Muted>
      </Section>
      <Section title="Owner">
        <Muted>
          Added by {agent.owner.name} <RelativeTime iso={agent.created_at} />.
        </Muted>
      </Section>
    </div>
  )
}

function Body({ agent }: { agent: SavedAgent }) {
  if (agent.a2a !== null) return <A2ABody agent={agent} a2a={agent.a2a} />
  return <ScopedBody agent={agent} />
}

function ScopedBody({ agent }: { agent: SavedAgent }) {
  const datasources = useQuery(datasourcesQuery()).data
  const folders = useQuery(foldersQuery()).data
  const datasourceNames = agent.datasource_uids.map(
    (uid) => datasources?.find((d) => d.uid === uid)?.name ?? uid
  )
  const folderNames = agent.folder_ids.map(
    (id) => folders?.find((f) => f.id === id)?.title ?? id
  )
  const tell = [...agent.tell.users, ...agent.tell.teams].map(
    (p) => p.name || "Unavailable"
  )
  return (
    <div className="flex max-w-3xl flex-col gap-6">
      <Section title="Instructions">
        <p className="text-13 whitespace-pre-wrap">{agent.instructions}</p>
      </Section>
      <TriggersSection agent={agent} />
      {agent.runs === null ? null : (
        <Section title="Last runs">
          <Runs runs={agent.runs} />
        </Section>
      )}
      <WakeHistory agentId={agent.id} />
      <Section title="Reads">
        <Names
          items={datasourceNames}
          none="Every datasource its owner can read"
        />
        <Names items={folderNames} none="Every folder its owner can read" />
      </Section>
      <Section title="Tools">
        <Names
          items={agent.tools}
          none="No tools beyond save_answer, note_hypotheses, list_more_tools, react and unreact"
        />
      </Section>
      <Section title="Tell">
        <Names
          items={tell}
          none="Nobody yet. Findings are kept in its observation."
        />
      </Section>
      <Section title="Model and effort">
        <Muted>
          {agent.model ?? "The server's default model"}
          {agent.effort === null ? "" : `, ${agent.effort} effort`}
        </Muted>
      </Section>
      <Section title="Budget">
        <Muted>At most {budgetText(agent.cost_cap_usd)}.</Muted>
        <Muted>
          {monthText(agent.spent_this_month_usd, agent.monthly_cap_usd)} spent
          this month.
        </Muted>
      </Section>
      <Section title="Owner">
        <Muted>
          Acts as {agent.owner.name}. Created{" "}
          <RelativeTime iso={agent.created_at} />.
        </Muted>
      </Section>
      <Section title="Writes to">
        {agent.observation_id === null ? (
          <Muted>Its observation is made again on the next run.</Muted>
        ) : (
          <Link
            {...observationLink(agent.observation_id)}
            className="text-13 underline underline-offset-4"
          >
            {agent.name}
          </Link>
        )}
      </Section>
    </div>
  )
}

function NotFound() {
  return (
    <div className="flex min-h-full flex-col items-center justify-center gap-4 text-center">
      <h1 className="text-2xl font-semibold">Saved agent not found</h1>
      <p className="text-sm text-muted-foreground">
        This saved agent does not exist or is not yours to see.
      </p>
      <Link to="/agents" className={cn(buttonVariants({ variant: "outline" }))}>
        Back to Agent Studio
      </Link>
    </div>
  )
}

export function SavedAgentPage({ id }: { id: string }) {
  const query = useQuery(savedAgentQuery(id))
  const agent = query.data
  if (agent === undefined) {
    if (query.error instanceof ApiError && query.error.status === 404) {
      return <NotFound />
    }
    if (query.isError) {
      return (
        <LoadProblem
          title="Could not load this saved agent"
          detail={loadProblemText(query.error)}
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      )
    }
    return <Skeleton aria-busy="true" className="h-40 rounded-card" />
  }
  return (
    <>
      <PageHeader title={agent.name} actions={<Actions agent={agent} />} />
      <Body agent={agent} />
    </>
  )
}

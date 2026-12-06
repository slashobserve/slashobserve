import { useRef, useState, type ReactNode } from "react"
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
import { RunNowButton } from "./run-now-button"
import { budgetText, mayDo, monthText, SavedAgentStatus } from "./state"

function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="flex flex-col gap-1.5">
      <h2 className="text-sm font-semibold">{title}</h2>
      {children}
    </section>
  )
}

function Muted({ children }: { children: ReactNode }) {
  return <p className="text-[13px] text-muted-foreground">{children}</p>
}

function Names({ items, none }: { items: readonly string[]; none: string }) {
  if (items.length === 0) return <Muted>{none}</Muted>
  return (
    <ul className="flex flex-wrap gap-x-4 gap-y-1 text-[13px]">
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
          className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1 px-3 py-2 text-[13px]"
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
      {mayDo(agent, "update") ? (
        <Link
          to="/agents/saved/$savedAgentId/edit"
          params={{ savedAgentId: agent.id }}
          className={cn(buttonVariants({ variant: "outline" }))}
        >
          Edit
        </Link>
      ) : null}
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

function Body({ agent }: { agent: SavedAgent }) {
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
        <p className="text-[13px] whitespace-pre-wrap">{agent.instructions}</p>
      </Section>
      {agent.runs === null ? null : (
        <Section title="Last runs">
          <Runs runs={agent.runs} />
        </Section>
      )}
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
          none="No tools beyond save_finding, note_hypotheses and list_more_tools"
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
      <Section title="Writes to">
        {agent.observation_id === null ? (
          <Muted>Its observation is made again on the next run.</Muted>
        ) : (
          <Link
            {...observationLink(agent.observation_id)}
            className="text-[13px] underline underline-offset-4"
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
      <PageHeader
        title={agent.name}
        description={
          <span className="flex flex-wrap items-center gap-x-3">
            <SavedAgentStatus state={agent.state} />
            <span>Acts as {agent.owner.name}</span>
            <span>
              Created <RelativeTime iso={agent.created_at} />
            </span>
          </span>
        }
        actions={<Actions agent={agent} />}
      />
      <Body agent={agent} />
    </>
  )
}

import { useRef, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { BotIcon, FileIcon, PauseIcon, PlayIcon } from "lucide-react"
import { toast } from "sonner"

import { ApiError, loadProblemText, problemText } from "@/api/errors"
import { AuthorMark } from "@/components/author-mark"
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
import { Badge } from "@/components/ui/badge"
import { Button, buttonVariants } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs"
import { datasourcesQuery } from "@/datasources/queries"
import { foldersQuery } from "@/folders/queries"
import { markOfAuthor } from "@/lib/author"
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
import { AgentHistory } from "./agent-history"
import { Card, CardRow, Muted, Section } from "./section"
import { budgetText, mayDo, monthText, SavedAgentStatus } from "./state"
import { TriggersCard, WakeHistory } from "./triggers-section"

function Chips({
  items,
  none,
  mono = false,
}: {
  items: readonly string[]
  none: string
  mono?: boolean
}) {
  if (items.length === 0) {
    return <span className="text-muted-foreground">{none}</span>
  }
  return items.map((item) => (
    <Badge key={item} className={cn("text-foreground", mono && "font-mono")}>
      {item}
    </Badge>
  ))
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
      <Button
        ref={trigger}
        variant="ghost"
        className="text-destructive hover:text-destructive"
        onClick={() => setOpen(true)}
      >
        Delete agent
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
  const a2a = agent.a2a !== null
  return (
    <>
      {a2a ? <SavedAgentStatus state={agent.state} /> : null}
      {!mayDo(agent, "update") ? null : a2a ? (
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
          <PauseIcon aria-hidden="true" />
          Pause
        </Button>
      ) : null}
      {mayDo(agent, "resume") ? (
        <Button
          variant="outline"
          disabled={resume.isPending}
          onClick={() => resume.mutate(agent.id, { onError: fail })}
        >
          <PlayIcon aria-hidden="true" />
          Resume
        </Button>
      ) : null}
      {a2a && mayDo(agent, "delete") ? <DeleteButton agent={agent} /> : null}
      {mayDo(agent, "run") ? <RunNowButton agent={agent} /> : null}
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

function Body({ agent, ...tabs }: { agent: SavedAgent } & TabProps) {
  if (agent.a2a !== null) return <A2ABody agent={agent} a2a={agent.a2a} />
  return <ScopedBody agent={agent} {...tabs} />
}

const agentTabs = ["runs", "setup", "history"] as const

export type AgentTab = (typeof agentTabs)[number]

export function agentTabSearch(search: Record<string, unknown>): {
  tab?: AgentTab | undefined
} {
  const tab = agentTabs.find((t) => t === search.tab)
  return { tab: tab === "runs" ? undefined : tab }
}

type TabProps = { tab: AgentTab; onTab: (tab: AgentTab) => void }

function ScopedBody({ agent, tab, onTab }: { agent: SavedAgent } & TabProps) {
  return (
    <div className="mx-auto flex w-full max-w-[820px] flex-col">
      <Facts agent={agent} />
      <Tabs
        value={tab}
        onValueChange={(value) => {
          const next = agentTabs.find((t) => t === value)
          if (next !== undefined) onTab(next)
        }}
        className="gap-4"
      >
        <TabsList variant="line">
          <TabsTrigger value="runs">Runs</TabsTrigger>
          <TabsTrigger value="setup">Setup</TabsTrigger>
          <TabsTrigger value="history">History</TabsTrigger>
        </TabsList>
        <TabsContent value="runs" className="flex flex-col gap-6">
          {agent.runs === null ? null : (
            <Section title="Last runs">
              <Runs runs={agent.runs} />
            </Section>
          )}
          <WakeHistory agentId={agent.id} />
        </TabsContent>
        <TabsContent value="setup">
          <Setup agent={agent} />
        </TabsContent>
        <TabsContent value="history">
          <AgentHistory agent={agent} />
        </TabsContent>
      </Tabs>
    </div>
  )
}

function modelText(agent: Pick<SavedAgent, "model" | "effort">): string {
  const model = agent.model ?? "Default model"
  return agent.effort === null ? model : `${model} · ${agent.effort} effort`
}

function Facts({ agent }: { agent: SavedAgent }) {
  return (
    <div className="mb-3 flex flex-wrap items-center gap-x-3 gap-y-1 text-13 text-muted-foreground">
      <span
        aria-hidden="true"
        className="grid size-5 flex-none place-items-center rounded-full bg-primary-container text-on-primary-container"
      >
        <BotIcon className="size-3" />
      </span>
      <SavedAgentStatus state={agent.state} />
      <span className="inline-flex items-center gap-1.5">
        <AuthorMark mark={markOfAuthor(agent.owner)} size={20} />
        Acts as {agent.owner.name}
      </span>
      <span>{modelText(agent)}</span>
      <span>Version {agent.version}</span>
    </div>
  )
}

function Setup({ agent }: { agent: SavedAgent }) {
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
  const spentShare = Math.min(
    100,
    Math.round((agent.spent_this_month_usd / agent.monthly_cap_usd) * 100)
  )
  return (
    <div className="flex flex-col gap-4">
      <TriggersCard agent={agent} />
      <Card title="Instructions">
        <p className="px-4 pt-3 pb-3.5 text-13/relaxed whitespace-pre-wrap">
          {agent.instructions}
        </p>
      </Card>
      <Card title="Access and limits">
        <CardRow label="Datasources">
          <Chips
            items={datasourceNames}
            none="Every datasource its owner can read"
          />
        </CardRow>
        <CardRow label="Folders">
          <Chips items={folderNames} none="Every folder its owner can read" />
        </CardRow>
        <CardRow label="Tools">
          <Chips
            items={agent.tools}
            mono
            none="Only save_answer, note_hypotheses, list_more_tools, react and unreact"
          />
        </CardRow>
        <CardRow label="Tell">
          <Chips
            items={tell}
            none="Nobody. Findings stay in its observation."
          />
        </CardRow>
        <CardRow label="Model">{modelText(agent)}</CardRow>
        <CardRow label="Budget">
          <span>{budgetText(agent.cost_cap_usd)}</span>
          <span aria-hidden="true" className="text-muted-foreground">
            ·
          </span>
          <span className="flex w-full max-w-36 flex-col gap-1">
            <span className="text-xs whitespace-nowrap">
              {monthText(agent.spent_this_month_usd, agent.monthly_cap_usd)}{" "}
              <span className="text-muted-foreground">this month</span>
            </span>
            <span
              aria-hidden="true"
              className="h-1 overflow-hidden rounded-full bg-muted"
            >
              <span
                className="block h-full bg-primary"
                style={{ width: `${spentShare}%` }}
              />
            </span>
          </span>
        </CardRow>
        <CardRow label="Writes to">
          {agent.observation_id === null ? (
            <span className="text-muted-foreground">
              Its observation is made again on the next run.
            </span>
          ) : (
            <Link
              {...observationLink(agent.observation_id)}
              className="inline-flex items-center gap-1.5 underline underline-offset-3"
            >
              <FileIcon aria-hidden="true" className="size-3.5" />
              {agent.name}
            </Link>
          )}
        </CardRow>
      </Card>
      {mayDo(agent, "delete") ? (
        <div className="flex justify-end">
          <DeleteButton agent={agent} />
        </div>
      ) : null}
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

export function SavedAgentPage({ id, ...tabs }: { id: string } & TabProps) {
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
      <Body agent={agent} {...tabs} />
    </>
  )
}

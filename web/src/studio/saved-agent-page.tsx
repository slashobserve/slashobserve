import { Link } from "@tanstack/react-router"
import {
  ArrowLeftIcon,
  PanelRightIcon,
  PauseIcon,
  PlayIcon,
  SlidersHorizontalIcon,
} from "lucide-react"
import { toast } from "sonner"

import { problemText } from "@/api/errors"
import type { PanelToggle } from "@/chat/thread/thread-view"
import { Button, buttonVariants } from "@/components/ui/button"
import { cn } from "@/lib/utils"
import { TopRowActions } from "@/shell/top-row-actions"
import { TopRowLead } from "@/shell/top-row-lead"
import { TopRowTitle, topRowTitleClass } from "@/shell/top-row-title"

import { AgentChat } from "./agent-chat"
import { useAgentObservation } from "./agent-observation-panel"
import {
  savedAgentProblems,
  usePauseSavedAgent,
  useResumeSavedAgent,
  type SavedAgent,
} from "./queries"
import { RunNowButton } from "./run-now-button"
import { SavedAgentGate } from "./saved-agent-gate"
import { SavedAgentSetupPage } from "./saved-agent-setup-page"
import { mayDo, savedAgentStateText, savedAgentTone } from "./state"

const dotClass = {
  ok: "bg-status-ok",
  warning: "bg-status-warning",
  critical: "bg-status-critical",
  running: "bg-primary",
  none: "bg-muted-foreground",
} as const

function StateDot({ state }: { state: SavedAgent["state"] }) {
  const text = savedAgentStateText[state]
  return (
    <span title={text} aria-label={text} className="flex">
      <span
        aria-hidden="true"
        className={cn(
          "size-2 flex-none rounded-full",
          dotClass[savedAgentTone[state]]
        )}
      />
    </span>
  )
}

function PauseOrResume({ agent }: { agent: SavedAgent }) {
  const pause = usePauseSavedAgent()
  const resume = useResumeSavedAgent()
  const fail = (error: unknown) =>
    toast.error(problemText(error, savedAgentProblems))
  if (mayDo(agent, "pause")) {
    return (
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label="Pause"
        title="Pause"
        disabled={pause.isPending}
        onClick={() => pause.mutate(agent.id, { onError: fail })}
      >
        <PauseIcon aria-hidden="true" />
      </Button>
    )
  }
  if (mayDo(agent, "resume")) {
    return (
      <Button
        variant="ghost"
        size="icon-sm"
        aria-label="Resume"
        title="Resume"
        disabled={resume.isPending}
        onClick={() => resume.mutate(agent.id, { onError: fail })}
      >
        <PlayIcon aria-hidden="true" />
      </Button>
    )
  }
  return null
}

function AgentTopBar({
  agent,
  panel,
}: {
  agent: SavedAgent
  panel: PanelToggle
}) {
  return (
    <>
      <TopRowLead>
        <Link
          to="/agents"
          aria-label="Back to Agent Studio"
          className={cn(
            buttonVariants({ variant: "ghost", size: "icon-xs" }),
            "mr-1 -ml-1.5"
          )}
        >
          <ArrowLeftIcon aria-hidden="true" />
        </Link>
      </TopRowLead>
      <TopRowTitle>
        <span aria-current="page" className={topRowTitleClass}>
          {agent.name}
        </span>
        <StateDot state={agent.state} />
      </TopRowTitle>
      <TopRowActions>
        <Link
          to="/agents/saved/$savedAgentId/setup"
          params={{ savedAgentId: agent.id }}
          className={buttonVariants({ variant: "outline", size: "sm" })}
        >
          <SlidersHorizontalIcon aria-hidden="true" />
          Setup
        </Link>
        <PauseOrResume agent={agent} />
        {mayDo(agent, "run") ? <RunNowButton agent={agent} /> : null}
        <Button
          type="button"
          variant="ghost"
          size="sm"
          aria-pressed={panel.shown}
          aria-label={`${panel.label} panel, ${panel.shown ? "shown" : "hidden"}`}
          className={cn(panel.shown && "bg-muted")}
          onClick={panel.onToggle}
        >
          <PanelRightIcon aria-hidden="true" />
          {panel.label}
        </Button>
      </TopRowActions>
    </>
  )
}

export function SavedAgentPage({ id }: { id: string }) {
  const { toggle, panel } = useAgentObservation(id)
  return (
    <SavedAgentGate id={id}>
      {(agent) =>
        agent.a2a !== null ? (
          <SavedAgentSetupPage id={id} />
        ) : (
          <>
            <AgentTopBar agent={agent} panel={toggle} />
            <h1 className="sr-only">{agent.name}</h1>
            <AgentChat agent={agent} />
            {panel}
          </>
        )
      }
    </SavedAgentGate>
  )
}

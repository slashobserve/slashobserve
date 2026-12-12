import { useContext, useId, useState, type ReactNode } from "react"
import { createPortal } from "react-dom"
import { useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import {
  CircleCheckIcon,
  CircleIcon,
  CircleXIcon,
  ExternalLinkIcon,
  FileIcon,
  MoonIcon,
  RefreshCwIcon,
  XIcon,
} from "lucide-react"

import { useChatMessages } from "@/chat/chat-messages"
import { DockPanel } from "@/components/dock/dock-panel"
import { opensByDefault } from "@/components/dock/card-width"
import { ScrollPane } from "@/components/scroll-pane"
import { Button, buttonVariants } from "@/components/ui/button"
import { agentRunLink, observationLink } from "@/lib/links"
import { cn } from "@/lib/utils"
import { observationQuery } from "@/observations/queries"
import { PanelHostContext } from "@/shell/side-panel"
import type { PanelToggle } from "@/chat/thread/thread-view"

import { savedAgentQuery, type SavedAgent } from "./queries"
import {
  observationSections,
  type ObservationSection,
} from "./observation-sections"
import { useRunThreads } from "./use-run-threads"

const panelLabel = "Observation"

function SectionMark({ section }: { section: ObservationSection }) {
  if (section.running) {
    return (
      <span
        aria-hidden="true"
        className="size-2 flex-none rounded-full bg-primary motion-safe:animate-pulse"
      />
    )
  }
  switch (section.outcome) {
    case "Finding":
      return (
        <CircleCheckIcon
          aria-hidden="true"
          className="size-3.5 flex-none text-status-ok"
        />
      )
    case "Nothing to report":
      return (
        <MoonIcon
          aria-hidden="true"
          className="size-3.5 flex-none text-muted-foreground"
        />
      )
    case "Failed":
      return (
        <CircleXIcon
          aria-hidden="true"
          className="size-3.5 flex-none text-status-critical"
        />
      )
    default:
      return (
        <CircleIcon
          aria-hidden="true"
          className="size-3.5 flex-none text-muted-foreground"
        />
      )
  }
}

function Section({
  agentId,
  section,
  current,
}: {
  agentId: string
  section: ObservationSection
  current: boolean
}) {
  return (
    <section
      aria-current={current ? "true" : undefined}
      className={cn(
        "border-t py-3.5",
        current && "-mx-3 rounded-card border-t-transparent bg-selection px-3"
      )}
    >
      <div className="mb-1.5 flex items-center gap-2 text-xs text-muted-foreground">
        <SectionMark section={section} />
        <span>
          {section.when} · {section.outcome}
        </span>
        <Link
          {...agentRunLink(agentId, section.threadId)}
          className="ml-auto rounded-chip text-muted-foreground outline-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring"
        >
          Open run
        </Link>
      </div>
      <h3 className="mb-1 text-[15px] leading-[1.35] font-semibold">
        {section.title}
      </h3>
      {section.body === null ? null : (
        <p className="text-sm leading-[1.6]">{section.body}</p>
      )}
      {section.recurrence === null ? null : (
        <p className="mt-1.5 flex items-center gap-1.5 text-xs text-primary">
          <RefreshCwIcon aria-hidden="true" className="size-3" />
          {section.recurrence}
        </p>
      )}
    </section>
  )
}

function Sections({
  agent,
  chatId,
  openThreadId,
}: {
  agent: SavedAgent
  chatId: string
  openThreadId: string | undefined
}) {
  const { query, threads } = useRunThreads(agent.id)
  const { messages } = useChatMessages(chatId)
  const sections = observationSections(threads, messages, new Date())
  return (
    <>
      {sections.map((section) => (
        <Section
          key={section.threadId}
          agentId={agent.id}
          section={section}
          current={section.threadId === openThreadId}
        />
      ))}
      {query.hasNextPage ? (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="self-start"
          disabled={query.isFetchingNextPage}
          focusableWhenDisabled
          onClick={() => void query.fetchNextPage()}
        >
          Earlier runs
        </Button>
      ) : null}
    </>
  )
}

function Pattern({ observationId }: { observationId: string }) {
  const summary = useQuery(observationQuery(observationId)).data?.observation
    .summary
  if (summary === undefined || summary === null || summary === "") return null
  return (
    <div className="mb-3.5 rounded-card bg-muted px-3.5 py-3 text-sm leading-[1.6]">
      <div className="mb-1 text-xs font-medium text-muted-foreground">
        Pattern
      </div>
      {summary}
    </div>
  )
}

function AgentObservationPanel({
  agent,
  openThreadId,
  onClose,
}: {
  agent: SavedAgent
  openThreadId: string | undefined
  onClose: () => void
}) {
  const host = useContext(PanelHostContext)
  const headingId = useId()
  if (!host) return null
  return createPortal(
    <DockPanel
      panelKey="observation"
      labelledBy={headingId}
      size={{ kind: "observation", name: "the observation" }}
      stacked="container"
    >
      <header className="flex h-[52px] flex-none items-center gap-2 border-b pr-3 pl-6">
        <FileIcon
          aria-hidden="true"
          className="size-4 flex-none text-muted-foreground"
        />
        <h2 id={headingId} className="truncate text-[15px] font-semibold">
          {agent.name}
        </h2>
        <span className="text-xs text-muted-foreground">{panelLabel}</span>
        <span className="flex-1" />
        {agent.observation_id === null ? null : (
          <Link
            {...observationLink(agent.observation_id)}
            aria-label="Open the observation"
            title="Open the observation"
            className={buttonVariants({ variant: "ghost", size: "icon-sm" })}
          >
            <ExternalLinkIcon aria-hidden="true" />
          </Link>
        )}
        <Button
          size="icon-sm"
          variant="ghost"
          aria-label="Hide"
          title="Hide"
          onClick={onClose}
        >
          <XIcon aria-hidden="true" />
        </Button>
      </header>
      <ScrollPane className="flex flex-1 flex-col px-6 pt-4 pb-5">
        {agent.observation_id === null ? null : (
          <Pattern observationId={agent.observation_id} />
        )}
        {agent.chat_id === null ? null : (
          <Sections
            agent={agent}
            chatId={agent.chat_id}
            openThreadId={openThreadId}
          />
        )}
      </ScrollPane>
    </DockPanel>,
    host
  )
}

export function useAgentObservation(
  savedAgentId: string,
  openThreadId?: string
): { toggle: PanelToggle; panel: ReactNode } {
  const agent = useQuery(savedAgentQuery(savedAgentId)).data
  const [shown, setShown] = useState(() => opensByDefault(window.innerWidth))
  return {
    toggle: {
      label: panelLabel,
      shown,
      onToggle: () => setShown((now) => !now),
    },
    panel:
      shown && agent !== undefined && agent.a2a === null ? (
        <AgentObservationPanel
          agent={agent}
          openThreadId={openThreadId}
          onClose={() => setShown(false)}
        />
      ) : null,
  }
}

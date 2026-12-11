import { useState } from "react"
import { useQueryClient } from "@tanstack/react-query"
import { Link, useNavigate } from "@tanstack/react-router"
import { CalendarIcon, GaugeIcon, ZapIcon, type LucideIcon } from "lucide-react"

import { savedAgentKeys } from "@/api/keys"
import { ComposerDock } from "@/components/composer-dock"
import { DescribeComposer } from "@/studio/describe-composer"
import { requestProblem } from "@/studio/describe-state"
import { SavedAgentStatus } from "@/studio/state"

import { AgentRowMark } from "./agent-marks"
import { agentKindText, rowLink } from "./agent-rows"
import type { AgentListItem } from "./queries"

type Starter = { icon: LucideIcon; text: string }

const studioStarters: readonly Starter[] = [
  {
    icon: GaugeIcon,
    text: "Watch checkout errors and find what they follow",
  },
  { icon: CalendarIcon, text: "Check cart health every night at 02:00" },
  {
    icon: ZapIcon,
    text: "Look at every deploy to payment and tell me if it broke something",
  },
]

function BuiltInRow({ row }: { row: AgentListItem }) {
  const link = rowLink(row, true)
  return (
    <li className="flex h-11 items-center gap-3 border-b last:border-b-0">
      <AgentRowMark row={row} />
      {link === null ? (
        <span className="text-13 font-medium">{row.name}</span>
      ) : (
        <Link
          {...link}
          className="text-13 font-medium no-underline hover:underline"
        >
          {row.name}
        </Link>
      )}
      <span className="inline-flex h-6 items-center rounded-chip bg-muted px-1.5 text-11 whitespace-nowrap text-muted-foreground">
        {agentKindText[row.kind]}
      </span>
      <span className="ml-auto text-13">
        <SavedAgentStatus state={row.state} />
      </span>
    </li>
  )
}

export function EmptyStudio({ agents }: { agents: readonly AgentListItem[] }) {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [problem, setProblem] = useState<string | null>(null)
  const [seed, setSeed] = useState({ text: "", count: 0 })

  function send(request: string): Promise<boolean> {
    const invalid = requestProblem(request)
    setProblem(invalid)
    if (invalid !== null) return Promise.resolve(false)
    queryClient.setQueryData(savedAgentKeys.requestHandoff, request.trim())
    void navigate({ to: "/agents/new" })
    return Promise.resolve(true)
  }

  return (
    <div className="flex min-h-full w-full flex-col items-start min-[1440px]:items-center">
      <div className="flex w-full max-w-[820px] flex-1 flex-col gap-7 pb-8 narrow:gap-5">
        <h2 className="pt-[38px] text-[28px] font-semibold tracking-[-0.01em] narrow:pt-3 narrow:text-[24px]">
          What should your first agent watch?
        </h2>
        <section aria-labelledby="studio-starters" className="flex flex-col">
          <h3 id="studio-starters" className="pb-1 text-13 font-medium">
            Try one
          </h3>
          <ul className="flex flex-col">
            {studioStarters.map((starter) => (
              <li key={starter.text} className="border-b last:border-b-0">
                <button
                  type="button"
                  className="flex h-11 w-full items-center gap-3 text-left text-13 hover:text-foreground focus-visible:outline-2 focus-visible:outline-ring"
                  onClick={() =>
                    setSeed((current) => ({
                      text: starter.text,
                      count: current.count + 1,
                    }))
                  }
                >
                  <starter.icon
                    aria-hidden="true"
                    className="size-4 flex-none text-muted-foreground"
                  />
                  {starter.text}
                </button>
              </li>
            ))}
          </ul>
        </section>
        {agents.length === 0 ? null : (
          <section aria-labelledby="studio-agents" className="flex flex-col">
            <h3 id="studio-agents" className="pb-1 text-13 font-medium">
              Agents
            </h3>
            <ul className="flex flex-col">
              {agents.map((row) => (
                <BuiltInRow key={row.id} row={row} />
              ))}
            </ul>
          </section>
        )}
      </div>
      <ComposerDock>
        <DescribeComposer
          key={seed.count}
          initialText={seed.text}
          revising={false}
          pending={false}
          problem={problem}
          onSend={send}
        />
      </ComposerDock>
    </div>
  )
}

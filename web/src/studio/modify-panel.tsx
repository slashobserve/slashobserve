import { useRef, useState, type RefObject } from "react"
import { Link } from "@tanstack/react-router"
import { ExpandIcon, SparklesIcon } from "lucide-react"
import { toast } from "sonner"

import { Button, buttonVariants } from "@/components/ui/button"
import { cn } from "@/lib/utils"
import { SidePanel } from "@/shell/side-panel"

import { carryState } from "./modify-carry"
import { ModifyBody } from "./modify-saved-agent-page"
import type { SavedAgent } from "./queries"
import { useDescribe } from "./use-describe"

function ModifyPanel({
  agent,
  onClose,
  trigger,
}: {
  agent: SavedAgent
  onClose: () => void
  trigger: RefObject<HTMLButtonElement | null>
}) {
  const session = useDescribe({ agentId: agent.id, baseVersion: agent.version })
  return (
    <SidePanel
      title="Modify agent"
      kind="modify-agent"
      description={agent.name}
      onClose={onClose}
      trigger={trigger}
      controls={
        <Link
          to="/agents/saved/$savedAgentId/modify"
          params={{ savedAgentId: agent.id }}
          state={carryState(session.turns, session.staleRequests)}
          className={cn(buttonVariants({ variant: "ghost", size: "sm" }))}
        >
          <ExpandIcon aria-hidden="true" />
          Open full page
        </Link>
      }
    >
      <ModifyBody
        agent={agent}
        session={session}
        variant="panel"
        onApplied={() => {
          toast.success(`Applied the change to ${agent.name}`)
          onClose()
        }}
      />
    </SidePanel>
  )
}

export function ModifyButton({ agent }: { agent: SavedAgent }) {
  const trigger = useRef<HTMLButtonElement>(null)
  const [open, setOpen] = useState(false)
  return (
    <>
      <Button ref={trigger} variant="outline" onClick={() => setOpen(true)}>
        <SparklesIcon aria-hidden="true" />
        Modify agent
      </Button>
      {open ? (
        <ModifyPanel
          agent={agent}
          onClose={() => setOpen(false)}
          trigger={trigger}
        />
      ) : null}
    </>
  )
}

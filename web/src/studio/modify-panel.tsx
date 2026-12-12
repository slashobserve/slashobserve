import { useRef, useState } from "react"
import { Link } from "@tanstack/react-router"
import { ExpandIcon, SparklesIcon } from "lucide-react"
import { toast } from "sonner"

import { Button, buttonVariants } from "@/components/ui/button"
import { cn } from "@/lib/utils"
import { SidePanel } from "@/shell/side-panel"

import { ModifyBody } from "./modify-saved-agent-page"
import type { SavedAgent } from "./queries"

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
        <SidePanel
          title="Modify agent"
          kind="modify-agent"
          description={agent.name}
          onClose={() => setOpen(false)}
          trigger={trigger}
          controls={
            <Link
              to="/agents/saved/$savedAgentId/modify"
              params={{ savedAgentId: agent.id }}
              className={cn(buttonVariants({ variant: "ghost", size: "sm" }))}
            >
              <ExpandIcon aria-hidden="true" />
              Open full page
            </Link>
          }
        >
          <ModifyBody
            agent={agent}
            variant="panel"
            onApplied={() => {
              toast.success(`Applied the change to ${agent.name}`)
              setOpen(false)
            }}
          />
        </SidePanel>
      ) : null}
    </>
  )
}

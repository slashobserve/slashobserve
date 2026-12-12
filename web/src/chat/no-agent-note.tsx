import { Link } from "@tanstack/react-router"
import { PowerOffIcon } from "lucide-react"

import { useServerOffers } from "@/api/me"

import { ImportLink } from "./import-link"

export function NoAgentNote() {
  return useServerOffers().builtin_agent ? <NoModelNote /> : <AgentOffNote />
}

export function AgentOffNote() {
  return (
    <div className="flex w-full items-center gap-2.5 rounded-card bg-muted px-3.5 py-2.5 text-13">
      <PowerOffIcon
        aria-hidden="true"
        className="size-3.5 flex-none text-muted-foreground"
      />
      <p className="flex-1">The built-in agent is off.</p>
      <Link
        to="/agents"
        search={{ connect: "1" }}
        className="underline underline-offset-3"
      >
        Connect an agent
      </Link>
    </div>
  )
}

function NoModelNote() {
  return (
    <div className="w-full rounded-card border bg-background px-4 py-3.5 text-13">
      <p className="font-medium">No model is connected to this server.</p>
      <p className="text-muted-foreground">
        Set <code className="font-mono text-xs">SLASHOBSERVE_LLM_PROVIDER</code>{" "}
        and restart the server to build dashboards from a chat.
      </p>
      <div className="mt-2 -ml-2.5">
        <ImportLink />
      </div>
    </div>
  )
}

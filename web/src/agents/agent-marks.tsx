import { BotIcon, KeyRoundIcon, NetworkIcon } from "lucide-react"

import { AuthorMark } from "@/components/author-mark"
import { markOf, observeAgentMark } from "@/lib/author"

import type { AgentListItem, ConnectedRow, ServiceAccountRow } from "./queries"
import { presenceLabel, type Presence } from "./stats"

export function PresenceStatus({
  presence,
  lastSeenAt,
}: {
  presence: Presence
  lastSeenAt: string | null
}) {
  return (
    <span className="inline-flex items-center gap-1.5">
      {presence !== "offline" ? (
        <span
          aria-hidden="true"
          className="size-1.5 flex-none rounded-full bg-status-ok"
        />
      ) : null}
      {presenceLabel(presence, lastSeenAt)}
    </span>
  )
}

export function grantMark(row: Pick<ConnectedRow, "grant_id" | "client_name">) {
  return markOf({
    kind: "user",
    id: row.grant_id,
    name: row.client_name,
    origin: "mcp",
    client: row.client_name,
    run_id: null,
  })
}

export function accountMark(row: Pick<ServiceAccountRow, "id" | "name">) {
  return markOf({
    kind: "service_account",
    id: row.id,
    name: row.name,
    origin: null,
    client: null,
    run_id: null,
  })
}

const iconClass = "grid size-6 flex-none place-items-center rounded-full"

export function AgentRowMark({ row }: { row: AgentListItem }) {
  switch (row.kind) {
    case "builtin":
      return <AuthorMark mark={observeAgentMark} />
    case "saved":
      return (
        <span
          aria-hidden="true"
          className={`${iconClass} bg-primary-container text-on-primary-container`}
        >
          <BotIcon className="size-3.5" />
        </span>
      )
    case "mcp":
      return (
        <AuthorMark
          mark={grantMark({
            grant_id: row.grant_id ?? row.id,
            client_name: row.name,
          })}
        />
      )
    case "service_account":
      return (
        <span aria-hidden="true" className={iconClass}>
          <KeyRoundIcon className="size-4" />
        </span>
      )
    case "a2a":
      return (
        <span aria-hidden="true" className={iconClass}>
          <NetworkIcon className="size-4" />
        </span>
      )
  }
}

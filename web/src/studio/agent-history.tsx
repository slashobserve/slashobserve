import { useInfiniteQuery } from "@tanstack/react-query"

import { loadProblemText } from "@/api/errors"
import { AuthorMark } from "@/components/author-mark"
import { LoadProblem } from "@/components/load-problem"
import { RelativeTime } from "@/components/relative-time"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { markOfAuthor } from "@/lib/author"
import { uniqueById } from "@/lib/unique-by-id"

import {
  savedAgentVersionsQuery,
  type SavedAgent,
  type SavedAgentVersion,
} from "./queries"

const fieldText: Record<string, string> = {
  name: "name",
  instructions: "instructions",
  datasource_uids: "datasources",
  folder_ids: "folders",
  tools: "tools",
  tell_user_ids: "who it tells",
  tell_team_ids: "who it tells",
  model: "model",
  effort: "effort",
  cost_cap_usd: "budget",
  monthly_cap_usd: "budget",
  triggers: "triggers",
}

function changedText(changed: readonly string[]): string {
  const names = [
    ...new Set(changed.map((f) => fieldText[f] ?? f.replaceAll("_", " "))),
  ]
  return names.length === 0 ? "Changed" : `Changed ${names.join(", ")}`
}

function actorName(actor: SavedAgentVersion["actor"]): string {
  if (actor.name !== null && actor.name !== "") return actor.name
  if (actor.kind === "system") return "SlashObserve"
  return "Someone no longer here"
}

type MarkKind = "user" | "service_account"

function Entry({
  title,
  name,
  markKind,
  markId,
  at,
  detail,
}: {
  title: string
  name: string
  markKind: MarkKind
  markId: string
  at: string
  detail: string
}) {
  return (
    <li className="flex items-start gap-2.5 px-4 py-2.5 text-13">
      <AuthorMark
        mark={markOfAuthor({ kind: markKind, id: markId, name })}
        size={20}
        className="mt-px"
      />
      <div className="min-w-0 flex-1">
        <p className="flex flex-wrap items-center gap-x-1.5">
          <span className="font-medium">{title}</span>
          <span className="text-muted-foreground">
            by {name} <RelativeTime iso={at} />
          </span>
        </p>
        <p className="text-xs wrap-anywhere text-muted-foreground">{detail}</p>
      </div>
    </li>
  )
}

export function AgentHistory({ agent }: { agent: SavedAgent }) {
  const query = useInfiniteQuery(savedAgentVersionsQuery(agent.id))
  const versions = uniqueById(query.data?.pages, (page) => page.versions)
  if (query.data === undefined) {
    if (query.isError) {
      return (
        <LoadProblem
          title="Could not load the history"
          detail={loadProblemText(query.error)}
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      )
    }
    return <Skeleton aria-busy="true" className="h-24 rounded-card" />
  }
  return (
    <div className="flex flex-col gap-3">
      <ol
        aria-label="Versions"
        className="flex flex-col divide-y overflow-hidden rounded-card border bg-card"
      >
        {versions.map((version) => (
          <Entry
            key={version.id}
            title={
              version.version === null
                ? "An earlier change"
                : `Version ${version.version}`
            }
            name={actorName(version.actor)}
            markKind={
              version.actor.kind === "service_account"
                ? "service_account"
                : "user"
            }
            markId={version.actor.id ?? version.id}
            at={version.at}
            detail={changedText(version.changed)}
          />
        ))}
        {query.hasNextPage ? null : (
          <Entry
            title="Version 1"
            name={agent.owner.name}
            markKind={agent.owner.kind}
            markId={agent.owner.id}
            at={agent.created_at}
            detail="Created the agent"
          />
        )}
      </ol>
      {query.hasNextPage ? (
        <div>
          <Button
            variant="outline"
            size="sm"
            disabled={query.isFetchingNextPage}
            focusableWhenDisabled
            onClick={() => void query.fetchNextPage()}
          >
            Show more
          </Button>
        </div>
      ) : null}
    </div>
  )
}

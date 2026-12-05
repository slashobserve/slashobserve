import { Link, useNavigate } from "@tanstack/react-router"
import { toast } from "sonner"

import { Button } from "@/components/ui/button"
import { RelativeTime } from "@/components/relative-time"
import type { Finding } from "@/findings/queries"
import { dashboardLink, observationLink } from "@/lib/links"
import {
  describeSubmitError,
  useCreateObserveRequest,
  type ObserveRequest,
} from "@/observe/queries"

export type ExistingMatch = NonNullable<Finding["existing"]>[number]

const gradeText = {
  same: "Covers this",
  related: "Covers part of it",
} as const

function MatchLink({ match }: { match: ExistingMatch }) {
  return match.kind === "dashboard" ? (
    <Link
      {...dashboardLink(match.id, match.title)}
      className="font-medium underline-offset-2 hover:underline"
    >
      {match.title}
    </Link>
  ) : (
    <Link
      {...observationLink(match.id)}
      className="font-medium underline-offset-2 hover:underline"
    >
      {match.title}
    </Link>
  )
}

function sameRun(
  request: Pick<ObserveRequest, "chat_id" | "scope" | "model" | "effort">
) {
  const { scope } = request
  return {
    ...(request.chat_id === null ? {} : { chatId: request.chat_id }),
    ...(request.model == null ? {} : { model: request.model }),
    ...(request.effort == null ? {} : { effort: request.effort }),
    ...(scope === null
      ? {}
      : {
          datasourceUids: scope.datasource_uids,
          services: scope.services,
          ...(scope.from === null || scope.to === null
            ? {}
            : { from: scope.from, to: scope.to }),
        }),
  }
}

export function ExistingMatches({
  matches,
  prompt,
  request,
}: {
  matches: readonly ExistingMatch[]
  prompt: string | null
  request: Pick<ObserveRequest, "chat_id" | "scope" | "model" | "effort">
}) {
  const create = useCreateObserveRequest()
  const navigate = useNavigate()
  const busy = create.isPending || create.isSuccess
  if (matches.length === 0) return null
  return (
    <div className="flex flex-col gap-2 rounded-card border px-3.5 py-3 text-[13px]">
      <p>
        {matches.some((match) => match.grade === "same")
          ? "This already exists, so nothing new was built."
          : "Something close already exists, so nothing new was built."}
      </p>
      <ul className="flex flex-col gap-1.5">
        {matches.map((match) => (
          <li key={`${match.kind}-${match.id}`} className="flex flex-col">
            <span>
              <MatchLink match={match} />
              <span className="text-muted-foreground">
                {" "}
                {match.kind === "dashboard" ? "Dashboard" : "Observation"},{" "}
                {gradeText[match.grade].toLowerCase()}
              </span>
            </span>
            <span className="text-muted-foreground">
              {match.folder.title}, {match.owner}, changed{" "}
              <RelativeTime iso={match.changed_at} />
              {match.changed_by === "" ? "" : ` by ${match.changed_by}`}
            </span>
          </li>
        ))}
      </ul>
      {prompt === null ? null : (
        <div>
          <Button
            variant="outline"
            size="sm"
            disabled={busy}
            aria-busy={busy}
            onClick={() =>
              create.mutate(
                {
                  prompt,
                  kind: "ask",
                  buildNew: true,
                  ...sameRun(request),
                },
                {
                  onSuccess: (request) =>
                    void navigate({
                      to: "/c/$requestId",
                      params: { requestId: request.id },
                    }),
                  onError: (cause) =>
                    toast.error(describeSubmitError(cause).message),
                }
              )
            }
          >
            {busy ? "Building" : "Build a new one anyway"}
          </Button>
        </div>
      )}
    </div>
  )
}

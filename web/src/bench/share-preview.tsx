import { useId, useState } from "react"
import { queryOptions, useQuery } from "@tanstack/react-query"

import { api } from "@/api/client"
import { problemText, unwrap } from "@/api/errors"
import { sharePreviewKeys, type ShareTo } from "@/api/keys"
import { StatusLabel } from "@/components/status-label"
import { Button } from "@/components/ui/button"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { describeRange } from "@/lib/time"
import { sharePreviewQuery, type ObserveRequest } from "@/observe/queries"

import { checkedText, datasourceNames, notCheckedText } from "./claims-model"
import {
  notSharedText,
  refusedTargetsText,
  restrictedText,
  sharedSummary,
  shareTargetChoices,
  shareTargetText,
} from "./share-model"

const shareTargetLimit = 50

function shareTargetsQuery(requestId: string) {
  return queryOptions({
    queryKey: sharePreviewKeys.targets(requestId),
    queryFn: ({ signal }) =>
      api
        .GET("/observe/{id}/share-targets", {
          params: {
            path: { id: requestId },
            query: { state: "open", limit: shareTargetLimit },
          },
          signal,
        })
        .then(unwrap),
    staleTime: 0,
    gcTime: 0,
    retry: false,
  })
}

const shareProblems = {
  codes: {
    already_shared: "This answer is already shared.",
    not_shareable: "This answer cannot be shared.",
    no_answer: "This run has no answer to share.",
    restricted_answer:
      "This answer read a datasource only Admins can query, so it stays here.",
    restricted_content:
      "This answer read a datasource only Admins can query, so it stays here.",
    invalid_thread: "That thread cannot take this answer.",
  },
  fallback: "The answer could not be shared.",
}

function ObservationChoice({
  requestId,
  value,
  onChange,
}: {
  requestId: string
  value: string | null
  onChange: (id: string) => void
}) {
  const labelId = useId()
  const list = useQuery(shareTargetsQuery(requestId))
  if (list.data === undefined) {
    return (
      <p className="text-muted-foreground">
        {list.isError
          ? problemText(list.error, { codes: shareProblems.codes })
          : "Loading the observations you can share into..."}
      </p>
    )
  }
  const choices = shareTargetChoices(list.data)
  const refused = refusedTargetsText(list.data)
  if (choices.length === 0) {
    return (
      <p className="text-muted-foreground">
        There is no open observation you can comment in. Create one from the
        answer first.
      </p>
    )
  }
  return (
    <div className="flex flex-col gap-1">
      <span id={labelId} className="text-muted-foreground">
        Share into
      </span>
      <Select
        value={value}
        onValueChange={(next) => {
          if (typeof next === "string") onChange(next)
        }}
        items={choices}
      >
        <SelectTrigger aria-labelledby={labelId} className="w-full">
          <SelectValue placeholder="Choose an observation" />
        </SelectTrigger>
        <SelectContent>
          {choices.map((choice) => (
            <SelectItem
              key={choice.value}
              value={choice.value}
              disabled={choice.disabled}
            >
              {choice.label}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
      {refused === null ? null : (
        <p className="text-xs text-muted-foreground">{refused}</p>
      )}
    </div>
  )
}

function PreviewBody({
  requestId,
  to,
  sharing,
  problem,
  onShare,
}: {
  requestId: string
  to: ShareTo
  sharing: boolean
  problem: unknown
  onShare: () => void
}) {
  const preview = useQuery(sharePreviewQuery(requestId, to))
  const data = preview.data
  if (data === undefined) {
    return (
      <p className="text-muted-foreground">
        {preview.isError
          ? problemText(preview.error, shareProblems)
          : "Loading what people will see..."}
      </p>
    )
  }
  const names = datasourceNames({
    checked_datasources: data.shared.checked_datasources,
    not_checked: data.shared.not_checked,
  })
  const restricted = restrictedText(data.restricted)
  const refused = data.restricted?.refused === true
  return (
    <div className="flex flex-col gap-2.5">
      <p>
        <span className="text-muted-foreground">Share into </span>
        {shareTargetText(data.target)}
      </p>
      <div className="flex flex-col gap-1 rounded-control border px-3 py-2">
        <p className="text-xs text-muted-foreground">
          What people there will see · {describeRange(data.from, data.to, [])}
        </p>
        <p className="font-medium wrap-anywhere">{data.question}</p>
        <p className="wrap-anywhere">{data.shared.lead}</p>
        <p className="text-xs text-muted-foreground">
          {sharedSummary(data.shared)}
        </p>
        {data.shared.checked.length === 0 ? null : (
          <p className="text-xs text-muted-foreground">
            Checked {checkedText(data.shared.checked, names)}
          </p>
        )}
        {data.shared.not_checked.length === 0 ? null : (
          <p className="text-xs text-muted-foreground">
            Not checked{" "}
            {data.shared.not_checked
              .map((item) => notCheckedText(item, names))
              .join(" · ")}
          </p>
        )}
      </div>
      <p className="text-xs text-muted-foreground">
        {notSharedText(data.not_shared)}
      </p>
      {restricted === null ? null : (
        <StatusLabel tone={refused ? "critical" : "warning"}>
          <span>{restricted}</span>
        </StatusLabel>
      )}
      {problem === null || problem === undefined ? null : (
        <p role="alert" className="text-xs text-destructive">
          {problemText(problem, shareProblems)}
        </p>
      )}
      <div>
        <Button
          size="sm"
          disabled={refused || sharing}
          aria-busy={sharing || undefined}
          onClick={onShare}
        >
          Share answer
        </Button>
      </div>
    </div>
  )
}

export type SharePick = ShareTo | { observation: "choose" }

export function SharePreviewCard({
  requestId,
  pick,
  sharing,
  problem,
  onShare,
  onCancel,
}: {
  requestId: ObserveRequest["id"]
  pick: SharePick
  sharing: boolean
  problem: unknown
  onShare: (to: ShareTo) => void
  onCancel: () => void
}) {
  const [observationId, setObservationId] = useState<string | null>(null)
  const to: ShareTo | null =
    "observation" in pick
      ? observationId === null
        ? null
        : { observationId }
      : pick
  return (
    <section
      aria-label="Share this answer"
      className="flex flex-col gap-2.5 rounded-card border px-3.5 py-3 text-[13px]"
    >
      <div className="flex items-center justify-between gap-2">
        <h3 className="font-medium">Share this answer</h3>
        <Button variant="ghost" size="xs" onClick={onCancel}>
          Cancel
        </Button>
      </div>
      {"observation" in pick ? (
        <ObservationChoice
          requestId={requestId}
          value={observationId}
          onChange={setObservationId}
        />
      ) : null}
      {to === null ? null : (
        <PreviewBody
          requestId={requestId}
          to={to}
          sharing={sharing}
          problem={problem}
          onShare={() => onShare(to)}
        />
      )}
    </section>
  )
}

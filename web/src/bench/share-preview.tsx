import { useId, useMemo, useState } from "react"
import { useInfiniteQuery, useQuery } from "@tanstack/react-query"

import { loadProblemText, problemText } from "@/api/errors"
import type { ShareTo } from "@/api/keys"
import { StatusLabel } from "@/components/status-label"
import { Button } from "@/components/ui/button"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { datasourcesQuery } from "@/datasources/queries"
import { describeRange } from "@/lib/time"
import { observationsInfiniteQuery } from "@/observations/queries"
import { sharePreviewQuery, type ObserveRequest } from "@/observe/queries"

import { checkedText, notCheckedText } from "./claims-model"
import {
  notSharedText,
  restrictedText,
  sharedSummary,
  shareTargetText,
} from "./share-model"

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
  value,
  onChange,
}: {
  value: string | null
  onChange: (id: string) => void
}) {
  const labelId = useId()
  const list = useInfiniteQuery(observationsInfiniteQuery({ state: "open" }))
  const items = list.data?.pages[0]?.observations ?? []
  if (list.data === undefined) {
    return (
      <p className="text-muted-foreground">
        {list.isError
          ? loadProblemText(list.error)
          : "Loading your open observations..."}
      </p>
    )
  }
  if (items.length === 0) {
    return (
      <p className="text-muted-foreground">
        There is no open observation to share into. Create one from the answer
        first.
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
        items={items.map((item) => ({ value: item.id, label: item.title }))}
      >
        <SelectTrigger aria-labelledby={labelId} className="w-full">
          <SelectValue placeholder="Choose an observation" />
        </SelectTrigger>
        <SelectContent>
          {items.map((item) => (
            <SelectItem key={item.id} value={item.id}>
              {item.title}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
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
  const listed =
    (preview.data?.shared.checked.length ?? 0) +
    (preview.data?.shared.not_checked.length ?? 0)
  const datasources = useQuery({
    ...datasourcesQuery(),
    staleTime: 60_000,
    enabled: listed > 0,
  })
  const names = useMemo(
    () =>
      new Map(
        (datasources.data ?? []).map((datasource) => [
          datasource.uid,
          datasource.name,
        ])
      ),
    [datasources.data]
  )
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
        <ObservationChoice value={observationId} onChange={setObservationId} />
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

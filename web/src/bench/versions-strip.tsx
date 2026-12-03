import { useState } from "react"
import { useQuery } from "@tanstack/react-query"

import { loadProblemText } from "@/api/errors"
import { StatusLabel } from "@/components/status-label"
import { Button } from "@/components/ui/button"
import { observeRequestQuery, type ObserveRequest } from "@/observe/queries"

import { compareClaims, movedCountText, versionText } from "./versions"

function CompareRows({
  current,
  againstId,
  againstText,
}: {
  current: ObserveRequest
  againstId: string
  againstText: string
}) {
  const against = useQuery(observeRequestQuery(againstId))
  if (against.data === undefined) {
    return (
      <p className="text-[13px] text-muted-foreground">
        {against.isError
          ? loadProblemText(against.error)
          : "Loading the other version..."}
      </p>
    )
  }
  const before = against.data.finding?.claims ?? []
  const after = current.finding?.claims ?? []
  if (before.length === 0 && after.length === 0) {
    return (
      <p className="text-[13px] text-muted-foreground">
        Neither version listed its answer as claims, so there is nothing to line
        up.
      </p>
    )
  }
  const rows = compareClaims(before, after)
  return (
    <div className="flex flex-col gap-2 text-[13px]">
      <p className="text-muted-foreground">{movedCountText(rows)}</p>
      <div className="grid grid-cols-2 gap-x-3 text-xs text-muted-foreground">
        <span>{againstText}</span>
        <span>This run</span>
      </div>
      <ul aria-label="Claims compared" className="flex flex-col gap-1.5">
        {rows.map((row, index) => (
          <li
            key={index}
            className="grid grid-cols-2 gap-x-3 border-t pt-1.5 wrap-anywhere"
          >
            <span
              className={row.before === null ? "text-muted-foreground" : ""}
            >
              {row.before?.text ?? "No claim"}
            </span>
            <span className="flex flex-col gap-0.5">
              <span
                className={row.after === null ? "text-muted-foreground" : ""}
              >
                {row.after?.text ?? "No claim"}
              </span>
              {row.moved ? (
                <StatusLabel tone="warning">
                  <span className="text-xs">Moved</span>
                </StatusLabel>
              ) : null}
            </span>
          </li>
        ))}
      </ul>
    </div>
  )
}

export function VersionsStrip({ request }: { request: ObserveRequest }) {
  const versions = request.versions ?? []
  const others = versions.filter((version) => version.id !== request.id)
  const [againstId, setAgainstId] = useState<string | null>(null)
  const [comparing, setComparing] = useState(false)
  if (versions.length < 2 || others.length === 0) return null
  const zone = request.scope?.time_zone ?? undefined
  const now = new Date()
  const chosen =
    others.find((version) => version.id === againstId) ?? others.at(-1)
  return (
    <section
      aria-label="Versions of this question"
      className="flex flex-col gap-2 border-t pt-2.5"
    >
      <div className="flex flex-wrap items-center gap-2 text-[13px]">
        <span className="text-muted-foreground">
          {versions.length} runs of this question
        </span>
        <ul className="contents">
          {versions.map((version) => {
            const current = version.id === request.id
            return (
              <li key={version.id}>
                <Button
                  variant="outline"
                  size="xs"
                  aria-pressed={current ? undefined : chosen?.id === version.id}
                  aria-current={current || undefined}
                  disabled={current}
                  className="aria-pressed:bg-muted"
                  onClick={() => {
                    setAgainstId(version.id)
                    setComparing(true)
                  }}
                >
                  {current
                    ? `This run · ${versionText(version, now, zone)}`
                    : versionText(version, now, zone)}
                </Button>
              </li>
            )
          })}
        </ul>
        <Button
          variant="ghost"
          size="xs"
          aria-expanded={comparing}
          onClick={() => setComparing(!comparing)}
        >
          {comparing ? "Hide comparison" : "Compare"}
        </Button>
      </div>
      {comparing && chosen !== undefined ? (
        <CompareRows
          current={request}
          againstId={chosen.id}
          againstText={versionText(chosen, now, zone)}
        />
      ) : null}
    </section>
  )
}

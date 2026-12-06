import type { ReactNode } from "react"
import { useQuery } from "@tanstack/react-query"
import { LoaderCircleIcon } from "lucide-react"

import { loadProblemText } from "@/api/errors"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Button } from "@/components/ui/button"
import { Skeleton } from "@/components/ui/skeleton"
import { datasourcesQuery } from "@/datasources/queries"
import { foldersQuery } from "@/folders/queries"

import { BacktestResult } from "./backtest-result"
import { changedLine } from "./describe-state"
import { draftBacktestQuery, type SavedAgentDraft } from "./queries"
import { Muted } from "./section"
import { usdText } from "./state"
import { cooldownText, triggerSentence } from "./trigger-text"
import type { CreateTrigger } from "./triggers"

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-0.5 sm:flex-row sm:gap-4">
      <dt className="w-24 shrink-0 text-xs font-semibold text-muted-foreground sm:pt-0.5">
        {label}
      </dt>
      <dd className="flex min-w-0 flex-1 flex-col gap-0.5 text-[13px] wrap-anywhere">
        {children}
      </dd>
    </div>
  )
}

function TriggerBacktest({
  trigger,
  draft,
  label,
}: {
  trigger: CreateTrigger
  draft: SavedAgentDraft
  label: string
}) {
  const query = useQuery(
    draftBacktestQuery({
      trigger,
      datasource_uids: draft.datasource_uids,
      cost_cap_usd: draft.cost_cap_usd,
    })
  )
  return (
    <div className="flex flex-col gap-1.5">
      <p className="text-[13px] font-medium">{label}</p>
      {query.data !== undefined ? (
        <BacktestResult result={query.data} />
      ) : query.isError ? (
        <Muted>
          Could not replay this trigger: {loadProblemText(query.error)}
        </Muted>
      ) : (
        <Skeleton aria-busy="true" className="h-16 rounded-card" />
      )}
    </div>
  )
}

type Props = {
  draft: SavedAgentDraft
  saving: boolean
  problem: string | null
  onSave: () => void
  onEdit: () => void
  onDiscard: () => void
}

export function DraftCard({
  draft,
  saving,
  problem,
  onSave,
  onEdit,
  onDiscard,
}: Props) {
  const datasources = useQuery(datasourcesQuery()).data
  const folders = useQuery(foldersQuery()).data
  const datasourceName = (uid: string) =>
    datasources?.find((d) => d.uid === uid)?.name ?? uid
  const folderTitle = (id: string) =>
    folders?.find((f) => f.id === id)?.title ?? id
  const changed = changedLine(draft)
  const reads = [
    ...draft.datasource_uids.map((uid) => ({
      key: `datasource:${uid}`,
      name: datasourceName(uid),
    })),
    ...draft.folder_ids.map((id) => ({
      key: `folder:${id}`,
      name: folderTitle(id),
    })),
  ]
  return (
    <section
      aria-label={`Agent draft ${draft.number}`}
      className="flex flex-col gap-4 rounded-card border p-4"
    >
      <header className="flex flex-wrap items-baseline justify-between gap-2">
        <div className="flex min-w-0 flex-col">
          <p className="text-xs text-muted-foreground">
            Agent draft · Draft {draft.number}
          </p>
          <h2 className="text-base font-semibold wrap-anywhere">
            {draft.name}
          </h2>
        </div>
        <span className="text-xs text-muted-foreground">Not saved</span>
      </header>
      <dl className="flex flex-col gap-3">
        <Row label="Brief">
          <span className="whitespace-pre-wrap">{draft.instructions}</span>
        </Row>
        <Row label="Acts as">{draft.acts_as.name}</Row>
        <Row label="Reads">
          {reads.length === 0 ? (
            <span>Everything you can read</span>
          ) : (
            reads.map((read) => <span key={read.key}>{read.name}</span>)
          )}
        </Row>
        <Row label="Tools">
          {draft.tools.length === 0 ? (
            <span>Only saving its finding</span>
          ) : (
            <span>{draft.tools.join(", ")}</span>
          )}
        </Row>
        <Row label="Wakes on">
          {draft.triggers.length === 0 ? (
            <span>Nothing. People run it by hand.</span>
          ) : (
            draft.triggers.map((trigger, index) => (
              <span key={index} className="flex flex-col">
                <span>{triggerSentence(trigger, folderTitle)}</span>
                {trigger.cooldown_seconds === undefined ? null : (
                  <span className="text-xs text-muted-foreground">
                    {cooldownText(trigger.cooldown_seconds)}
                  </span>
                )}
              </span>
            ))
          )}
        </Row>
        <Row label="Writes to">
          <span>Its own observation, {draft.writes_to.observation_title}</span>
        </Row>
        <Row label="Budget">
          {usdText(draft.cost_cap_usd)} a run, {usdText(draft.monthly_cap_usd)}{" "}
          a month
        </Row>
      </dl>
      {changed === "" ? null : (
        <p className="text-xs font-medium text-foreground">{changed}</p>
      )}
      {draft.triggers.length === 0 ? null : (
        <section className="flex flex-col gap-2">
          <h3 className="text-sm font-semibold">Backtest, last 7 days</h3>
          {draft.triggers.map((trigger, index) => (
            <TriggerBacktest
              key={`${index}:${JSON.stringify(trigger)}`}
              trigger={trigger}
              draft={draft}
              label={triggerSentence(trigger, folderTitle)}
            />
          ))}
        </section>
      )}
      {draft.left_out.length === 0 ? null : (
        <Muted>
          Left out, because you cannot use it: {draft.left_out.join(", ")}.
        </Muted>
      )}
      <Muted>Only tools and datasources you can use were picked.</Muted>
      {problem === null ? null : (
        <Alert variant="destructive">
          <AlertDescription>{problem}</AlertDescription>
        </Alert>
      )}
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="outline" disabled={saving} onClick={onDiscard}>
          Discard
        </Button>
        <Button variant="outline" disabled={saving} onClick={onEdit}>
          Edit in Manual
        </Button>
        <Button disabled={saving} aria-busy={saving} onClick={onSave}>
          {saving ? (
            <LoaderCircleIcon
              aria-hidden="true"
              className="motion-safe:animate-spin"
            />
          ) : null}
          Save agent
        </Button>
      </div>
    </section>
  )
}

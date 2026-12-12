import { useId, useState, type ReactNode } from "react"
import { useIsFetching, useQuery, useQueryClient } from "@tanstack/react-query"
import { LoaderCircleIcon } from "lucide-react"

import { loadProblemText } from "@/api/errors"
import { savedAgentKeys } from "@/api/keys"
import { Alert, AlertDescription } from "@/components/ui/alert"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Skeleton } from "@/components/ui/skeleton"
import { datasourcesQuery } from "@/datasources/queries"
import { foldersQuery } from "@/folders/queries"
import { useNarrow } from "@/lib/use-narrow"
import { SidePanel } from "@/shell/side-panel"

import {
  BacktestChart,
  BacktestNotes,
  backtestSummary,
} from "./backtest-result"
import { draftBacktestQuery, type SavedAgentDraft } from "./queries"
import { Muted } from "./section"
import { usdText } from "./state"
import { cooldownText, triggerSentence } from "./trigger-text"
import type { CreateTrigger } from "./triggers"

const windows = [
  { value: "86400", label: "Last 24 hours" },
  { value: "604800", label: "Last 7 days" },
  { value: "2592000", label: "Last 30 days" },
]

const defaultWindow = "604800"

function Row({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="grid grid-cols-[84px_minmax(0,1fr)] items-start gap-3 py-1 text-13">
      <dt className="leading-6 text-muted-foreground">{label}</dt>
      <dd className="flex min-h-6 min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1 wrap-anywhere">
        {children}
      </dd>
    </div>
  )
}

function NotSet() {
  return <span className="leading-6 text-muted-foreground">Not set</span>
}

function TriggerBacktest({
  trigger,
  draft,
  label,
  windowSeconds,
}: {
  trigger: CreateTrigger
  draft: SavedAgentDraft
  label: string
  windowSeconds: number
}) {
  const query = useQuery(
    draftBacktestQuery(
      {
        trigger,
        datasource_uids: draft.datasource_uids,
        cost_cap_usd: draft.cost_cap_usd,
      },
      windowSeconds
    )
  )
  return (
    <li className="flex flex-col gap-2 border-t pt-3 pb-1">
      <div className="flex flex-wrap items-baseline gap-x-2 text-13">
        <span className="min-w-0 flex-1">{label}</span>
        <span
          role="status"
          className="text-xs whitespace-nowrap text-muted-foreground"
        >
          {query.data === undefined ? null : backtestSummary(query.data)}
        </span>
      </div>
      {trigger.cooldown_seconds === undefined ? null : (
        <Muted>{cooldownText(trigger.cooldown_seconds)}</Muted>
      )}
      {query.data !== undefined ? (
        <>
          <BacktestNotes result={query.data} />
          {query.data.kind === "rule" ? (
            <BacktestChart result={query.data} />
          ) : null}
        </>
      ) : query.isError ? (
        <Muted>
          Could not replay this trigger: {loadProblemText(query.error)}
        </Muted>
      ) : (
        <Skeleton aria-busy="true" className="h-16 rounded-card" />
      )}
    </li>
  )
}

function WakesOn({
  draft,
  folderTitle,
}: {
  draft: SavedAgentDraft
  folderTitle: (id: string) => string
}) {
  const queryClient = useQueryClient()
  const [picked, setPicked] = useState(defaultWindow)
  const [applied, setApplied] = useState(defaultWindow)
  const replaying =
    useIsFetching({ queryKey: savedAgentKeys.draftBacktests }) > 0

  function backtest() {
    void queryClient.invalidateQueries({
      queryKey: savedAgentKeys.draftBacktests,
      refetchType: picked === applied ? "active" : "none",
    })
    setApplied(picked)
  }

  return (
    <section aria-labelledby="draft-wakes-on" className="flex flex-col">
      <div className="flex items-center gap-2 pt-3 pb-2">
        <h3 id="draft-wakes-on" className="flex-1 text-13 font-semibold">
          Wakes on
        </h3>
        {draft.triggers.length === 0 ? null : (
          <>
            <Select
              items={windows}
              value={picked}
              onValueChange={(next: string | null) =>
                setPicked(next ?? defaultWindow)
              }
            >
              <SelectTrigger aria-label="Backtest range" className="w-36">
                <SelectValue />
              </SelectTrigger>
              <SelectContent alignItemWithTrigger={false} align="end">
                {windows.map((item) => (
                  <SelectItem key={item.value} value={item.value}>
                    {item.label}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
            <Button
              variant="outline"
              disabled={replaying}
              aria-busy={replaying}
              onClick={backtest}
            >
              Backtest
            </Button>
          </>
        )}
      </div>
      {draft.triggers.length === 0 ? (
        <p className="text-13 text-muted-foreground">
          No triggers. People run it by hand.
        </p>
      ) : (
        <ul className="flex flex-col">
          {draft.triggers.map((trigger, index) => (
            <TriggerBacktest
              key={`${index}:${JSON.stringify(trigger)}`}
              trigger={trigger}
              draft={draft}
              label={triggerSentence(trigger, folderTitle)}
              windowSeconds={Number(applied)}
            />
          ))}
        </ul>
      )}
    </section>
  )
}

type Props = {
  draft: SavedAgentDraft | null
  drafting: boolean
  saving: boolean
  problem: string | null
  onSave: () => void
  onDiscard: () => void
  title?: string
  description?: string
  saveLabel?: string
  saveDisabled?: boolean
  changes?: ReactNode
  inline?: boolean
}

export function DraftPanel({
  draft,
  drafting,
  saving,
  problem,
  onSave,
  onDiscard,
  title: givenTitle,
  description: givenDescription,
  saveLabel = "Save agent",
  saveDisabled = false,
  changes,
  inline = false,
}: Props) {
  const narrow = useNarrow()
  const titleId = useId()
  const datasources = useQuery(datasourcesQuery()).data
  const folders = useQuery(foldersQuery()).data
  const datasourceName = (uid: string) =>
    datasources?.find((d) => d.uid === uid)?.name ?? uid
  const folderTitle = (id: string) =>
    folders?.find((f) => f.id === id)?.title ?? id
  const reads =
    draft === null
      ? []
      : [
          ...draft.datasource_uids.map((uid) => ({
            key: `datasource:${uid}`,
            name: datasourceName(uid),
          })),
          ...draft.folder_ids.map((id) => ({
            key: `folder:${id}`,
            name: folderTitle(id),
          })),
        ]

  const busy = saving || drafting
  const title = givenTitle ?? draft?.name ?? "New agent"
  const description =
    draft === null
      ? undefined
      : (givenDescription ?? `Draft ${draft.number} · not saved`)
  const controls = (
    <>
      {draft === null ? null : (
        <Button variant="ghost" disabled={busy} onClick={onDiscard}>
          Discard
        </Button>
      )}
      <Button
        disabled={draft === null || busy || saveDisabled}
        aria-busy={saving}
        onClick={onSave}
      >
        {saving ? (
          <LoaderCircleIcon
            aria-hidden="true"
            className="motion-safe:animate-spin"
          />
        ) : null}
        {saveLabel}
      </Button>
    </>
  )
  const body = (
    <>
      {problem === null ? null : (
        <Alert variant="destructive">
          <AlertDescription>{problem}</AlertDescription>
        </Alert>
      )}
      {changes}
      <div className="flex flex-col">
        <dl className="flex flex-col">
          <Row label="Watches">
            {draft === null ? (
              <NotSet />
            ) : (
              <span className="leading-normal whitespace-pre-wrap">
                {draft.instructions}
              </span>
            )}
          </Row>
          <Row label="Reads">
            {draft === null ? (
              <NotSet />
            ) : reads.length === 0 ? (
              <span className="leading-6">Everything you can read</span>
            ) : (
              reads.map((read) => <Badge key={read.key}>{read.name}</Badge>)
            )}
          </Row>
          <Row label="Tools">
            {draft === null ? (
              <NotSet />
            ) : draft.tools.length === 0 ? (
              <span className="leading-6">Only saving its answer</span>
            ) : (
              draft.tools.map((tool) => (
                <Badge key={tool} className="font-mono">
                  {tool}
                </Badge>
              ))
            )}
          </Row>
          <Row label="Budget">
            {draft === null ? (
              <NotSet />
            ) : (
              <span className="leading-6">
                {usdText(draft.cost_cap_usd)} a run,{" "}
                {usdText(draft.monthly_cap_usd)} a month
              </span>
            )}
          </Row>
        </dl>
        {draft === null ? (
          <section aria-labelledby="draft-wakes-on" className="flex flex-col">
            <h3 id="draft-wakes-on" className="pt-3 pb-2 text-13 font-semibold">
              Wakes on
            </h3>
            <p className="text-13 text-muted-foreground">No triggers yet</p>
          </section>
        ) : (
          <WakesOn draft={draft} folderTitle={folderTitle} />
        )}
      </div>
      {draft === null || draft.left_out.length === 0 ? null : (
        <Muted>
          Left out, because you cannot use it: {draft.left_out.join(", ")}.
        </Muted>
      )}
    </>
  )

  if (narrow || inline) {
    if (draft === null) return null
    return (
      <section
        aria-labelledby={titleId}
        className="flex flex-col gap-4 rounded-card border p-4"
      >
        <header className="flex flex-wrap items-start justify-between gap-2">
          <div className="flex min-w-0 flex-col gap-0.5">
            <h2
              id={titleId}
              className="text-[15px] font-semibold wrap-anywhere"
            >
              {title}
            </h2>
            <p className="text-13 text-muted-foreground">{description}</p>
          </div>
          <div className="flex items-center gap-1.5">{controls}</div>
        </header>
        {body}
      </section>
    )
  }

  return (
    <SidePanel
      title={title}
      panelKey="agent-draft"
      kind="agent-draft"
      initialWidth={600}
      takesFocus={false}
      description={description}
      controls={controls}
    >
      {body}
    </SidePanel>
  )
}

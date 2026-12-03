import {
  lazy,
  Suspense,
  useContext,
  useId,
  useMemo,
  useState,
  type ReactNode,
} from "react"
import { useQuery } from "@tanstack/react-query"
import { Link, useNavigate, useParams } from "@tanstack/react-router"
import {
  ChevronDownIcon,
  ChevronUpIcon,
  EllipsisIcon,
  FlagIcon,
  RefreshCwIcon,
} from "lucide-react"
import { toast } from "sonner"

import { Button, buttonVariants } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSub,
  DropdownMenuSubContent,
  DropdownMenuSubTrigger,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { plainTitle } from "@/comments/plain-title"
import { ApiError, problemText, type ProblemTexts } from "@/api/errors"
import { useThreads } from "@/comments/thread-queries"
import { DuplicateAction } from "@/dashboards/duplicate-action"
import { starterNote, useLatestChange } from "@/dashboards/permissions"
import { EvidencePanel } from "@/findings/evidence-panel"
import { MakeDashboardAction, PinAction } from "@/findings/finding-actions"
import { evidencePanels, type Finding } from "@/findings/queries"
import { dashboardLink, observationLink } from "@/lib/links"
import { cn } from "@/lib/utils"
import {
  observeRequestQuery,
  useSaveAnswer,
  useShareAnswer,
  useWithdrawShare,
} from "@/observe/queries"

import { InvestigateMoment, RerunPanel } from "@/bench/answer-actions"
import {
  Claims,
  Coverage,
  EvidenceFigure,
  LeadSentence,
  revealEvidence,
} from "@/bench/claims"
import { SharePreviewCard, type SharePick } from "@/bench/share-preview"
import type { ShareTo } from "@/api/keys"
import {
  evidenceItems,
  leadItem,
  leadMoment,
  leadSentence,
} from "@/bench/claims-model"
import {
  RunEvidenceContext,
  useEvidenceInRail,
  useRailRoute,
} from "@/bench/evidence-context"
import { evidenceDataPanel } from "@/bench/evidence-rail-model"
import { LeadChart } from "@/bench/lead-chart"
import { PinEvidence, PinStatus } from "@/bench/pin-evidence"

import { useRevisionsAsked } from "./revisions-asked"
import { subjectOf } from "./send-plan"

const FindingMarkdown = lazy(() =>
  import("@/findings/finding-markdown").then((module) => ({
    default: module.FindingMarkdown,
  }))
)

const evidenceHeight = 220
const threadLabelLength = 60

type AnswerMenu = {
  shareTarget: string | null
  homeShare?: boolean | undefined
  sharedThreadId: string | null
  showToEveryone?: boolean | undefined
  subjectObservationId: string | null
}

export type RevisionAsked = boolean | string

export const starterCardNote = `${starterNote} Duplicate it to get a copy you can change.`

export const reviseProblems: ProblemTexts = {
  codes: { provisioned: starterNote },
  fallback: "The change could not be asked for. Try again.",
}

type Props = {
  finding: Finding
  requestId: string
  canSave: boolean
  revise?:
    | {
        onRevise: () => Promise<RevisionAsked>
        pending: boolean
        blocked: string | null
        note?: string | undefined
        dashboardId: string
      }
    | undefined
  menu?: AnswerMenu
  chatId?: string | undefined
  actions?: ReactNode
}

export function evidenceChipText(count: number): string {
  return count === 1 ? "1 evidence panel" : `${count} evidence panels`
}

export function EvidenceInSheet({
  requestId,
  count,
  first,
}: {
  requestId: string
  count: number
  first: string
}) {
  const rail = useRailRoute()
  if (rail === null) return null
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      className="hidden narrow:inline-flex"
      onClick={() => rail.pick(requestId, first)}
    >
      Evidence {count}
    </Button>
  )
}

export function EvidenceToggle({
  count,
  unfolded,
  controls,
  onToggle,
}: {
  count: number
  unfolded: boolean
  controls: string
  onToggle: () => void
}) {
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      aria-label={evidenceChipText(count)}
      aria-expanded={unfolded}
      aria-controls={controls}
      onClick={onToggle}
    >
      <span className="narrow:hidden">{evidenceChipText(count)}</span>
      <span className="hidden narrow:inline">Evidence {count}</span>
      {unfolded ? (
        <ChevronUpIcon aria-hidden="true" className="narrow:hidden" />
      ) : (
        <ChevronDownIcon aria-hidden="true" className="narrow:hidden" />
      )}
    </Button>
  )
}

export function threadLabel(body: string): string {
  const text = plainTitle(body).replace(/\s+/g, " ").trim()
  const chars = Array.from(text)
  return chars.length > threadLabelLength
    ? `${chars.slice(0, threadLabelLength - 1).join("")}…`
    : text
}

function toastError(error: Error) {
  toast.error(problemText(error))
}

export function CreateObservation({
  requestId,
  variant,
  className,
}: {
  requestId: string
  variant: "primary" | "outline"
  className?: string | undefined
}) {
  const navigate = useNavigate()
  const save = useSaveAnswer(requestId)
  const busy = save.isPending || save.isSuccess
  return (
    <Button
      type="button"
      variant={variant === "primary" ? "default" : "outline"}
      size="sm"
      className={className}
      disabled={busy}
      aria-busy={busy}
      onClick={() =>
        save.mutate(undefined, {
          onSuccess: (saved) =>
            void navigate(observationLink(saved.observation_id)),
          onError: toastError,
        })
      }
    >
      <FlagIcon aria-hidden="true" />
      {busy ? "Creating the observation" : "Create observation"}
    </Button>
  )
}

function OpenObservation({ observationId }: { observationId: string }) {
  return (
    <Link
      {...observationLink(observationId)}
      className={cn(buttonVariants({ variant: "ghost", size: "sm" }))}
    >
      Open the observation
    </Link>
  )
}

function ThreadChoices({
  target,
  onPick,
}: {
  target: string
  onPick: (threadId: string) => void
}) {
  const { threads, isPending } = useThreads(target)
  const open = threads.filter((entry) => entry.thread.status === "open")
  if (isPending) {
    return <DropdownMenuItem disabled>Loading the threads</DropdownMenuItem>
  }
  if (open.length === 0) {
    return <DropdownMenuItem disabled>No open threads here</DropdownMenuItem>
  }
  return open.map((entry) => (
    <DropdownMenuItem
      key={entry.thread.id}
      onClick={() => onPick(entry.thread.id)}
    >
      <span className="min-w-0 truncate">
        {threadLabel(entry.messages[0]?.body ?? "")}
      </span>
    </DropdownMenuItem>
  ))
}

function Choice({ title, detail }: { title: string; detail: string }) {
  return (
    <span className="flex min-w-0 flex-col">
      <span>{title}</span>
      <span className="text-xs text-muted-foreground">{detail}</span>
    </span>
  )
}

function SharedThreadItem({
  target,
  threadId,
}: {
  target: string
  threadId: string
}) {
  const subject = subjectOf(target)
  const here = useParams({ strict: false }).dashboardId === subject?.id
  const link =
    subject?.kind === "dashboard" ? (
      here ? (
        <Link
          from="/d/$dashboardId/{-$slug}"
          to="."
          search={(prev) => ({
            ...prev,
            tab: undefined,
            chat: undefined,
            thread: threadId,
          })}
        />
      ) : (
        <Link {...dashboardLink(subject.id)} search={{ thread: threadId }} />
      )
    ) : subject?.kind === "observation" ? (
      <Link {...observationLink(subject.id)} />
    ) : null
  if (link === null) return null
  return (
    <DropdownMenuItem render={link}>
      <Choice
        title="Shared in the thread"
        detail="Opens the thread with your question and this answer."
      />
    </DropdownMenuItem>
  )
}

function showDetail(onPage: boolean): string {
  return onPage
    ? "Opens a thread with your question and this answer, and writes the answer onto the page."
    : "Opens a thread with your question and this answer for everyone who can see it."
}

function withdrawDetail(onPage: boolean): string {
  const base =
    "Removes your question and this answer from the thread, and the thread too when sharing opened it, while no one else has written in it."
  return onPage ? `${base} Blocks it already wrote on the page stay.` : base
}

function AnswerMenuButton({
  finding,
  requestId,
  menu,
  sharedHere,
  setSharedHere,
  onPreview,
  written,
  extra,
}: {
  finding: Finding
  requestId: string
  menu: AnswerMenu
  sharedHere: string | null | undefined
  setSharedHere: (threadId: string | null) => void
  onPreview: (pick: SharePick) => void
  written: { shown: boolean; toggle: () => void } | null
  extra: ReactNode
}) {
  const { shareTarget } = menu
  const withdraw = useWithdrawShare(requestId, shareTarget ?? "")
  const sharedThreadId =
    sharedHere === undefined ? menu.sharedThreadId : sharedHere
  const busy = withdraw.isPending
  const shareable =
    finding.observation_id === null ||
    (menu.subjectObservationId !== null &&
      finding.observation_id !== menu.subjectObservationId)
  const onPage =
    shareTarget !== null && subjectOf(shareTarget)?.kind === "observation"

  function shareIn(threadId?: string) {
    onPreview(threadId === undefined ? {} : { threadId })
  }

  function withdrawFrom(threadId: string) {
    withdraw.mutate(threadId, {
      onSuccess: () => {
        setSharedHere(null)
        toast.success("Only you and Admins can see this answer again")
      },
      onError: (error) => {
        if (error instanceof ApiError && error.status === 404) {
          setSharedHere(null)
        }
        toast.error(
          problemText(error, {
            codes: {
              others_wrote:
                "Someone else wrote in the thread, so the answer stays shared.",
            },
            notFound: "This answer is no longer shared in a thread.",
          })
        )
      },
    })
  }

  async function copy() {
    try {
      await writeClipboard(navigator.clipboard, finding.markdown)
      toast.success("Copied the answer")
    } catch {
      toast.error("Could not copy the answer")
    }
  }

  return (
    <DropdownMenu>
      <DropdownMenuTrigger
        render={
          <Button
            type="button"
            variant="ghost"
            size="icon-sm"
            aria-label="Answer actions"
            className="ml-auto text-muted-foreground hover:text-foreground narrow:w-11! narrow:flex-none!"
          />
        }
      >
        <EllipsisIcon aria-hidden="true" />
      </DropdownMenuTrigger>
      <DropdownMenuContent align="end" className="w-[264px]">
        {shareTarget === null &&
        menu.homeShare === true &&
        sharedThreadId === null &&
        finding.observation_id === null ? (
          <DropdownMenuItem
            onClick={() => onPreview({ observation: "choose" })}
          >
            <Choice
              title="Share into an observation"
              detail="Adds your question and this answer to an observation's thread, after you see what people there will read."
            />
          </DropdownMenuItem>
        ) : null}
        {shareTarget === null ? null : sharedThreadId !== null ? (
          <>
            <SharedThreadItem target={shareTarget} threadId={sharedThreadId} />
            <DropdownMenuItem
              disabled={busy}
              onClick={() => withdrawFrom(sharedThreadId)}
            >
              <Choice title="Withdraw" detail={withdrawDetail(onPage)} />
            </DropdownMenuItem>
          </>
        ) : !shareable ? null : (
          <>
            {menu.showToEveryone === false ? null : (
              <DropdownMenuItem disabled={busy} onClick={() => shareIn()}>
                <Choice title="Show to everyone" detail={showDetail(onPage)} />
              </DropdownMenuItem>
            )}
            <DropdownMenuSub>
              <DropdownMenuSubTrigger disabled={busy}>
                <Choice
                  title="Share to thread"
                  detail="Adds your question and this answer to an open thread."
                />
              </DropdownMenuSubTrigger>
              <DropdownMenuSubContent className="w-[264px]">
                <ThreadChoices target={shareTarget} onPick={shareIn} />
              </DropdownMenuSubContent>
            </DropdownMenuSub>
          </>
        )}
        {extra}
        {written === null ? null : (
          <DropdownMenuItem onClick={written.toggle}>
            <Choice
              title={
                written.shown
                  ? "Hide the answer as written"
                  : "Show the answer as written"
              }
              detail="The agent's whole answer, beyond its claims."
            />
          </DropdownMenuItem>
        )}
        <DropdownMenuItem onClick={() => void copy()}>
          <Choice title="Copy answer" detail="Copies the answer as Markdown." />
        </DropdownMenuItem>
      </DropdownMenuContent>
    </DropdownMenu>
  )
}

export function AnswerCard({
  finding,
  requestId,
  canSave,
  revise,
  menu,
  chatId,
  actions,
}: Props) {
  const panels = useMemo(() => evidencePanels(finding), [finding])
  const items = useMemo(() => evidenceItems(finding), [finding])
  const claims = finding.claims ?? []
  const lead = leadSentence(finding)
  const leadEntry = useMemo(() => {
    const item = leadItem(
      finding,
      items,
      (id) => panels.find((panel) => panel.id === id)?.type === "timeseries"
    )
    const panel = item === null ? null : evidenceDataPanel(panels, item.id)
    return item === null || panel === null ? null : { item, panel }
  }, [finding, items, panels])
  const moment = useMemo(() => leadMoment(finding), [finding])
  const run = useContext(RunEvidenceContext)
  const inRun = run?.requestId === requestId
  const [picked, setPicked] = useState<string | null>(null)
  const [unfolded, setUnfolded] = useState(false)
  const [writtenShown, setWrittenShown] = useState(false)
  const [rerunOpen, setRerunOpen] = useState(false)
  const inRail = useEvidenceInRail(requestId)
  const shownInline = unfolded && !inRail
  const inlinePanels = panels.filter((panel) => panel.id !== leadEntry?.item.id)
  const request = useQuery({
    ...observeRequestQuery(requestId),
    enabled: false,
  }).data
  const rerunnable =
    menu !== undefined && request?.allowed_actions.includes("rerun") === true
  const [sharePick, setSharePick] = useState<SharePick | null>(null)
  const [sharedHere, setSharedHere] = useState<string | null | undefined>()
  const share = useShareAnswer(requestId, menu?.shareTarget ?? "")

  function shareTo(to: ShareTo) {
    share.mutate(to, {
      onSuccess: (result) => {
        setSharedHere(result.thread_id)
        setSharePick(null)
        toast.success(
          result.replayed
            ? "This answer is already shared in its thread"
            : to.threadId === undefined && to.observationId === undefined
              ? "Everyone here can see this answer now"
              : "Shared to the thread"
        )
      },
    })
  }
  const [refusal, setRefusal] = useState<string | null>(null)
  const revisionAsked = useRevisionsAsked((state) =>
    state.findingIds.has(finding.id)
  )
  const markAsked = useRevisionsAsked((state) => state.markAsked)
  const evidenceId = useId()
  const blockedId = useId()
  const refusalId = useId()
  const noteId = useId()
  const latest = useLatestChange(revise?.dashboardId ?? null)
  const refused = latest?.content === "none"
  const offered = refused ? undefined : revise
  const starter = refused && latest.provisioned ? revise : undefined
  const blocked = offered?.blocked ?? null
  const reviseNote = offered?.note
  const describedBy =
    [
      blocked === null ? null : blockedId,
      refusal === null ? null : refusalId,
      reviseNote === undefined ? null : noteId,
    ]
      .filter((id) => id !== null)
      .join(" ") || undefined
  const change = finding.suggested_change
  const observationId = finding.observation_id
  const revising = change !== null && offered !== undefined
  const creates = canSave && observationId === null
  const investigates =
    moment !== null && canSave && menu !== undefined && chatId !== undefined

  function pick(id: string) {
    setPicked(id)
    if (id !== leadEntry?.item.id) setUnfolded(true)
    revealEvidence(requestId, id)
  }

  const written = (
    <Suspense
      fallback={<p className="whitespace-pre-wrap">{finding.markdown}</p>}
    >
      <FindingMarkdown markdown={finding.markdown} agent />
    </Suspense>
  )
  return (
    <div
      className={cn(
        "flex flex-col gap-3",
        !inRun && "rounded-card border px-3.5 py-3"
      )}
    >
      {claims.length === 0 ? (
        <div className="text-sm leading-normal">{written}</div>
      ) : (
        <div className="flex flex-col gap-2">
          {lead === null ? null : (
            <LeadSentence lead={lead} finding={finding} />
          )}
          <Claims
            claims={claims}
            items={items}
            selected={picked}
            onPick={pick}
          />
        </div>
      )}
      {change === null ? null : (
        <p className="text-[13px] wrap-anywhere text-muted-foreground">
          Suggested change: {change}
        </p>
      )}
      {leadEntry === null ? null : (
        <LeadChart
          finding={finding}
          requestId={requestId}
          item={leadEntry.item}
          panel={leadEntry.panel}
          moment={moment}
          selected={picked === leadEntry.item.id && !inRail}
        />
      )}
      <Coverage finding={finding} />
      <div className="flex flex-wrap items-center gap-2 narrow:[&>*]:h-11 narrow:[&>*]:flex-1">
        {revising ? (
          <Button
            type="button"
            size="sm"
            disabled={offered.pending || revisionAsked || blocked !== null}
            focusableWhenDisabled
            aria-busy={offered.pending}
            aria-describedby={describedBy}
            onClick={() => {
              setRefusal(null)
              void offered.onRevise().then((asked) => {
                if (typeof asked === "string" && asked !== "") {
                  setRefusal(asked)
                } else if (asked) {
                  markAsked(finding.id)
                }
              })
            }}
          >
            {revisionAsked ? "Revision asked for" : "Revise the dashboard"}
          </Button>
        ) : null}
        {creates ? (
          <CreateObservation
            requestId={requestId}
            variant={revising ? "outline" : "primary"}
            className="narrow:basis-full!"
          />
        ) : null}
        {inRun ? (
          <span className="contents narrow:hidden">
            <PinEvidence requestId={requestId} items={items} />
          </span>
        ) : null}
        {inRail ? (
          <EvidenceInSheet
            requestId={requestId}
            count={items.length}
            first={leadEntry?.item.id ?? items[0]?.id ?? ""}
          />
        ) : inlinePanels.length === 0 ? null : (
          <EvidenceToggle
            count={panels.length}
            unfolded={unfolded}
            controls={evidenceId}
            onToggle={() => setUnfolded(!unfolded)}
          />
        )}
        {rerunnable ? (
          <Button
            type="button"
            variant="outline"
            size="sm"
            aria-expanded={rerunOpen}
            onClick={() => setRerunOpen(!rerunOpen)}
          >
            <RefreshCwIcon aria-hidden="true" />
            Re-run
          </Button>
        ) : null}
        {investigates ? (
          <InvestigateMoment
            chatId={chatId}
            moment={moment}
            finding={finding}
            className="narrow:hidden"
          />
        ) : null}
        {observationId === null ? null : (
          <>
            <PinAction finding={finding} />
            {panels.length > 0 ? (
              <MakeDashboardAction finding={finding} chatId={chatId} />
            ) : null}
            <OpenObservation observationId={observationId} />
          </>
        )}
        {menu === undefined ? (
          actions
        ) : (
          <AnswerMenuButton
            finding={finding}
            requestId={requestId}
            menu={menu}
            sharedHere={sharedHere}
            setSharedHere={setSharedHere}
            onPreview={(pick) => {
              share.reset()
              setSharePick(pick)
            }}
            written={
              claims.length === 0
                ? null
                : {
                    shown: writtenShown,
                    toggle: () => setWrittenShown(!writtenShown),
                  }
            }
            extra={actions}
          />
        )}
      </div>
      {inRun ? <PinStatus requestId={requestId} items={items} /> : null}
      {rerunOpen && rerunnable ? (
        <RerunPanel request={request} onClose={() => setRerunOpen(false)} />
      ) : null}
      {sharePick === null ? null : (
        <SharePreviewCard
          requestId={requestId}
          pick={sharePick}
          sharing={share.isPending}
          problem={share.error}
          onShare={shareTo}
          onCancel={() => setSharePick(null)}
        />
      )}
      {offered === undefined || change === null ? null : (
        <span role="status" className="sr-only">
          {revisionAsked ? "The revision was asked for." : ""}
        </span>
      )}
      {blocked === null || offered === undefined || change === null ? null : (
        <p id={blockedId} className="text-xs text-muted-foreground">
          {blocked}
        </p>
      )}
      {refusal === null || offered === undefined || change === null ? null : (
        <p id={refusalId} role="alert" className="text-xs text-destructive">
          {refusal}
        </p>
      )}
      {reviseNote === undefined || change === null ? null : (
        <p id={noteId} className="text-xs text-muted-foreground">
          {reviseNote}
        </p>
      )}
      {starter !== undefined && change !== null ? (
        <div className="flex flex-wrap items-center gap-2">
          <p className="text-xs text-muted-foreground">{starterCardNote}</p>
          <DuplicateAction dashboardId={starter.dashboardId} />
        </div>
      ) : null}
      {writtenShown && claims.length > 0 ? (
        <section
          aria-label="The answer as written"
          className="border-t pt-2 text-sm leading-normal"
        >
          {written}
        </section>
      ) : null}
      {shownInline ? (
        <div id={evidenceId} className="@container">
          <div className="grid grid-cols-1 gap-2.5 @[640px]:grid-cols-2">
            {inlinePanels.map((panel) => {
              const item = items.find((entry) => entry.id === panel.id)
              const chart = (
                <EvidencePanel
                  findingId={finding.id}
                  panel={panel}
                  from={item?.from ?? finding.from}
                  to={item?.to ?? finding.to}
                  height={evidenceHeight}
                />
              )
              return item === undefined ? (
                <div key={panel.id}>{chart}</div>
              ) : (
                <EvidenceFigure
                  key={panel.id}
                  item={item}
                  requestId={requestId}
                  selected={picked === item.id}
                  panel={panel}
                >
                  {chart}
                </EvidenceFigure>
              )
            })}
          </div>
        </div>
      ) : null}
    </div>
  )
}

async function writeClipboard(
  clipboard: Partial<Clipboard> | undefined,
  text: string
): Promise<void> {
  if (clipboard?.writeText === undefined) throw new Error("unavailable")
  await clipboard.writeText(text)
}

import { useEffect, useRef, useState, type RefObject } from "react"
import { useInfiniteQuery, useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import {
  CalendarClockIcon,
  EllipsisIcon,
  GaugeIcon,
  PlusIcon,
  ZapIcon,
} from "lucide-react"
import { toast } from "sonner"

import { loadProblemText, problemText } from "@/api/errors"
import { LoadProblem } from "@/components/load-problem"
import { RelativeTime } from "@/components/relative-time"
import { StatusLabel } from "@/components/status-label"
import { Alert, AlertDescription } from "@/components/ui/alert"
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog"
import { Button } from "@/components/ui/button"
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu"
import { Skeleton } from "@/components/ui/skeleton"
import { Switch } from "@/components/ui/switch"
import { foldersQuery } from "@/folders/queries"
import { uniqueById } from "@/lib/unique-by-id"

import type { SavedAgent } from "./queries"
import { Card, Muted, Section } from "./section"
import { mayDo } from "./state"
import { TriggerForm } from "./trigger-form"
import {
  kindText,
  quietText,
  ruleStateText,
  ruleStateTone,
  triggerSentence,
} from "./trigger-text"
import {
  savedAgentTriggersQuery,
  savedAgentWakesQuery,
  triggerProblems,
  useDeleteTrigger,
  useUpdateTrigger,
  type SavedAgentTrigger,
  type SavedAgentWake,
} from "./triggers"

function WakeOutcome({ wake }: { wake: SavedAgentWake }) {
  return wake.outcome === "woke" ? (
    <StatusLabel tone="ok">Woke</StatusLabel>
  ) : (
    <StatusLabel tone="none">Not woken</StatusLabel>
  )
}

function WakeDetail({ wake }: { wake: SavedAgentWake }) {
  return (
    <>
      <span className="wrap-anywhere">{wake.summary}</span>
      {wake.outcome === "refused" && wake.reason_text !== null ? (
        <span className="wrap-anywhere text-muted-foreground">
          {wake.reason_text}
        </span>
      ) : null}
      {wake.resolved_at === null ? null : (
        <span className="text-muted-foreground">
          Back to normal <RelativeTime iso={wake.resolved_at} />
        </span>
      )}
    </>
  )
}

function LastFiring({ wake }: { wake: SavedAgentWake | null }) {
  if (wake === null) return <>Not fired yet</>
  return (
    <>
      {wake.outcome === "woke" ? "Woke" : "Not woken"}{" "}
      <RelativeTime iso={wake.fired_at} />
    </>
  )
}

function DeleteTriggerDialog({
  agent,
  trigger,
  open,
  onOpenChange,
  returnFocus,
}: {
  agent: SavedAgent
  trigger: SavedAgentTrigger
  open: boolean
  onOpenChange: (open: boolean) => void
  returnFocus: RefObject<HTMLButtonElement | null>
}) {
  const remove = useDeleteTrigger(agent.id)
  const [problem, setProblem] = useState<string | null>(null)

  function changeOpen(next: boolean) {
    if (!next && remove.isPending) return
    onOpenChange(next)
    if (!next) {
      setProblem(null)
      remove.reset()
    }
  }

  function confirm() {
    setProblem(null)
    remove.mutateAsync(trigger.id).then(
      () => {
        onOpenChange(false)
        toast.success("Deleted the trigger")
      },
      (error: unknown) => setProblem(problemText(error, triggerProblems))
    )
  }

  return (
    <AlertDialog open={open} onOpenChange={changeOpen}>
      <AlertDialogContent finalFocus={returnFocus}>
        <AlertDialogHeader>
          <AlertDialogTitle>Delete this trigger?</AlertDialogTitle>
          <AlertDialogDescription>
            The agent stops waking on it, and its wake history goes with it.
            This cannot be undone.
          </AlertDialogDescription>
        </AlertDialogHeader>
        {problem === null ? null : (
          <Alert variant="destructive">
            <AlertDescription>{problem}</AlertDescription>
          </Alert>
        )}
        <AlertDialogFooter>
          <AlertDialogCancel aria-disabled={remove.isPending}>
            Cancel
          </AlertDialogCancel>
          <AlertDialogAction
            variant="destructive"
            disabled={remove.isPending}
            focusableWhenDisabled
            aria-busy={remove.isPending}
            onClick={confirm}
          >
            Delete trigger
          </AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}

const kindIcon = {
  rule: GaugeIcon,
  event: ZapIcon,
  schedule: CalendarClockIcon,
} as const

function TriggerRow({
  agent,
  trigger,
  sentence,
}: {
  agent: SavedAgent
  trigger: SavedAgentTrigger
  sentence: string
}) {
  const update = useUpdateTrigger(agent.id)
  const [editing, setEditing] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const menuButton = useRef<HTMLButtonElement>(null)
  const refocus = useRef(false)
  const may = mayDo(agent, "update")
  const paused = trigger.state === "paused"
  const status = trigger.rule_status
  const last = trigger.last_firing
  const Icon = kindIcon[trigger.kind]

  useEffect(() => {
    if (editing || !refocus.current) return
    refocus.current = false
    menuButton.current?.focus()
  }, [editing])

  if (editing) {
    return (
      <div className="p-3">
        <TriggerForm
          agent={agent}
          trigger={trigger}
          onClose={() => {
            refocus.current = true
            setEditing(false)
          }}
        />
      </div>
    )
  }
  return (
    <div className="flex min-h-11 items-center gap-2.5 px-3 py-1.5">
      <span
        aria-hidden="true"
        className="grid size-7 flex-none place-items-center rounded-full bg-muted text-muted-foreground"
      >
        <Icon className="size-3.5" />
      </span>
      <div className="min-w-0 flex-1">
        <p className="text-13 wrap-anywhere">
          <span className="sr-only">{kindText[trigger.kind]}: </span>
          {sentence}
        </p>
        <p className="flex flex-wrap items-center gap-x-1.5 text-xs text-muted-foreground">
          {status === null ? null : (
            <>
              <StatusLabel tone={ruleStateTone[status.state]}>
                {ruleStateText[status.state]}
              </StatusLabel>
              <span aria-hidden="true">·</span>
            </>
          )}
          {paused ? (
            <>
              <span>Paused</span>
              <span aria-hidden="true">·</span>
            </>
          ) : null}
          <span>
            <LastFiring wake={last} />
          </span>
          <span aria-hidden="true">·</span>
          <span>{quietText(trigger.cooldown_seconds)}</span>
        </p>
        {last !== null &&
        last.outcome === "refused" &&
        last.reason_text !== null ? (
          <p className="text-xs wrap-anywhere text-muted-foreground">
            {last.reason_text}
          </p>
        ) : null}
      </div>
      {may ? (
        <>
          <Switch
            aria-label={`On: ${sentence}`}
            checked={!paused}
            disabled={update.isPending}
            onCheckedChange={(on) =>
              update.mutate(
                {
                  triggerId: trigger.id,
                  body: { state: on ? "active" : "paused" },
                },
                {
                  onError: (error) =>
                    toast.error(problemText(error, triggerProblems)),
                }
              )
            }
          />
          <DropdownMenu>
            <DropdownMenuTrigger
              render={
                <Button
                  ref={menuButton}
                  variant="ghost"
                  size="icon-sm"
                  aria-label={`More for ${sentence}`}
                />
              }
            >
              <EllipsisIcon aria-hidden="true" />
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-40">
              <DropdownMenuItem onClick={() => setEditing(true)}>
                Edit trigger
              </DropdownMenuItem>
              <DropdownMenuItem
                variant="destructive"
                onClick={() => setDeleting(true)}
              >
                Delete trigger
              </DropdownMenuItem>
            </DropdownMenuContent>
          </DropdownMenu>
          <DeleteTriggerDialog
            agent={agent}
            trigger={trigger}
            open={deleting}
            onOpenChange={setDeleting}
            returnFocus={menuButton}
          />
        </>
      ) : null}
    </div>
  )
}

export function TriggersCard({ agent }: { agent: SavedAgent }) {
  const query = useQuery(savedAgentTriggersQuery(agent.id))
  const folders = useQuery(foldersQuery()).data
  const [adding, setAdding] = useState(false)
  const folderTitle = (id: string) =>
    folders?.find((folder) => folder.id === id)?.title ?? "one folder"
  const triggers = query.data
  const may = mayDo(agent, "update") && triggers !== undefined
  return (
    <Card
      title="Wakes on"
      actions={
        may && !adding ? (
          <Button variant="ghost" size="sm" onClick={() => setAdding(true)}>
            <PlusIcon aria-hidden="true" />
            Add trigger
          </Button>
        ) : null
      }
    >
      {triggers === undefined ? (
        query.isError ? (
          <div className="p-4">
            <LoadProblem
              title="Could not load the triggers"
              detail={loadProblemText(query.error)}
              retrying={query.isFetching}
              onRetry={() => void query.refetch()}
            />
          </div>
        ) : (
          <Skeleton className="m-4 h-8" />
        )
      ) : triggers.length === 0 && !adding ? (
        <p className="px-4 py-3 text-13 text-muted-foreground">
          Nothing wakes it yet. It runs only when someone presses Run now.
        </p>
      ) : (
        <ul className="flex flex-col divide-y">
          {triggers.map((trigger) => (
            <li key={trigger.id}>
              <TriggerRow
                agent={agent}
                trigger={trigger}
                sentence={triggerSentence(trigger, folderTitle)}
              />
            </li>
          ))}
          {adding ? (
            <li className="p-3">
              <TriggerForm agent={agent} onClose={() => setAdding(false)} />
            </li>
          ) : null}
        </ul>
      )}
    </Card>
  )
}

export function WakeHistory({ agentId }: { agentId: string }) {
  const query = useInfiniteQuery(savedAgentWakesQuery(agentId))
  const wakes = uniqueById(query.data?.pages, (page) => page.wakes)
  if (query.isError && query.data === undefined) {
    return (
      <Section title="Wake history">
        <LoadProblem
          title="Could not load the wake history"
          detail={loadProblemText(query.error)}
          retrying={query.isFetching}
          onRetry={() => void query.refetch()}
        />
      </Section>
    )
  }
  if (query.data === undefined) return null
  return (
    <Section title="Wake history">
      {wakes.length === 0 ? (
        <Muted>No trigger has woken or been refused yet.</Muted>
      ) : (
        <ul className="flex flex-col divide-y rounded-card border">
          {wakes.map((wake) => (
            <li
              key={wake.id}
              className="flex flex-col gap-0.5 px-3 py-2 text-13"
            >
              <span className="flex flex-wrap items-center justify-between gap-x-4">
                <span className="flex items-center gap-3">
                  <WakeOutcome wake={wake} />
                  <span className="text-muted-foreground">
                    {kindText[wake.trigger_kind]}
                  </span>
                </span>
                <span className="flex items-center gap-3 text-muted-foreground">
                  <RelativeTime iso={wake.fired_at} />
                  {wake.run_id === null ? null : (
                    <Link
                      to="/c/$requestId"
                      params={{ requestId: wake.run_id }}
                      className="text-foreground underline underline-offset-4"
                    >
                      Open run
                    </Link>
                  )}
                </span>
              </span>
              <WakeDetail wake={wake} />
            </li>
          ))}
        </ul>
      )}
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
    </Section>
  )
}

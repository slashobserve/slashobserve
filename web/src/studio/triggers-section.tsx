import { useRef, useState } from "react"
import { useInfiniteQuery, useQuery } from "@tanstack/react-query"
import { Link } from "@tanstack/react-router"
import { PlusIcon } from "lucide-react"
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
import { foldersQuery } from "@/folders/queries"
import { uniqueById } from "@/lib/unique-by-id"

import type { SavedAgent } from "./queries"
import { Muted, Section } from "./section"
import { mayDo } from "./state"
import { TriggerForm } from "./trigger-form"
import {
  cooldownText,
  kindText,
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

function LastFiring({ wake }: { wake: SavedAgentWake }) {
  return (
    <p className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-[13px]">
      <WakeOutcome wake={wake} />
      <RelativeTime iso={wake.fired_at} />
      <WakeDetail wake={wake} />
    </p>
  )
}

function DeleteTriggerButton({
  agent,
  trigger,
}: {
  agent: SavedAgent
  trigger: SavedAgentTrigger
}) {
  const opener = useRef<HTMLButtonElement>(null)
  const remove = useDeleteTrigger(agent.id)
  const [open, setOpen] = useState(false)
  const [problem, setProblem] = useState<string | null>(null)

  function changeOpen(next: boolean) {
    if (!next && remove.isPending) return
    setOpen(next)
    if (!next) {
      setProblem(null)
      remove.reset()
    }
  }

  function confirm() {
    setProblem(null)
    remove.mutateAsync(trigger.id).then(
      () => {
        setOpen(false)
        toast.success("Deleted the trigger")
      },
      (error: unknown) => setProblem(problemText(error, triggerProblems))
    )
  }

  return (
    <>
      <Button
        ref={opener}
        variant="outline"
        size="sm"
        aria-label="Delete trigger"
        onClick={() => setOpen(true)}
      >
        Delete
      </Button>
      <AlertDialog open={open} onOpenChange={changeOpen}>
        <AlertDialogContent finalFocus={opener}>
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
    </>
  )
}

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
  const may = mayDo(agent, "update")
  const paused = trigger.state === "paused"
  const status = trigger.rule_status

  if (editing) {
    return (
      <TriggerForm
        agent={agent}
        trigger={trigger}
        onClose={() => setEditing(false)}
      />
    )
  }
  return (
    <div className="flex flex-col gap-1.5 px-3 py-2.5">
      <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2">
        <p className="min-w-0 text-[13px]">
          <span className="text-muted-foreground">
            {kindText[trigger.kind]}
          </span>{" "}
          <span className="font-medium wrap-anywhere">{sentence}</span>
        </p>
        {may ? (
          <span className="flex items-center gap-2">
            <Button
              variant="outline"
              size="sm"
              aria-label={paused ? "Resume trigger" : "Pause trigger"}
              disabled={update.isPending}
              onClick={() =>
                update.mutate(
                  {
                    triggerId: trigger.id,
                    body: { state: paused ? "active" : "paused" },
                  },
                  {
                    onError: (error) =>
                      toast.error(problemText(error, triggerProblems)),
                  }
                )
              }
            >
              {paused ? "Resume" : "Pause"}
            </Button>
            <Button
              variant="outline"
              size="sm"
              aria-label="Edit trigger"
              onClick={() => setEditing(true)}
            >
              Edit
            </Button>
            <DeleteTriggerButton agent={agent} trigger={trigger} />
          </span>
        ) : null}
      </div>
      <p className="flex flex-wrap items-center gap-x-4 gap-y-0.5 text-[13px]">
        <StatusLabel tone={paused ? "none" : "ok"}>
          {paused ? "Paused" : "Active"}
        </StatusLabel>
        {status === null ? null : (
          <StatusLabel tone={ruleStateTone[status.state]}>
            {ruleStateText[status.state]}
          </StatusLabel>
        )}
        <span className="text-muted-foreground">
          {cooldownText(trigger.cooldown_seconds)}
        </span>
      </p>
      {paused && may ? (
        <Muted>It wakes the agent only after you resume it.</Muted>
      ) : null}
      {trigger.last_firing === null ? (
        <Muted>It has not fired yet.</Muted>
      ) : (
        <LastFiring wake={trigger.last_firing} />
      )}
    </div>
  )
}

function AddTrigger({ agent }: { agent: SavedAgent }) {
  const [adding, setAdding] = useState(false)
  if (adding) {
    return <TriggerForm agent={agent} onClose={() => setAdding(false)} />
  }
  return (
    <div>
      <Button variant="outline" onClick={() => setAdding(true)}>
        <PlusIcon aria-hidden="true" />
        Add trigger
      </Button>
    </div>
  )
}

export function TriggersSection({ agent }: { agent: SavedAgent }) {
  const query = useQuery(savedAgentTriggersQuery(agent.id))
  const folders = useQuery(foldersQuery()).data
  const folderTitle = (id: string) =>
    folders?.find((folder) => folder.id === id)?.title ?? "one folder"
  const triggers = query.data
  return (
    <Section title="Wakes on">
      {triggers === undefined ? (
        query.isError ? (
          <LoadProblem
            title="Could not load the triggers"
            detail={loadProblemText(query.error)}
            retrying={query.isFetching}
            onRetry={() => void query.refetch()}
          />
        ) : null
      ) : triggers.length === 0 ? (
        <Muted>
          Nothing wakes it yet. It runs only when someone presses Run now.
        </Muted>
      ) : (
        <ul className="flex flex-col divide-y rounded-card border">
          {triggers.map((trigger) => (
            <li key={trigger.id}>
              <TriggerRow
                agent={agent}
                trigger={trigger}
                sentence={triggerSentence(trigger, folderTitle)}
              />
            </li>
          ))}
        </ul>
      )}
      {mayDo(agent, "update") && triggers !== undefined ? (
        <AddTrigger agent={agent} />
      ) : null}
    </Section>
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
              className="flex flex-col gap-0.5 px-3 py-2 text-[13px]"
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

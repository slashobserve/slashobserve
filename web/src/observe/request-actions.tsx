import { useId, useState } from "react"
import { useQuery } from "@tanstack/react-query"
import { PlayIcon, SquareIcon } from "lucide-react"
import { toast } from "sonner"

import { Button } from "@/components/ui/button"
import { Label } from "@/components/ui/label"
import { Textarea } from "@/components/ui/textarea"

import { problemText } from "@/api/errors"
import { RerunForm } from "@/bench/rerun-form"
import type { RerunWindow } from "@/bench/step-model"
import { agentZone } from "@/lib/time"
import { cn } from "@/lib/utils"

import { cancelErrorText, continueErrorText, continueNoteError } from "./build"
import {
  observeRequestQuery,
  useCancelRequest,
  useConcludeRequest,
  useContinueRequest,
  useRerunRequest,
  useResumeRequest,
  type ObserveRequest,
} from "./queries"

const extraCallsDefault = 20

function runControlErrorText(error: unknown, fallback: string): string {
  return problemText(error, {
    codes: {
      not_concludable: "The investigation is no longer running.",
      not_continuable: "This investigation can no longer be continued.",
      forbidden_role: "Only an Admin can continue a replay.",
    },
    fallback,
  })
}

export function ConcludeButton({
  request,
}: {
  request: Pick<
    ObserveRequest,
    "id" | "allowed_actions" | "conclude_requested_at"
  >
}) {
  const conclude = useConcludeRequest(request.id)
  const asked = request.conclude_requested_at !== null || conclude.isSuccess
  if (!request.allowed_actions.includes("conclude") && !asked) return null
  return (
    <Button
      variant="outline"
      size="xs"
      disabled={asked || conclude.isPending}
      aria-busy={conclude.isPending}
      onClick={() =>
        conclude.mutate(undefined, {
          onError: (error) =>
            toast.error(
              runControlErrorText(
                error,
                "The investigation could not conclude."
              )
            ),
        })
      }
    >
      {asked ? "Concluding" : "Conclude now"}
    </Button>
  )
}

export function ConcludeStoppedButton({
  request,
  onConcluded,
}: {
  request: Pick<ObserveRequest, "id" | "allowed_actions">
  onConcluded: (next: ObserveRequest) => void
}) {
  const conclude = useConcludeRequest(request.id)
  if (!request.allowed_actions.includes("conclude")) return null
  return (
    <Button
      size="sm"
      disabled={conclude.isPending}
      aria-busy={conclude.isPending}
      onClick={() =>
        conclude.mutate(undefined, {
          onSuccess: onConcluded,
          onError: (error) =>
            toast.error(
              runControlErrorText(
                error,
                "The investigation could not conclude."
              )
            ),
        })
      }
    >
      Conclude with what it has
    </Button>
  )
}

export function MoreCallsButton({
  request,
  onContinued,
}: {
  request: Pick<ObserveRequest, "id" | "allowed_actions"> & {
    kind?: ObserveRequest["kind"] | undefined
  }
  onContinued: (next: ObserveRequest) => void
}) {
  const proceed = useContinueRequest(request.id)
  if (
    request.kind !== "investigate" ||
    !request.allowed_actions.includes("continue")
  ) {
    return null
  }
  return (
    <Button
      variant="outline"
      size="sm"
      disabled={proceed.isPending}
      aria-busy={proceed.isPending}
      onClick={() =>
        proceed.mutate(
          { extraCalls: extraCallsDefault },
          {
            onSuccess: onContinued,
            onError: (error) =>
              toast.error(
                runControlErrorText(
                  error,
                  "The investigation could not be continued."
                )
              ),
          }
        )
      }
    >
      Continue with {extraCallsDefault} more calls
    </Button>
  )
}

export function ResumeButton({
  request,
  onResumed,
}: {
  request: Pick<ObserveRequest, "id" | "allowed_actions">
  onResumed: (next: ObserveRequest) => void
}) {
  const resume = useResumeRequest(request.id)
  if (!request.allowed_actions.includes("resume")) return null
  return (
    <Button
      variant="outline"
      size="sm"
      disabled={resume.isPending}
      aria-busy={resume.isPending}
      onClick={() =>
        resume.mutate(undefined, {
          onSuccess: onResumed,
          onError: (error) =>
            toast.error(
              runControlErrorText(error, "The run could not resume.")
            ),
        })
      }
    >
      <PlayIcon aria-hidden="true" />
      Resume
    </Button>
  )
}

export function RerunControl({
  request,
  admin,
  onRerun,
}: {
  request: Pick<
    ObserveRequest,
    "id" | "allowed_actions" | "from" | "to" | "as_of" | "scope"
  >
  admin: boolean
  onRerun: (next: ObserveRequest) => void
}) {
  const [open, setOpen] = useState(false)
  const rerun = useRerunRequest(request.id)
  if (!request.allowed_actions.includes("rerun")) return null
  if (!open) {
    return (
      <Button
        variant="outline"
        size="sm"
        className="self-start"
        aria-expanded={false}
        onClick={() => {
          rerun.reset()
          setOpen(true)
        }}
      >
        Re-run
      </Button>
    )
  }
  return (
    <RerunForm
      request={request}
      admin={admin}
      pending={rerun.isPending}
      problem={rerun.error}
      onCancel={() => setOpen(false)}
      onSubmit={(input) =>
        rerun.mutate(input, {
          onSuccess: (next) => {
            setOpen(false)
            onRerun(next)
          },
        })
      }
    />
  )
}

export function StepRerunButton({
  request,
  label,
  window,
  quiet = false,
  onRerun,
}: {
  request: Pick<ObserveRequest, "id" | "allowed_actions" | "scope">
  label: string
  window: RerunWindow
  quiet?: boolean
  onRerun: (next: ObserveRequest) => void
}) {
  const rerun = useRerunRequest(request.id)
  if (!request.allowed_actions.includes("rerun")) return null
  return (
    <Button
      type="button"
      variant={quiet ? "ghost" : "outline"}
      size="sm"
      disabled={rerun.isPending}
      aria-busy={rerun.isPending}
      onClick={() =>
        rerun.mutate(
          {
            from: window.from,
            to: window.to,
            timeZone: request.scope?.time_zone ?? agentZone(undefined),
          },
          {
            onSuccess: onRerun,
            onError: (error) =>
              toast.error(
                problemText(error, {
                  fallback: "The question could not be asked again.",
                })
              ),
          }
        )
      }
    >
      {label}
    </Button>
  )
}

function useCancelRun(id: string) {
  const cancel = useCancelRequest(id)
  function run() {
    cancel.mutate(undefined, {
      onError: (error) => toast.error(cancelErrorText(error)),
    })
  }
  return { pending: cancel.isPending, run }
}

export function CancelRequestButton({
  request,
}: {
  request: Pick<ObserveRequest, "id" | "can_cancel" | "state">
}) {
  const cancel = useCancelRun(request.id)
  if (!request.can_cancel) return null
  const canceling = request.state === "canceling" || cancel.pending
  return (
    <Button
      variant="outline"
      size="sm"
      disabled={canceling}
      aria-busy={cancel.pending}
      onClick={cancel.run}
    >
      {canceling ? "Canceling" : "Cancel run"}
    </Button>
  )
}

export function CancelWaitingButton({
  request,
}: {
  request: Pick<ObserveRequest, "id" | "can_cancel" | "state">
}) {
  const cancel = useCancelRun(request.id)
  if (!request.can_cancel) return null
  const canceling = request.state === "canceling" || cancel.pending
  return (
    <Button
      type="button"
      variant="outline"
      size="xs"
      disabled={canceling}
      aria-busy={cancel.pending}
      onClick={cancel.run}
    >
      {canceling ? "Canceling" : "Cancel"}
    </Button>
  )
}

export function RunStopButton({
  request,
}: {
  request: Pick<ObserveRequest, "id" | "can_cancel" | "state">
}) {
  const cancel = useCancelRun(request.id)
  if (!request.can_cancel) return null
  const stopping = request.state === "canceling" || cancel.pending
  return (
    <Button
      type="button"
      variant="outline"
      size="sm"
      disabled={stopping}
      aria-busy={cancel.pending}
      onClick={cancel.run}
    >
      <SquareIcon aria-hidden="true" />
      {stopping ? "Stopping" : "Stop"}
    </Button>
  )
}

export function StopRequestButton({
  requestId,
  variant = "icon",
  className,
}: {
  requestId: string
  variant?: "icon" | "text"
  className?: string | undefined
}) {
  const request = useQuery(observeRequestQuery(requestId)).data
  const cancel = useCancelRun(requestId)
  if (request === undefined || !request.can_cancel) return null
  const stopping = request.state === "canceling" || cancel.pending
  if (variant === "text") {
    return (
      <Button
        type="button"
        variant="outline"
        size="xs"
        disabled={stopping}
        aria-busy={cancel.pending}
        onClick={cancel.run}
      >
        {stopping ? "Stopping" : "Stop"}
      </Button>
    )
  }
  return (
    <Button
      type="button"
      size="icon"
      className={cn("size-8", className)}
      aria-label={stopping ? "Stopping" : "Stop the run"}
      disabled={stopping}
      aria-busy={cancel.pending}
      onClick={cancel.run}
    >
      <SquareIcon />
    </Button>
  )
}

export function ContinueBuildButton({
  request,
  onContinued,
}: {
  request: Pick<ObserveRequest, "id" | "allowed_actions"> & {
    kind?: ObserveRequest["kind"] | undefined
  }
  onContinued: (next: ObserveRequest) => void
}) {
  const [open, setOpen] = useState(false)
  const [note, setNote] = useState("")
  const noteId = useId()
  const errorId = useId()
  const proceed = useContinueRequest(request.id)
  const allowed =
    request.kind !== "investigate" &&
    request.allowed_actions.includes("continue")
  if (!allowed) return null
  const noteError = continueNoteError(note)
  const busy = proceed.isPending

  function close() {
    setOpen(false)
    setNote("")
  }

  return (
    <div className="flex w-full max-w-xl flex-col items-start gap-2 sm:w-auto">
      <Button
        variant="outline"
        size="sm"
        aria-expanded={open}
        disabled={busy}
        onClick={() => (open ? close() : setOpen(true))}
      >
        Continue
      </Button>
      {open ? (
        <form
          className="flex w-full flex-col gap-2"
          onSubmit={(event) => {
            event.preventDefault()
            if (noteError !== null || busy) return
            proceed.mutate(
              { note },
              {
                onSuccess: (next) => {
                  close()
                  onContinued(next)
                },
                onError: (error) => toast.error(continueErrorText(error)),
              }
            )
          }}
        >
          <Label htmlFor={noteId}>Note for the agent (optional)</Label>
          <Textarea
            id={noteId}
            value={note}
            onChange={(event) => setNote(event.target.value)}
            aria-invalid={noteError !== null}
            aria-describedby={noteError === null ? undefined : errorId}
            disabled={busy}
          />
          {noteError !== null ? (
            <p id={errorId} role="alert" className="text-destructive">
              {noteError}
            </p>
          ) : null}
          <div className="flex flex-wrap items-center gap-2">
            <Button
              type="submit"
              size="sm"
              disabled={noteError !== null || busy}
              aria-busy={busy}
            >
              {busy ? "Continuing" : "Continue build"}
            </Button>
            <Button
              type="button"
              variant="outline"
              size="sm"
              disabled={busy}
              onClick={close}
            >
              Cancel
            </Button>
          </div>
        </form>
      ) : null}
    </div>
  )
}

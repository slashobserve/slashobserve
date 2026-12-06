import { useId, useState } from "react"

import { problemText } from "@/api/errors"
import { RunKindChip, RunStateChip } from "@/bench/run-parts"
import { Button } from "@/components/ui/button"
import { Textarea } from "@/components/ui/textarea"
import { refInputOf, withContext } from "@/conversation/context-refs"
import { useSentChoice, withModelChoice } from "@/conversation/model-choice"
import { cleanText } from "@/lib/user-text"
import { maxPromptLength } from "@/prompts/rules"

import {
  queuedTurnProblem,
  queuedView,
  useQueueTurn,
  useRemoveQueuedTurn,
  type QueuedTurn,
} from "./queued-turn"

function problemOf(error: unknown): string {
  return (
    queuedTurnProblem(error) ??
    problemText(error, { fallback: "The follow-up could not be changed." })
  )
}

export function QueuedTurnRow({
  chatId,
  queued,
}: {
  chatId: string
  queued: QueuedTurn
}) {
  const view = queuedView(queued)
  const [editing, setEditing] = useState(false)
  const [text, setText] = useState(queued.prompt)
  const [problem, setProblem] = useState<string | null>(null)
  const queue = useQueueTurn()
  const remove = useRemoveQueuedTurn(chatId)
  const sentChoice = useSentChoice()
  const fieldId = useId()
  const problemId = useId()
  const busy = queue.isPending || remove.isPending
  const editable = editing && view.changes

  function save() {
    const prompt = cleanText(text)
    if (prompt === "") {
      setProblem("Write the follow-up, or remove it.")
      return
    }
    if (Array.from(prompt).length > maxPromptLength) {
      setProblem(`Use at most ${maxPromptLength} characters.`)
      return
    }
    queue.mutate(
      withModelChoice(
        {
          chatId,
          prompt,
          kind: queued.kind,
          ...withContext(queued.context.map(refInputOf)),
        },
        sentChoice()
      ),
      {
        onSuccess: () => {
          setEditing(false)
          setProblem(null)
        },
        onError: (error) => setProblem(problemOf(error)),
      }
    )
  }

  return (
    <section
      aria-label="Queued follow-up"
      className="flex min-w-0 flex-col gap-2 rounded-card border border-dashed px-3.5 py-2.5 text-[13px]"
    >
      <div className="flex min-w-0 flex-wrap items-center gap-x-2.5 gap-y-1.5">
        <RunKindChip kind={view.kind} />
        <RunStateChip state={view.state} />
        {editable ? null : (
          <span className="min-w-0 flex-1 basis-48 font-medium break-words whitespace-pre-wrap">
            {queued.prompt}
          </span>
        )}
        {view.changes ? (
          editable ? null : (
            <span className="ml-auto flex flex-none items-center gap-1">
              <Button
                type="button"
                variant="ghost"
                size="xs"
                disabled={busy}
                onClick={() => {
                  setText(queued.prompt)
                  setProblem(null)
                  setEditing(true)
                }}
              >
                Edit
              </Button>
              <Button
                type="button"
                variant="ghost"
                size="xs"
                disabled={busy}
                aria-busy={remove.isPending || undefined}
                onClick={() => {
                  setProblem(null)
                  remove.mutate(undefined, {
                    onError: (error) => setProblem(problemOf(error)),
                  })
                }}
              >
                Remove
              </Button>
            </span>
          )
        ) : (
          <span className="ml-auto flex-none text-xs text-muted-foreground">
            It can no longer change.
          </span>
        )}
      </div>
      {editable ? (
        <form
          className="flex flex-col gap-2"
          onSubmit={(event) => {
            event.preventDefault()
            save()
          }}
        >
          <label htmlFor={fieldId} className="sr-only">
            Queued follow-up
          </label>
          <Textarea
            id={fieldId}
            value={text}
            autoFocus
            readOnly={queue.isPending}
            aria-invalid={problem !== null || undefined}
            aria-describedby={problem === null ? undefined : problemId}
            onChange={(event) => {
              setText(event.target.value)
              setProblem(null)
            }}
            onKeyDown={(event) => {
              if (event.key === "Escape") {
                event.preventDefault()
                setEditing(false)
                setProblem(null)
              }
            }}
          />
          <div className="flex items-center justify-end gap-2">
            <Button
              type="button"
              variant="ghost"
              size="sm"
              disabled={queue.isPending}
              onClick={() => {
                setEditing(false)
                setProblem(null)
              }}
            >
              Cancel
            </Button>
            <Button
              type="submit"
              size="sm"
              disabled={queue.isPending}
              aria-busy={queue.isPending || undefined}
            >
              Save
            </Button>
          </div>
        </form>
      ) : null}
      {problem === null ? null : (
        <p id={problemId} role="alert" className="text-xs text-status-critical">
          {problem}
        </p>
      )}
    </section>
  )
}

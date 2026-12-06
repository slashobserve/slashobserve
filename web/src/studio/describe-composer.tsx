import { useId, useRef, useState, type KeyboardEvent } from "react"
import { ArrowUpIcon, LoaderCircleIcon } from "lucide-react"

import { Button } from "@/components/ui/button"
import { useCoarsePointer } from "@/lib/coarse-pointer"
import { sendsOnEnter } from "@/lib/shortcuts"

import { describeExamples } from "./describe-state"

type Props = {
  revising: boolean
  pending: boolean
  problem: string | null
  onSend: (request: string) => Promise<boolean>
  examples?: boolean
}

const startPlaceholder = "Watch checkout for errors and slow requests…"
const revisePlaceholder = 'Ask for a change, like "only during business hours"'
const helperText = "Observe Agent drafts it. Nothing runs until you save."

export function DescribeComposer({
  revising,
  pending,
  problem,
  onSend,
  examples = false,
}: Props) {
  const errorId = useId()
  const helperId = useId()
  const field = useRef<HTMLTextAreaElement | null>(null)
  const coarse = useCoarsePointer()
  const [text, setText] = useState("")
  const label = revising ? "Ask for a change" : "Describe the agent"
  const sendLabel = revising ? "Ask for the change" : "Draft the agent"

  async function send() {
    if (pending) return
    if (await onSend(text)) setText("")
    field.current?.focus()
  }

  function onKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (!sendsOnEnter(event, coarse)) return
    event.preventDefault()
    void send()
  }

  return (
    <div className="flex w-full flex-col gap-2">
      <form
        aria-label={revising ? "Change the draft" : "Describe an agent"}
        onSubmit={(event) => {
          event.preventDefault()
          void send()
        }}
        className="flex w-full items-end gap-2 rounded-card border border-input bg-background p-2 focus-within:ring-2 focus-within:ring-ring has-aria-invalid:border-destructive"
      >
        <textarea
          ref={field}
          aria-label={label}
          aria-describedby={`${helperId}${problem === null ? "" : ` ${errorId}`}`}
          aria-invalid={problem !== null || undefined}
          value={text}
          rows={revising ? 1 : 3}
          placeholder={revising ? revisePlaceholder : startPlaceholder}
          readOnly={pending}
          enterKeyHint={coarse ? "enter" : "send"}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={onKeyDown}
          className="field-sizing-content max-h-60 min-w-0 flex-1 resize-none border-0 bg-transparent px-2 py-1 text-[15px] leading-[1.5] outline-none placeholder:text-muted-foreground narrow:text-base"
        />
        <Button
          type="submit"
          size="icon"
          variant={text.trim() === "" ? "secondary" : "default"}
          aria-label={sendLabel}
          title={sendLabel}
          disabled={pending}
          focusableWhenDisabled
          aria-busy={pending || undefined}
          className="size-8 rounded-full narrow:size-11"
        >
          {pending ? (
            <LoaderCircleIcon
              aria-hidden="true"
              className="size-4 motion-safe:animate-spin"
            />
          ) : (
            <ArrowUpIcon
              aria-hidden="true"
              className="size-4 narrow:size-[18px]"
            />
          )}
        </Button>
      </form>
      <p id={helperId} className="text-xs text-muted-foreground">
        {helperText}
      </p>
      {problem === null ? null : (
        <p id={errorId} role="alert" className="text-[13px] text-destructive">
          {problem}
        </p>
      )}
      {examples ? (
        <div className="flex flex-col items-start gap-1.5">
          <p className="text-xs font-semibold text-muted-foreground">
            Start from an example
          </p>
          {describeExamples.map((example) => (
            <Button
              key={example}
              type="button"
              variant="outline"
              size="sm"
              className="h-auto max-w-full justify-start py-1.5 text-left font-normal whitespace-normal"
              onClick={() => {
                setText(example)
                field.current?.focus()
              }}
            >
              {example}
            </Button>
          ))}
        </div>
      ) : null}
    </div>
  )
}

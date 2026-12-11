import { useId, useRef, useState, type KeyboardEvent } from "react"
import { useQueryClient } from "@tanstack/react-query"

import { NoAgentNote } from "@/chat/no-agent-note"
import { useCoarsePointer } from "@/lib/coarse-pointer"
import { cn } from "@/lib/utils"
import { sendsOnEnter } from "@/lib/shortcuts"
import { agentInfoQuery, useAgentInfo } from "@/observe/queries"
import { holdingText } from "@/conversation/composer"
import {
  ComposerSendButton,
  RecipientLine,
  composerFrameClass,
  composerFullTextClass,
  composerTextareaClass,
} from "@/conversation/composer-parts"
import {
  agentLoadOf,
  deliveryGate,
  ungated,
  type Delivery,
} from "@/conversation/delivery"
import { agentFailedText } from "@/conversation/use-composer"

import { describeExamples } from "./describe-state"
import { Button } from "@/components/ui/button"

type Props = {
  revising: boolean
  pending: boolean
  problem: string | null
  onSend: (request: string) => Promise<boolean>
  examples?: boolean
  initialText?: string
}

const startPlaceholder = "Describe the agent you want"
const revisePlaceholder = 'Ask for a change, like "only during business hours"'
const toTheAgent: Delivery = { to: "agent", visibleTo: "me" }

export function DescribeComposer({
  revising,
  pending,
  problem,
  onSend,
  examples = false,
  initialText = "",
}: Props) {
  const errorId = useId()
  const field = useRef<HTMLTextAreaElement | null>(null)
  const coarse = useCoarsePointer()
  const queryClient = useQueryClient()
  const agent = useAgentInfo()
  const [text, setText] = useState(initialText)
  const [unreachable, setUnreachable] = useState(false)
  const gate = deliveryGate(
    {
      ...ungated,
      agentAvailable: agent.data?.available,
      agentLoad: agentLoadOf(agent),
    },
    toTheAgent
  )
  const label = revising ? "Ask for a change" : "Describe the agent"
  const sendLabel = revising ? "Ask for the change" : "Draft the agent"
  const held = gate.kind === "hold"
  const shownProblem = unreachable ? agentFailedText : problem

  if (gate.kind === "no-model") return <NoAgentNote />

  async function send() {
    if (pending || held) return
    if (gate.kind === "unreachable") {
      setUnreachable(true)
      void queryClient.invalidateQueries({
        queryKey: agentInfoQuery().queryKey,
      })
      return
    }
    setUnreachable(false)
    if (await onSend(text)) setText("")
    field.current?.focus()
  }

  function onKeyDown(event: KeyboardEvent<HTMLTextAreaElement>) {
    if (!sendsOnEnter(event, coarse)) return
    event.preventDefault()
    void send()
  }

  return (
    <div className="flex w-full flex-col gap-1.5">
      <form
        aria-label={revising ? "Change the draft" : "Describe an agent"}
        onSubmit={(event) => {
          event.preventDefault()
          void send()
        }}
        className={composerFrameClass}
      >
        <textarea
          ref={field}
          aria-label={label}
          aria-describedby={shownProblem === null ? undefined : errorId}
          aria-invalid={shownProblem !== null || undefined}
          value={text}
          rows={revising ? 1 : 3}
          placeholder={revising ? revisePlaceholder : startPlaceholder}
          autoFocus={initialText !== ""}
          readOnly={pending}
          enterKeyHint={coarse ? "enter" : "send"}
          onChange={(event) => setText(event.target.value)}
          onKeyDown={onKeyDown}
          className={cn(
            composerTextareaClass,
            composerFullTextClass,
            "max-h-60"
          )}
        />
        <div className="flex items-center justify-between gap-2 pt-1 pr-2 pb-2 pl-3">
          <RecipientLine recipient="Observer" onlyYou runHint={null} />
          <ComposerSendButton
            label={sendLabel}
            empty={text.trim() === ""}
            disabled={pending || held}
            busy={pending}
          />
        </div>
      </form>
      <div className="flex flex-col gap-1 text-13">
        {held ? (
          <p role="status" className="text-xs text-muted-foreground">
            {holdingText}
          </p>
        ) : null}
        {shownProblem === null ? null : (
          <p id={errorId} role="alert" className="text-xs text-status-critical">
            {shownProblem}
          </p>
        )}
      </div>
      {examples ? (
        <div className="flex flex-col items-start gap-1.5 pt-1">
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

import { useId, useRef, useState } from "react"

import { problemText } from "@/api/errors"
import { Button } from "@/components/ui/button"
import { Textarea } from "@/components/ui/textarea"

import { useAskInAgentChat } from "./queries"

function AnswerForm({
  chatId,
  threadId,
  agentName,
}: {
  chatId: string
  threadId: string
  agentName: string
}) {
  const errorId = useId()
  const clientId = useRef(crypto.randomUUID())
  const [text, setText] = useState("")
  const answer = useAskInAgentChat(chatId)
  const body = text.trim()
  const problem = answer.isError
    ? problemText(answer.error, {
        codes: {
          chat_not_postable: "The agent is not waiting for an answer here.",
          assignee_unavailable: "You may not answer this agent's question.",
        },
        notFound: "This chat is no longer available.",
      })
    : null

  function send() {
    if (body === "" || answer.isPending) return
    answer.mutate(
      {
        body,
        clientId: clientId.current,
        timeZone: Intl.DateTimeFormat().resolvedOptions().timeZone,
        threadId,
      },
      {
        onSuccess: () => {
          clientId.current = crypto.randomUUID()
          setText("")
        },
      }
    )
  }

  return (
    <form
      aria-label={`Answer ${agentName}'s question`}
      onSubmit={(event) => {
        event.preventDefault()
        send()
      }}
      className="flex flex-col gap-2"
    >
      <Textarea
        aria-label={`Answer ${agentName}'s question`}
        aria-describedby={problem === null ? undefined : errorId}
        aria-invalid={problem !== null || undefined}
        value={text}
        rows={2}
        placeholder="Write your answer"
        onChange={(event) => setText(event.target.value)}
      />
      {problem === null ? null : (
        <p id={errorId} role="alert" className="text-xs text-status-critical">
          {problem}
        </p>
      )}
      <Button
        type="submit"
        size="sm"
        className="self-start"
        disabled={body === "" || answer.isPending}
        focusableWhenDisabled
      >
        {answer.isPending ? "Sending…" : "Send answer"}
      </Button>
    </form>
  )
}

export function AgentQuestion({
  chatId,
  threadId,
  agentName,
  question,
  mayAnswer,
}: {
  chatId: string | null
  threadId: string
  agentName: string
  question: string
  mayAnswer: boolean
}) {
  return (
    <div className="flex flex-col gap-2 rounded-card border bg-card px-3 py-2.5">
      <p className="text-xs text-muted-foreground">{agentName} asked</p>
      <p className="text-13 wrap-anywhere whitespace-pre-wrap">{question}</p>
      {mayAnswer && chatId !== null ? (
        <AnswerForm chatId={chatId} threadId={threadId} agentName={agentName} />
      ) : null}
    </div>
  )
}

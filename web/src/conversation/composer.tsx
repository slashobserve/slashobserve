import {
  useEffect,
  useId,
  useRef,
  useState,
  type KeyboardEvent,
  type ReactNode,
} from "react"
import { useRouteContext } from "@tanstack/react-router"

import { ContextChips, type ContextChip } from "@/chat/context-chips"
import { ImportLink } from "@/chat/import-link"
import { NoAgentNote } from "@/chat/no-agent-note"
import { promptCounter } from "@/chat/prompt-length"
import {
  commandHints,
  commandLabels,
  matchingCommands,
} from "@/chat/slash-commands"
import { MentionButton } from "@/comments/mention-button"
import { RunStarted } from "@/comments/run-started"
import { Badge } from "@/components/ui/badge"
import { Button } from "@/components/ui/button"
import { useCoarsePointer } from "@/lib/coarse-pointer"
import { liveRegionText } from "@/lib/live-region"
import { isEditableTarget, isModEnter, sendsOnEnter } from "@/lib/shortcuts"
import { useNarrow } from "@/lib/use-narrow"
import { cn } from "@/lib/utils"
import { useServerOffers } from "@/api/me"
import { useAgentInfo } from "@/observe/queries"
import { StopRequestButton } from "@/observe/request-actions"
import { PromptPicker } from "@/prompts/prompt-picker"
import { usePromptPicker } from "@/prompts/use-prompt-picker"

import {
  ComposerSendButton,
  composerFrameClass,
  composerCommentTextClass,
  composerFullTextClass,
  composerLineTextClass,
  composerMentionClass,
  composerRoundButtonClass,
  composerTextareaClass,
  ModelControl,
  RecipientLine,
  RunKindChip,
} from "./composer-parts"
import { CommentContext, CommentFooter } from "./comment-box"
import { DeliveryNote } from "./delivery-note"
import { ResponderPicker } from "./responder-menu"
import { ThingPicker } from "./thing-picker"
import { followScroll, TokenMirror } from "./token-mirror"
import {
  chipsWithTime,
  contextSummary,
  mergedContext,
  spanToRemove,
  timeChip,
  type Mark,
  type Thing,
} from "./tokens"
import { UnreadableNotice } from "./unreadable-notice"
import { everyoneHere, type ComposerModel } from "./use-composer"
import { useThingPicker } from "./use-thing-picker"

export type ComposerSize = "full" | "line" | "comment"

type ComposerProps = {
  model: ComposerModel
  size: ComposerSize
  placeholder: string
  label?: string
  formLabel?: string
  chips?: ReactNode
  contextChips?: ContextChip[]
  context?: string | undefined
  things?: readonly Thing[]
  notice?: ReactNode
  hint?: ReactNode
  disabledReason?: string | null
  rows?: number
  autoFocus?: boolean
  disabled?: boolean
  promptPicker?: boolean
  importLink?: boolean
  showVisibility?: boolean
  fill?: boolean
  runShown?: (runId: string) => boolean
  run?: { hint: string } | undefined
}

const keyboardHint =
  "Enter sends. Shift+Enter adds a new line. Up arrow recalls an earlier prompt. Type a slash for commands, a hash to name a thing in the workspace."

export const holdingText = "Sending when the agent is ready"

const roundButtonClass = composerRoundButtonClass

function DeliveryChip({
  text,
  turnLabel,
  onTurn,
}: {
  text: string
  turnLabel: string
  onTurn: (() => void) | null
}) {
  if (onTurn === null) {
    return (
      <Badge variant="outline" className="max-w-full text-muted-foreground">
        {text}
      </Badge>
    )
  }
  return (
    <Button
      type="button"
      variant="outline"
      size="xs"
      className="max-w-full rounded-chip font-normal"
      aria-label={`${text}. ${turnLabel}`}
      title={turnLabel}
      onClick={onTurn}
    >
      <span className="truncate">{text}</span>
    </Button>
  )
}

function DeliveryChips({
  model,
  showVisibility,
}: {
  model: ComposerModel
  showVisibility: boolean
}) {
  const toAgent = model.delivery.to === "agent"
  const onlyMe = model.delivery.visibleTo === "me"
  const picks = model.responder.active
  return (
    <>
      {picks ? (
        <ResponderPicker state={model.responder} variant="chip" />
      ) : (
        <DeliveryChip
          text={`To: ${model.recipient}`}
          turnLabel={toAgent ? `Send to ${everyoneHere}` : "Ask the agent"}
          onTurn={model.flips.to ? model.turnTo : null}
        />
      )}
      {showVisibility && !picks ? (
        <DeliveryChip
          text={`Visible to: ${onlyMe ? "only you" : everyoneHere}`}
          turnLabel={onlyMe ? `Show to ${everyoneHere}` : "Keep it to yourself"}
          onTurn={model.flips.visibleTo ? model.turnVisibleTo : null}
        />
      ) : null}
      <Badge variant="outline" className="max-w-full text-muted-foreground">
        {model.landing}
      </Badge>
    </>
  )
}

function sendLabel(
  model: ComposerModel,
  size: ComposerSize,
  run: { hint: string } | undefined
): string {
  if (run !== undefined) return "Queue a follow-up"
  if (size === "comment") return model.ask?.ticked === true ? "Ask" : "Comment"
  if (model.answering) return "Send answer"
  if (size === "full" || model.delivery.to !== "agent") return "Send"
  return `Send and ask ${model.recipient}`
}

function cancelsHold(
  model: ComposerModel,
  event: KeyboardEvent<HTMLTextAreaElement>
): boolean {
  if (event.key !== "Escape" || !model.holding) return false
  event.preventDefault()
  model.cancelHold()
  return true
}

function useKeyDown(
  model: ComposerModel,
  send: () => void,
  extra: (event: KeyboardEvent<HTMLTextAreaElement>) => boolean
) {
  const coarse = useCoarsePointer()
  return (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (extra(event)) return
    if (
      (isModEnter(event) && !event.nativeEvent.isComposing) ||
      sendsOnEnter(event, coarse)
    ) {
      event.preventDefault()
      send()
      return
    }
    const element = event.currentTarget
    const plain =
      !event.shiftKey && !event.altKey && !event.ctrlKey && !event.metaKey
    if (
      plain &&
      event.key === "ArrowUp" &&
      (model.text === "" || model.browsingHistory) &&
      element.selectionStart === 0 &&
      element.selectionEnd === 0
    ) {
      if (model.recall("older")) event.preventDefault()
      return
    }
    if (
      plain &&
      event.key === "ArrowDown" &&
      model.browsingHistory &&
      element.selectionStart === element.value.length
    ) {
      if (model.recall("newer")) event.preventDefault()
      return
    }
    if (
      event.key === "Backspace" &&
      model.text === "" &&
      model.command !== null
    ) {
      event.preventDefault()
      model.clearCommand()
    }
  }
}

function deletesToken(
  model: ComposerModel,
  event: KeyboardEvent<HTMLTextAreaElement>
): boolean {
  if (event.key !== "Backspace" && event.key !== "Delete") return false
  if (event.altKey || event.ctrlKey || event.metaKey || event.shiftKey)
    return false
  const element = event.currentTarget
  const span = spanToRemove(
    [...model.tokens, ...model.mentions],
    { start: element.selectionStart, end: element.selectionEnd },
    event.key
  )
  if (span === null) return false
  event.preventDefault()
  model.removeSpan(span)
  return true
}

function marksOf(model: ComposerModel): Mark[] {
  return [
    ...model.tokens.map((token) => ({
      start: token.start,
      end: token.end,
      kind: model.unreadable.includes(token)
        ? ("unreadable" as const)
        : ("thing" as const),
    })),
    ...model.mentions.map((span) => ({ ...span, kind: "mention" as const })),
    ...(model.time === null
      ? []
      : [
          {
            start: model.time.start,
            end: model.time.end,
            kind: "time" as const,
          },
        ]),
  ]
}

function useSlashFocus(model: ComposerModel, enabled: boolean) {
  const { field } = model
  useEffect(() => {
    if (!enabled) return
    function focusOnSlash(event: globalThis.KeyboardEvent) {
      if (
        event.key !== "/" ||
        event.defaultPrevented ||
        event.isComposing ||
        event.ctrlKey ||
        event.metaKey ||
        event.altKey ||
        isEditableTarget(event.target)
      ) {
        return
      }
      const element = field.current
      if (element === null || element.disabled) return
      event.preventDefault()
      element.focus()
    }
    window.addEventListener("keydown", focusOnSlash)
    return () => window.removeEventListener("keydown", focusOnSlash)
  }, [field, enabled])
}

function Feedback({
  model,
  errorId,
  runShown,
}: {
  model: ComposerModel
  errorId: string
  runShown: ((runId: string) => boolean) | undefined
}) {
  const startedRun = model.started?.sent.run ?? null
  const startedShown = startedRun !== null && runShown?.(startedRun.id) === true
  return (
    <div className="flex flex-col gap-1 text-13">
      {model.holding ? (
        <p role="status" className="text-xs text-muted-foreground">
          {holdingText}
        </p>
      ) : null}
      {model.unreadable.length > 0 ? (
        <UnreadableNotice
          tokens={model.unreadable}
          onRemove={(token) => model.removeSpan(token)}
        />
      ) : model.sendBlock !== null ? (
        <p className="text-xs text-muted-foreground">{model.sendBlock}</p>
      ) : null}
      {model.failure !== null ? (
        <p id={errorId} role="alert" className="text-xs text-status-critical">
          {model.failure.text}
        </p>
      ) : null}
      {model.leftOut === null ? null : (
        <p role="status" className="text-xs text-muted-foreground">
          {model.leftOut}
        </p>
      )}
      {model.outcome === null ? null : (
        <DeliveryNote
          outcome={model.outcome}
          onCancelled={model.dismissOutcome}
        />
      )}
      {model.started === null || startedShown ? null : (
        <RunStarted
          run={model.started.sent.run}
          refusal={model.started.sent.runRefusal}
          agentName={model.started.agentName}
        />
      )}
      <span role="status" className="sr-only">
        {liveRegionText(model.announcement.text, model.announcement.count)}
      </span>
    </div>
  )
}

function SendAndStop({
  model,
  label,
  disabled,
}: {
  model: ComposerModel
  label: string
  disabled: boolean
}) {
  return (
    <>
      {model.runningRequestId === undefined ? null : (
        <StopRequestButton
          requestId={model.runningRequestId}
          className={roundButtonClass}
        />
      )}
      <SendButton model={model} label={label} disabled={disabled} />
    </>
  )
}

function SendButton({
  model,
  label,
  disabled,
}: {
  model: ComposerModel
  label: string
  disabled: boolean
}) {
  return (
    <ComposerSendButton
      label={label}
      empty={model.wire === ""}
      disabled={disabled}
      busy={model.pending}
    />
  )
}

function PickerPopup({
  picker,
}: {
  picker: ReturnType<typeof usePromptPicker>
}) {
  const { principal } = useRouteContext({ from: "/_authed" })
  return <PromptPicker picker={picker} principalId={principal.id} />
}

function Counter({ id, model }: { id: string; model: ComposerModel }) {
  const counter = promptCounter(model.wire)
  if (counter === null) return null
  return (
    <span
      id={id}
      className={cn(
        "text-xs text-muted-foreground tabular-nums",
        counter.over && "font-medium text-destructive"
      )}
    >
      {counter.text}
      {counter.over ? ", too long" : null}
    </span>
  )
}

export function Composer(props: ComposerProps) {
  return props.size === "full" ? (
    <FullComposer {...props} />
  ) : (
    <ComposerBox {...props} />
  )
}

function FullComposer(props: ComposerProps) {
  const agent = useAgentInfo()
  const builtinOff = !useServerOffers().builtin_agent
  if (agent.data?.available !== false || builtinOff) {
    return <ComposerBox {...props} />
  }
  const { failure } = props.model
  return (
    <div className="flex w-full flex-col gap-1.5">
      {failure === null ? null : (
        <p role="alert" className="text-xs text-status-critical">
          {failure.text}
        </p>
      )}
      <NoAgentNote />
    </div>
  )
}

function ComposerBox({
  model,
  size,
  placeholder,
  label = "Message the agent",
  formLabel = label,
  chips,
  contextChips = [],
  context,
  things = [],
  notice,
  hint,
  disabledReason = null,
  rows = 2,
  autoFocus = false,
  disabled = false,
  promptPicker = false,
  importLink = false,
  showVisibility = true,
  fill = false,
  runShown,
  run,
}: ComposerProps) {
  const { field } = model
  const full = size === "full"
  const comment = size === "comment"
  const coarse = useCoarsePointer()
  const narrow = useNarrow()
  const errorId = useId()
  const hintId = useId()
  const counterId = useId()
  const commandHintId = useId()
  const contextId = useId()
  const mirror = useRef<HTMLDivElement | null>(null)
  const [caret, setCaret] = useState<number | null>(null)
  const [timeOpen, setTimeOpen] = useState(false)
  const tokenPicker = useThingPicker({
    enabled: !model.pending,
    text: model.text,
    caret,
    pageThings: things,
    onInsert: model.insertThing,
  })
  const picker = usePromptPicker({
    enabled: promptPicker,
    value: model.text,
    onFill: (body) => {
      model.replaceText(body)
      requestAnimationFrame(() => {
        const element = field.current
        if (element === null) return
        element.setSelectionRange(element.value.length, element.value.length)
      })
    },
  })
  const unavailable = disabled || disabledReason !== null
  function send() {
    if (unavailable) return
    void model.submit()
  }
  const onKeyDown = useKeyDown(
    model,
    send,
    (event) =>
      cancelsHold(model, event) ||
      tokenPicker.handleKeyDown(event) ||
      picker.handleKeyDown(event) ||
      deletesToken(model, event)
  )
  const matches = matchingCommands(model.text, model.commands)
  const counter = promptCounter(model.wire)

  useEffect(() => {
    if (!autoFocus) return
    const element = field.current
    if (element === null) return
    element.focus()
    element.setSelectionRange(element.value.length, element.value.length)
  }, [autoFocus, field])
  useSlashFocus(model, full)

  const { time } = model
  const pageChips = chipsWithTime(
    contextChips,
    time === null
      ? null
      : timeChip(time, {
          open: timeOpen,
          onOpenChange: setTimeOpen,
          onUndo: () => model.dismissTime(time),
          onChoose: (choice) => model.chooseTime(time, choice),
        })
  )
  const allChips: ContextChip[] = [
    ...(model.command === null
      ? []
      : [
          {
            id: "command",
            label: commandLabels[model.command],
            onRemove: () => {
              model.clearCommand()
              field.current?.focus()
            },
          },
        ]),
    ...pageChips,
  ]
  const summary = contextSummary(mergedContext(pageChips, model.tokens))
  const describedBy =
    [
      full && !coarse ? hintId : null,
      counter !== null ? counterId : null,
      matches.length > 0 ? commandHintId : null,
      summary === "" ? null : contextId,
      model.failure !== null ? errorId : null,
    ]
      .filter((id) => id !== null)
      .join(" ") || undefined
  const sendDisabled =
    model.pending ||
    model.responder.resolving ||
    model.responder.failed ||
    model.holding ||
    unavailable ||
    model.sendBlock !== null ||
    model.ask?.waiting === true ||
    (model.wire === "" && (!full || model.runningRequestId !== undefined))
  const sendOrStop = (
    <SendAndStop
      model={model}
      label={sendLabel(model, size, run)}
      disabled={sendDisabled}
    />
  )
  const showsChips =
    model.command !== null ||
    pageChips.length > 0 ||
    chips !== undefined ||
    (!full && !comment)
  const chipRow = showsChips ? (
    <div className="flex flex-wrap items-center gap-1.5 px-3 pt-2.5">
      {chips}
      <ContextChips chips={allChips} />
      {full || comment ? null : (
        <DeliveryChips model={model} showVisibility={showVisibility} />
      )}
    </div>
  ) : null
  const fieldText = cn(
    full
      ? composerFullTextClass
      : comment
        ? composerCommentTextClass
        : composerLineTextClass
  )
  const textarea = (
    <textarea
      ref={field}
      aria-label={label}
      value={model.text}
      rows={full && !narrow ? rows : 1}
      placeholder={model.messagePlaceholder ?? placeholder}
      readOnly={model.pending}
      disabled={unavailable}
      aria-invalid={
        model.failure?.invalid === true || counter?.over === true || undefined
      }
      aria-describedby={describedBy}
      {...(tokenPicker.open
        ? tokenPicker.textareaAttributes
        : picker.textareaAttributes)}
      enterKeyHint={coarse ? "enter" : "send"}
      className={cn(
        composerTextareaClass,
        fieldText,
        full ? "max-h-60" : "max-h-64",
        fill && "h-full max-h-none"
      )}
      onChange={(event) => {
        model.setText(event.target.value, event.target.selectionStart)
        picker.onValueChange(event.target.value)
        setCaret(event.target.selectionEnd)
      }}
      onSelect={(event) => setCaret(event.currentTarget.selectionEnd)}
      onScroll={(event) => followScroll(mirror.current, event.currentTarget)}
      onClick={(event) => {
        const at = event.currentTarget.selectionStart
        const { time } = model
        if (time !== null && at > time.start && at < time.end) setTimeOpen(true)
      }}
      onBlur={() => {
        picker.dismiss()
        setCaret(null)
      }}
      onKeyDown={onKeyDown}
    />
  )
  const mentionButton = (
    <MentionButton
      agents={model.agents}
      people={model.people}
      target={model.mentionTarget}
      onPick={model.picks.pick}
      field={field}
      value={model.text}
      onChange={model.replaceText}
      open={model.mention.open}
      onOpenChange={model.mention.onOpenChange}
      replaceFrom={model.mention.replaceFrom}
      disabled={model.pending || unavailable}
      className={composerMentionClass}
    />
  )
  const fieldBox = (
    <div
      className={cn(
        "relative min-w-0",
        !full && !comment && "flex-1 self-center",
        fill && "flex min-h-0 flex-auto self-stretch"
      )}
    >
      <TokenMirror
        mirror={mirror}
        field={field}
        text={model.text}
        marks={marksOf(model)}
        className={fieldText}
      />
      {textarea}
    </div>
  )

  return (
    <div
      className={cn(
        "flex w-full flex-col gap-1.5",
        fill && "min-h-0 flex-auto"
      )}
    >
      {notice}
      <div className={cn("relative", fill && "flex min-h-0 flex-auto")}>
        <form
          aria-label={formLabel}
          data-size={size}
          onSubmit={(event) => {
            event.preventDefault()
            send()
          }}
          className={cn(composerFrameClass, fill && "min-h-0 flex-auto")}
        >
          {comment ? null : chipRow}
          {full ? (
            <>
              {fieldBox}
              <div className="flex flex-wrap items-center gap-x-2 gap-y-1 pt-1 pr-2 pb-2 pl-3">
                {model.kinds.length > 1 &&
                model.kind !== null &&
                model.command === null ? (
                  <RunKindChip
                    value={model.kind}
                    allowed={model.kinds}
                    picked={model.kindPicked}
                    onChange={(next) => {
                      model.setKind(next)
                      field.current?.focus()
                    }}
                  />
                ) : null}
                <div className="flex min-w-0 flex-auto flex-wrap items-center gap-x-3 gap-y-1">
                  {narrow ? null : model.responder.active &&
                    model.responder.current === null &&
                    run === undefined ? (
                    <ResponderPicker state={model.responder} variant="line" />
                  ) : (
                    <RecipientLine
                      recipient={model.recipient}
                      picker={
                        model.responder.active ? (
                          <ResponderPicker
                            state={model.responder}
                            variant="line"
                          />
                        ) : undefined
                      }
                      landing={model.landing}
                      onlyYou={model.delivery.visibleTo === "me"}
                      runHint={run?.hint ?? null}
                    />
                  )}
                  <Counter id={counterId} model={model} />
                </div>
                {importLink && !narrow ? <ImportLink /> : null}
                {model.takesModel ? <ModelControl compact={narrow} /> : null}
                {sendOrStop}
              </div>
            </>
          ) : comment ? (
            <>
              {context === undefined ? null : <CommentContext text={context} />}
              {chipRow}
              {fieldBox}
              <CommentFooter ask={model.ask}>
                {mentionButton}
                {sendOrStop}
              </CommentFooter>
            </>
          ) : (
            <div
              className={cn(
                "flex items-end gap-1 p-1.5",
                fill && "min-h-0 flex-auto"
              )}
            >
              {mentionButton}
              {fieldBox}
              {sendOrStop}
            </div>
          )}
          {full && !coarse ? (
            <p id={hintId} className="sr-only">
              {keyboardHint}
            </p>
          ) : null}
        </form>
        {picker.open ? <PickerPopup picker={picker} /> : null}
        {tokenPicker.open ? <ThingPicker picker={tokenPicker} /> : null}
      </div>
      {summary === "" ? null : (
        <p id={contextId} className="sr-only">
          {summary}
        </p>
      )}
      {tokenPicker.announcement !== "" ? (
        <p role="status" className="sr-only">
          {tokenPicker.announcement}
        </p>
      ) : null}
      {picker.announcement !== "" ? (
        <p role="status" className="sr-only">
          {picker.announcement}
        </p>
      ) : null}
      {matches.length > 0 ? (
        <p
          id={commandHintId}
          className="flex flex-wrap gap-x-3 text-xs text-muted-foreground"
        >
          {matches.map((name) => (
            <span key={name}>
              <span className="font-mono">/{name}</span> {commandHints[name]}
            </span>
          ))}
          <span>Type a space after the command to use it.</span>
        </p>
      ) : null}
      {model.answering && !comment ? (
        <p className="text-xs text-muted-foreground">
          Your reply answers {model.recipient}&apos;s question.
        </p>
      ) : null}
      {comment ? (
        <>
          {disabledReason === null ? null : (
            <p className="text-xs text-muted-foreground">{disabledReason}</p>
          )}
          <Counter id={counterId} model={model} />
        </>
      ) : full ? (
        disabledReason !== null || hint !== undefined ? (
          <p className="text-xs text-muted-foreground">
            {disabledReason ?? hint}
          </p>
        ) : null
      ) : (
        <div className="flex flex-col items-start gap-1 text-xs text-muted-foreground">
          {disabledReason !== null ? (
            <p>{disabledReason}</p>
          ) : (
            <>{hint === undefined ? null : <p>{hint}</p>}</>
          )}
          {model.delivery.to === "agent" && model.takesModel ? (
            <ModelControl compact={false} />
          ) : null}
          <Counter id={counterId} model={model} />
        </div>
      )}
      <Feedback model={model} errorId={errorId} runShown={runShown} />
    </div>
  )
}

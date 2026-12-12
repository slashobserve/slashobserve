import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useRef,
  useState,
  type RefObject,
} from "react"
import { onlineManager, useQueryClient } from "@tanstack/react-query"
import { useRouteContext } from "@tanstack/react-router"
import { toast } from "sonner"
import { createStore, useStore } from "zustand"

import { ApiError, sentence } from "@/api/errors"
import { observeKeys, threadKeys } from "@/api/keys"
import {
  freshCursor,
  stepHistory,
  usePromptHistory,
  type HistoryCursor,
} from "@/chat/prompt-history"
import type { ContextChip } from "@/chat/context-chips"
import { emptyPromptText } from "@/chat/prompt-length"
import {
  chatCommands,
  commandLabels,
  takeCommand,
  withCommand,
} from "@/chat/slash-commands"
import {
  agentMentionsIn,
  mentionedAgents,
  type MentionAgent,
  type MentionPerson,
} from "@/comments/mentions"
import {
  askedAgent,
  useOpenThread,
  useApplySuggestedChange,
  useReplyToThread,
  type SentMessage,
} from "@/comments/thread-queries"
import {
  useInlineMention,
  type InlineMention,
} from "@/comments/use-inline-mention"
import {
  useMentionPicks,
  type MentionPicks,
} from "@/comments/use-mention-picks"
import { useMentionableAgents } from "@/comments/use-mentionable-agents"
import { useServerOffers } from "@/api/me"
import { roleAtLeast } from "@/lib/roles"
import { agentZone, askZone } from "@/lib/time"
import { withoutKeys } from "@/lib/without-keys"
import { cleanText } from "@/lib/user-text"
import {
  agentInfoQuery,
  describeSubmitError,
  useCreateObserveTurn,
  type ObserveRequest,
} from "@/observe/queries"
import { maxPromptLength } from "@/prompts/rules"

import {
  queuedTurnProblem,
  refreshQueuedChat,
  useQueueTurn,
  type QueuedTurn,
} from "@/chat/queued-turn"

import {
  allowedKinds,
  chosenKind,
  sentCommand,
  type RunKind,
} from "./composer-kind"
import {
  agentLoadOf,
  defaultDelivery,
  deliveryGate,
  flips,
  type AgentGate,
  type AgentLoad,
  type Delivery,
  type GateInput,
  type Place,
} from "./delivery"
import type { CommentAsk } from "./comment-ask"
import { contextRefs, leftOutText, withContext } from "./context-refs"
import { useSentChoice, withModelChoice } from "./model-choice"
import { usePostChatMessage, type ChatPosted } from "./post-chat-message"
import {
  answersOutside,
  deliveryOutcome,
  landingLabel,
  placeholderFor,
  refusalText,
  takesModel,
  type DeliveryOutcome,
} from "./responder"
import { useResponder, type ResponderState } from "./use-responder"
import { inferredKind } from "./run-kind-guess"
import {
  planSend,
  threadTargetOf,
  type Opens,
  type PageCommand,
  type Send,
  type SpotTarget,
  type Subject,
  type TurnScope,
} from "./send-plan"
import {
  delivering,
  reduceSend,
  sendAt,
  sendIn,
  sentOtherBody,
  type PlacedSend,
  type SendEvent,
} from "./send-state"
import { useReadability } from "./thing-sources"
import { timeWindow, type TimePhrase } from "./time-phrases"
import {
  insertThing as withThing,
  mentionSpans,
  remapTokens,
  timeToken,
  unreadableText,
  unreadableTokens,
  withoutSpan,
  type Span,
  type Thing,
  type ThingToken,
  type TokenState,
} from "./tokens"

export type SentResult =
  | { via: "thread"; sent: SentMessage }
  | {
      via: "chat"
      request: ObserveRequest
      opens: Opens
      delivery: ChatPosted["delivery"]
      agent: ChatPosted["agent"]
    }
  | { via: "posted"; posted: ChatPosted }
  | { via: "queued"; queued: QueuedTurn | null; dropped: number }

export type ComposerInput = {
  subject: Subject | null
  place: Place
  target?: SpotTarget | undefined
  gate: GateInput
  onSent: (sent: SentResult) => void | Promise<void>
  draft?: { value: string; onChange: (text: string) => void }
  initialText?: string | undefined
  people?: readonly MentionPerson[] | undefined
  replyToId?: string | undefined
  range?: { from: string; to: string }
  scope?: TurnScope | undefined
  contextChips?: readonly ContextChip[]
  timeZone?: string
  runningRequestId?: string | undefined
  defaultKind?: RunKind | undefined
  queues?: boolean
  ask?: CommentAsk | undefined
}

function droppedBy(result: SentResult): number {
  switch (result.via) {
    case "thread":
      return result.sent.contextDropped
    case "chat":
      return result.request.context_dropped ?? 0
    case "posted":
      return result.posted.context_dropped ?? 0
    case "queued":
      return result.dropped
  }
}

function outcomeOf(
  result: SentResult,
  agentName: string
): DeliveryOutcome | null {
  switch (result.via) {
    case "posted":
      return deliveryOutcome(
        result.posted.delivery,
        result.posted.agent?.name ?? agentName,
        result.posted.run?.id ?? null
      )
    case "chat":
      return deliveryOutcome(
        result.delivery,
        result.agent?.name ?? agentName,
        result.request.id
      )
    default:
      return null
  }
}

export type Failure = { text: string; invalid: boolean }

export type ComposerModel = {
  text: string
  wire: string
  setText: (value: string, caret?: number) => void
  replaceText: (value: string) => void
  delivery: Delivery
  flips: { to: boolean; visibleTo: boolean }
  recipient: string
  responder: ResponderState
  ask: CommentAsk | null
  landing: string
  messagePlaceholder: string | null
  takesModel: boolean
  outcome: DeliveryOutcome | null
  dismissOutcome: () => void
  answering: boolean
  turnTo: () => void
  turnVisibleTo: () => void
  gate: AgentGate
  commands: readonly PageCommand[]
  command: PageCommand | null
  clearCommand: () => void
  kind: RunKind | null
  kinds: readonly RunKind[]
  kindPicked: boolean
  setKind: (kind: RunKind) => void
  tokens: readonly ThingToken[]
  mentions: readonly Span[]
  time: TimePhrase | null
  unreadable: readonly ThingToken[]
  insertThing: (from: number, to: number, thing: Thing) => void
  removeSpan: (span: Span) => void
  dismissTime: (phrase: Span) => void
  chooseTime: (phrase: Span, choice: string) => void
  mention: InlineMention
  picks: MentionPicks
  agents: readonly MentionAgent[]
  people: readonly MentionPerson[]
  mentionTarget: string | null
  failure: Failure | null
  started: { sent: SentMessage; agentName: string } | null
  announcement: { text: string; count: number }
  leftOut: string | null
  pending: boolean
  holding: boolean
  cancelHold: () => void
  sendBlock: string | null
  runningRequestId: string | undefined
  field: RefObject<HTMLTextAreaElement | null>
  submit: () => Promise<void>
  recall: (direction: "older" | "newer") => boolean
  browsingHistory: boolean
}

export const everyoneHere = "everyone here"
export const oneAgentText = "Mention one agent per message"
const agentWaitMs = 15_000
export const agentFailedText =
  "Could not reach the agent, so nothing was sent. Your text is still here. Send again to retry."
const nothingSentText = "Nothing was sent."
const openFailedText = "Sent, but it could not be opened."
export const supersededText =
  "Your first message was sent. Send again to post this edit."

function withoutWindow(target: SpotTarget | undefined): SpotTarget | undefined {
  if (target?.anchor?.window === undefined) return target
  return { ...target, anchor: withoutKeys(target.anchor, ["window"]) }
}

function newClientId(): string {
  return crypto.randomUUID()
}

export function recipientName(
  place: Place,
  body: string,
  agents: readonly MentionAgent[]
): string {
  const named = mentionedAgents(body)[0]
  if (named !== undefined) return named.name
  if (place.kind === "thread" && place.agent !== null) {
    if (place.agent.kind === "builtin") return "Observer"
    const id = place.agent.id?.toLowerCase()
    const found = agents.find(
      (agent) =>
        agent.kind === place.agent?.kind && agent.id.toLowerCase() === id
    )
    return found?.name ?? "the thread's agent"
  }
  return "Observer"
}

export function askedBody(typed: string, ask: CommentAsk | undefined): string {
  if (ask?.on !== true || ask.token === null || typed === "") return typed
  return agentMentionsIn(typed) > 0 ? typed : `${typed} ${ask.token}`
}

export function chosenDelivery(
  place: Place,
  body: string,
  chosen: Partial<Delivery>
): Delivery {
  const fallback = defaultDelivery(place, body)
  const can = flips(place)
  return {
    to: can.to ? (chosen.to ?? fallback.to) : fallback.to,
    visibleTo: can.visibleTo
      ? (chosen.visibleTo ?? fallback.visibleTo)
      : fallback.visibleTo,
  }
}

export function placeKey(place: Place): string {
  switch (place.kind) {
    case "chat":
      return place.threadId === undefined
        ? `chat:${place.chatId ?? ""}`
        : `chat:${place.chatId ?? ""}:${place.threadId}`
    case "thread":
      return `thread:${place.threadId ?? ""}`
    case "canvas":
      return `canvas:${place.tool}`
  }
}

export function sendBlockOf(
  body: string,
  delivery: Delivery,
  gate: AgentGate,
  unreadable: string | null = null
): string | null {
  if (agentMentionsIn(body) > 1) return oneAgentText
  if (unreadable !== null) return unreadable
  if (delivery.to === "agent" && gate.kind === "blocked") return gate.reason
  return null
}

function threadFailureText(error: unknown): Failure {
  if (error instanceof ApiError) {
    if (error.status === 422 && error.code === "unknown_panel") {
      return {
        text: "That panel no longer exists. Pick another target.",
        invalid: true,
      }
    }
    return error.status >= 500
      ? {
          text: "The message could not be sent right now. Try again.",
          invalid: false,
        }
      : { text: sentence(error.message), invalid: false }
  }
  return {
    text: "The message could not be sent. Check your connection and try again.",
    invalid: false,
  }
}

function chatFailureText(error: unknown): Failure | null {
  const refused = refusalText(error)
  if (refused !== null) return { text: refused, invalid: false }
  const described = describeSubmitError(error)
  if (!described.inline) {
    toast.error(described.message)
    return null
  }
  return { text: described.message, invalid: described.invalid }
}

export function useDeliver(subject: Subject | null, timeZone?: string) {
  const zone = askZone(timeZone)
  const target = subject === null ? "" : threadTargetOf(subject)
  const openThread = useOpenThread(target)
  const replyToThread = useReplyToThread(target)
  const applyChange = useApplySuggestedChange(target)
  const createTurn = useCreateObserveTurn()
  const queueTurn = useQueueTurn()
  const postChat = usePostChatMessage()
  const choice = useSentChoice()

  async function deliver(send: Send, withModel = true): Promise<SentResult> {
    const sentChoice = () => (withModel ? choice() : {})
    switch (send.via) {
      case "thread.open":
        return {
          via: "thread",
          sent: await openThread.mutateAsync({
            body: send.body,
            to: send.to,
            clientId: send.clientId,
            panelId: send.panelId,
            blockId: send.blockId,
            anchor: send.anchor,
            timeZone: zone,
            context: send.context,
            ...sentChoice(),
          }),
        }
      case "thread.reply":
        return {
          via: "thread",
          sent: await replyToThread.mutateAsync({
            threadId: send.threadId,
            body: send.body,
            to: send.to,
            clientId: send.clientId,
            blockId: send.blockId,
            replyToId: send.replyToId,
            timeZone: zone,
            context: send.context,
            ...sentChoice(),
          }),
        }
      case "thread.apply":
        return {
          via: "thread",
          sent: await applyChange.mutateAsync({
            threadId: send.threadId,
            answerId: send.answerId,
          }),
        }
      case "chat.turn": {
        const started = await createTurn.mutateAsync(
          withModelChoice(
            {
              ...send.input,
              ...(timeZone === undefined ? {} : { timeZone }),
            },
            sentChoice()
          )
        )
        return {
          via: "chat",
          request: started.request,
          opens: send.opens,
          delivery: started.delivery,
          agent: started.agent,
        }
      }
      case "chat.post":
        return {
          via: "posted",
          posted: await postChat.mutateAsync({
            target: send.target,
            threadId: send.threadId,
            body: send.prompt,
            kind: send.kind,
            clientId: send.clientId,
            timeZone: zone,
            context: send.context,
          }),
        }
      case "chat.queue": {
        const chat = await queueTurn.mutateAsync(
          withModelChoice(
            {
              chatId: send.chatId,
              ...(send.threadId === undefined
                ? {}
                : { threadId: send.threadId }),
              prompt: send.prompt,
              kind: send.kind,
              ...withContext(send.context),
            },
            sentChoice()
          )
        )
        return {
          via: "queued",
          queued: chat.queued_turn,
          dropped: chat.context_dropped ?? 0,
        }
      }
    }
  }

  return {
    deliver,
    pending:
      openThread.isPending ||
      replyToThread.isPending ||
      applyChange.isPending ||
      createTurn.isPending ||
      postChat.isPending ||
      queueTurn.isPending,
  }
}

export function useComposer(input: ComposerInput): ComposerModel {
  const { principal } = useRouteContext({ from: "/_authed" })
  const { subject, place } = input
  const [localText, setLocalText] = useState(input.initialText ?? "")
  const text = input.draft?.value ?? localText
  const writeText = input.draft?.onChange ?? setLocalText
  const [command, setCommand] = useState<PageCommand | null>(null)
  const [picked, setPicked] = useState<RunKind | null>(null)
  const [chosen, setChosen] = useState<Partial<Delivery>>({})
  const [cursor, setCursor] = useState<HistoryCursor>(freshCursor)
  const [announcement, setAnnouncement] = useState({ text: "", count: 0 })
  const [leftOut, setLeftOut] = useState<string | null>(null)
  const [outcome, setOutcome] = useState<DeliveryOutcome | null>(null)
  const key = placeKey(place)
  const [store] = useState(() =>
    createStore<PlacedSend>(() => sendAt(key, newClientId()))
  )
  const send = sendIn(useStore(store), key)
  const dispatch = useCallback(
    (event: SendEvent) =>
      store.setState(reduceSend(store.getState(), event), true),
    [store]
  )
  const sendNow = () => sendIn(store.getState(), key)
  useLayoutEffect(() => {
    dispatch({ type: "placed", place: key, clientId: newClientId() })
  }, [dispatch, key])
  useEffect(
    () => () =>
      dispatch({ type: "hold_cancelled", place: store.getState().place }),
    [dispatch, store]
  )
  const [seenKey, setSeenKey] = useState(key)
  if (seenKey !== key) {
    setSeenKey(key)
    setChosen({})
    setPicked(null)
    setOutcome(null)
  }
  const field = useRef<HTMLTextAreaElement | null>(null)
  const mention = useInlineMention()
  const picks = useMentionPicks()
  const history = usePromptHistory()
  const agents = useMentionableAgents(place.kind !== "chat")
  const mentionTarget = subject === null ? null : threadTargetOf(subject)
  const { deliver } = useDeliver(subject, input.timeZone)
  const responder = useResponder(
    place,
    subject,
    `${key}:${subject?.kind ?? ""}:${subject?.id ?? ""}`
  )
  const builtinOff = !useServerOffers().builtin_agent
  const outside = answersOutside(responder.current)
  const answersWithoutBuiltin = responder.active && (outside || builtinOff)

  const commands =
    place.kind === "chat"
      ? chatCommands(
          roleAtLeast(principal.role, "editor") ||
            (place.chatId === null && subject === null)
        )
      : []
  const kinds =
    place.kind === "chat"
      ? allowedKinds({
          canInvestigate: commands.includes("investigate"),
          onDashboard: subject?.kind === "dashboard",
        })
      : []
  const guessed =
    kinds.length > 1
      ? inferredKind({
          text,
          dashboard: subject?.kind === "dashboard",
          allowed: kinds,
        })
      : null
  const kind =
    kinds.length === 0
      ? null
      : chosenKind(picked, guessed ?? input.defaultKind ?? "ask", kinds)
  const effectiveCommand = sentCommand(kind, command)
  const [stored, setStored] = useState<TokenState>(() => ({
    text,
    tokens: [],
    dismissed: [],
  }))
  const tokenState = remapTokens(stored, text)
  if (tokenState !== stored) setStored(tokenState)
  const mentions =
    place.kind === "chat" ? [] : mentionSpans(text, picks.displays)
  const time = timeToken(
    text,
    [...tokenState.tokens, ...mentions],
    tokenState.dismissed
  )
  const unreadable = unreadableTokens(
    tokenState.tokens,
    useReadability(tokenState.tokens)
  )
  const typed = picks.wire(cleanText(text))
  const wire = askedBody(typed, input.ask)
  const unasked = input.ask?.on === false && agentMentionsIn(wire) === 0
  const delivery = chosenDelivery(
    place,
    wire,
    unasked ? { ...chosen, to: "everyone" } : chosen
  )
  const gate = deliveryGate(input.gate, delivery)
  const sendBlock = sendBlockOf(
    wire,
    delivery,
    gate,
    unreadableText(unreadable)
  )
  const pending = delivering(send)
  const queryClient = useQueryClient()
  const holdsForAgent =
    place.kind === "chat" || (place.kind === "canvas" && place.tool === "ask")
  const submitNow = useRef<() => Promise<void>>(() => Promise.resolve())

  function cancelHold() {
    dispatch({ type: "hold_cancelled", place: key })
  }

  function liveAgent(): { load: AgentLoad; available: boolean | undefined } {
    const state = queryClient.getQueryState<{ available: boolean }>(
      agentInfoQuery().queryKey
    )
    if (state === undefined) return { load: "loading", available: undefined }
    return { load: agentLoadOf(state), available: state.data?.available }
  }

  function holdForAgent() {
    if (!onlineManager.isOnline()) {
      fail({ text: agentFailedText, invalid: false })
      return
    }
    dispatch({ type: "hold_started", place: key })
    const begun = sendNow()
    if (begun.status !== "holding") return
    const mine = begun.hold
    const stillHeld = () => {
      const now = sendNow()
      return now.status === "holding" && now.hold === mine
    }
    let timer: ReturnType<typeof setTimeout> | undefined
    const timedOut = new Promise<never>((_, reject) => {
      timer = setTimeout(() => reject(new Error("agent wait")), agentWaitMs)
    })
    void Promise.race([
      queryClient.query({ ...agentInfoQuery(), staleTime: "static" }),
      timedOut,
    ])
      .then(
        () => {
          if (!stillHeld()) return
          dispatch({ type: "hold_ended", place: key, hold: mine })
          void submitNow.current()
        },
        () => {
          if (!stillHeld()) return
          fail({ text: agentFailedText, invalid: false })
        }
      )
      .finally(() => clearTimeout(timer))
  }

  function shownRecipient(body: string): string {
    if (responder.active && responder.current !== null) {
      return responder.current.name
    }
    return recipientName(place, body, agents)
  }

  function announce(next: string) {
    setAnnouncement((current) => ({ text: next, count: current.count + 1 }))
  }

  function takeTyped(next: PageCommand) {
    if (next === "investigate") {
      setPicked("investigate")
      setCommand(null)
    } else {
      setCommand(next)
    }
  }

  function setText(value: string, caret?: number) {
    const taken = takeCommand(value, commands)
    if (taken !== null) {
      takeTyped(taken.command)
      announce(`${commandLabels[taken.command]} on`)
      writeText(taken.rest)
    } else {
      if (caret !== undefined) mention.typed(text, value, caret)
      setStored(remapTokens(tokenState, value, caret))
      writeText(value)
    }
    if (cleanText(value) === "") cancelHold()
    setCursor(freshCursor)
    dispatch({ type: "edited", place: key })
  }

  function replaceText(value: string) {
    writeText(value)
    if (cleanText(value) === "") cancelHold()
    dispatch({ type: "edited", place: key })
  }

  function placeCaret(at: number) {
    requestAnimationFrame(() => {
      const element = field.current
      if (element === null) return
      element.focus()
      element.setSelectionRange(at, at)
    })
  }

  function rewrite(next: string, caret: number) {
    writeText(next)
    if (cleanText(next) === "") cancelHold()
    setCursor(freshCursor)
    dispatch({ type: "edited", place: key })
    placeCaret(caret)
  }

  function insertThing(from: number, to: number, thing: Thing) {
    const inserted = withThing(tokenState, from, to, thing)
    setStored(inserted.state)
    rewrite(inserted.state.text, inserted.caret)
    announce(`${thing.name} added`)
  }

  function removeSpan(span: Span) {
    const removed = withoutSpan(text, span)
    setStored(remapTokens(tokenState, removed.text, removed.caret))
    rewrite(removed.text, removed.caret)
  }

  function dismissTime(phrase: Span) {
    setStored({
      ...tokenState,
      dismissed: [
        ...tokenState.dismissed,
        { start: phrase.start, end: phrase.end },
      ],
    })
    placeCaret(phrase.end)
  }

  function chooseTime(phrase: Span, choice: string) {
    const said =
      phrase.start === 0 ? choice.replace(/^./, (c) => c.toUpperCase()) : choice
    const next = `${text.slice(0, phrase.start)}${said}${text.slice(phrase.end)}`
    const caret = phrase.start + said.length
    setStored(remapTokens(tokenState, next, caret))
    rewrite(next, caret)
  }

  function clearCommand() {
    setCommand(null)
    announce("")
  }

  function setKind(next: RunKind) {
    setPicked(next)
    setCommand(null)
  }

  function turnTo() {
    setChosen((current) => ({
      ...current,
      to: delivery.to === "agent" ? "everyone" : "agent",
    }))
  }

  function turnVisibleTo() {
    setChosen((current) => ({
      ...current,
      visibleTo: delivery.visibleTo === "me" ? "everyone" : "me",
    }))
  }

  function recall(direction: "older" | "newer"): boolean {
    const step = stepHistory(
      history.entries,
      cursor,
      direction,
      withCommand(effectiveCommand, text)
    )
    if (step === null) return false
    setCursor(step.cursor)
    setCommand(null)
    setPicked(null)
    const restored = picks.adopt(step.text)
    const taken = takeCommand(restored, commands)
    if (taken !== null) takeTyped(taken.command)
    writeText(taken?.rest ?? restored)
    dispatch({ type: "edited", place: key })
    requestAnimationFrame(() => {
      const element = field.current
      if (element === null) return
      const at = direction === "older" ? 0 : element.value.length
      element.setSelectionRange(at, at)
    })
    return true
  }

  function returnFocus() {
    const active = document.activeElement
    const elsewhere =
      active !== null &&
      active !== document.body &&
      !field.current?.form?.contains(active)
    if (!elsewhere) field.current?.focus()
  }

  function fail(failure: Failure | null) {
    dispatch({ type: "failed", place: key, failure })
    returnFocus()
  }

  function sent() {
    if (delivery.to === "agent") {
      history.record(withCommand(effectiveCommand, typed))
    }
    writeText("")
    setCommand(null)
    setPicked(null)
    setChosen({})
    setCursor(freshCursor)
    responder.reset()
    returnFocus()
  }

  function supersede(via: Send["via"]) {
    void queryClient.invalidateQueries({
      queryKey:
        via === "chat.turn" || via === "chat.queue" || via === "chat.post"
          ? observeKeys.mineAll()
          : threadKeys.list(mentionTarget ?? ""),
    })
    dispatch({
      type: "superseded",
      place: key,
      failure: { text: supersededText, invalid: false },
      clientId: newClientId(),
    })
    returnFocus()
  }

  function sendFailure(plan: Send, error: unknown): Failure | null {
    switch (plan.via) {
      case "chat.turn":
      case "chat.post":
        return chatFailureText(error)
      case "chat.queue": {
        const problem = queuedTurnProblem(error)
        if (problem === null) return chatFailureText(error)
        void refreshQueuedChat(queryClient, plan.chatId)
        return { text: problem, invalid: false }
      }
      default:
        return threadFailureText(error)
    }
  }

  function planTurn(turn: {
    body: string
    clientId: string
    kind: RunKind | null
    command: PageCommand | null
  }) {
    const window =
      time === null
        ? null
        : timeWindow(time.span, Date.now(), agentZone(input.timeZone))
    const plan = planSend(place, subject, delivery, {
      body: turn.body,
      clientId: turn.clientId,
      command: turn.command,
      kind: turn.kind,
      queues: input.queues === true,
      target: time === null ? input.target : withoutWindow(input.target),
      replyToId: input.replyToId,
      range: window === null ? input.range : window,
      scope: input.scope,
      context:
        delivery.to === "agent"
          ? contextRefs({
              chips: input.contextChips ?? [],
              tokens: tokenState.tokens,
              subject,
              window,
              mentions: turn.body,
            })
          : [],
      toChosen: chosen.to !== undefined || input.ask !== undefined,
      outside,
      unrun:
        responder.active && builtinOff && !outside && responder.pick === null,
      pick: responder.pick,
    })
    return plan
  }

  async function submit() {
    if (delivering(sendNow()) || responder.resolving || responder.failed) {
      return
    }
    if (input.ask?.waiting === true) return
    if (wire === "") {
      if (place.kind === "chat") {
        fail({
          text: emptyPromptText(
            subject?.kind === "dashboard" ? { dashboardId: subject.id } : {}
          ),
          invalid: true,
        })
      }
      return
    }
    if (Array.from(wire).length > maxPromptLength) {
      fail({
        text: `Use at most ${maxPromptLength} characters.`,
        invalid: true,
      })
      return
    }
    const agentNow =
      holdsForAgent && !answersWithoutBuiltin ? liveAgent() : null
    const liveGate = deliveryGate(
      agentNow === null
        ? input.gate
        : {
            ...input.gate,
            agentAvailable: input.gate.agentAvailable ?? agentNow.available,
            agentLoad: agentNow.load,
          },
      delivery
    )
    if (liveGate.kind === "hold" || liveGate.kind === "unreachable") {
      if (sendNow().status !== "holding") holdForAgent()
      return
    }
    if (liveGate.kind === "no-model" && agentNow !== null) {
      fail({ text: nothingSentText, invalid: false })
      return
    }
    const liveBlock = sendBlockOf(
      wire,
      delivery,
      liveGate,
      unreadableText(unreadable)
    )
    if (liveBlock !== null) {
      fail({ text: liveBlock, invalid: false })
      return
    }
    const plan = planTurn({
      body: wire,
      clientId: store.getState().clientId,
      kind,
      command: effectiveCommand,
    })
    if ("error" in plan) {
      fail({ text: plan.error, invalid: true })
      return
    }
    dispatch({ type: "send_started", place: key, body: wire })
    setLeftOut(null)
    setOutcome(null)
    const agentName = shownRecipient(wire)
    let result: SentResult
    try {
      result = await deliver(
        plan,
        responder.active ? takesModel(responder.current) : true
      )
    } catch (error) {
      if (
        error instanceof ApiError &&
        error.status === 422 &&
        error.code === "client_id_reused"
      ) {
        supersede(plan.via)
        return
      }
      fail(sendFailure(plan, error))
      return
    }
    if (
      result.via === "thread" &&
      plan.via !== "thread.apply" &&
      result.sent.replayed &&
      sentOtherBody(store.getState(), wire)
    ) {
      supersede(plan.via)
      return
    }
    sent()
    setLeftOut(leftOutText(droppedBy(result)))
    setOutcome(outcomeOf(result, agentName))
    dispatch({
      type: "delivered",
      place: key,
      clientId: newClientId(),
      started:
        result.via === "thread" && askedAgent(result.sent)
          ? { sent: result.sent, agentName }
          : null,
    })
    if (result.via === "thread") {
      announce(
        result.sent.to === "agent" ? "Sent to the agent" : "Comment added"
      )
    } else {
      announce(
        result.via === "queued" ? "Follow-up queued" : "Sent to the agent"
      )
    }
    try {
      await input.onSent(result)
    } catch {
      toast.error(openFailedText)
    } finally {
      dispatch({ type: "opened", place: key })
    }
  }

  useEffect(() => {
    submitNow.current = submit
  })

  return {
    text,
    wire,
    setText,
    replaceText,
    delivery,
    flips: flips(place),
    recipient: delivery.to === "agent" ? shownRecipient(wire) : everyoneHere,
    responder,
    ask: input.ask ?? null,
    landing: landingLabel(place),
    messagePlaceholder: responder.active
      ? placeholderFor(responder.current)
      : null,
    takesModel: responder.active ? takesModel(responder.current) : true,
    outcome,
    dismissOutcome: () => setOutcome(null),
    answering:
      place.kind === "thread" &&
      place.agent?.asking === true &&
      delivery.to === "agent" &&
      agentMentionsIn(wire) === 0,
    turnTo,
    turnVisibleTo,
    gate,
    commands,
    command,
    clearCommand,
    kind,
    kinds,
    kindPicked: picked !== null && kind === picked,
    setKind,
    tokens: tokenState.tokens,
    mentions,
    time,
    unreadable,
    insertThing,
    removeSpan,
    dismissTime,
    chooseTime,
    mention,
    picks,
    agents,
    people: input.people ?? [],
    mentionTarget,
    failure: send.status === "failed" ? send.failure : null,
    started:
      send.status === "started" || send.status === "opening"
        ? send.started
        : null,
    announcement,
    leftOut,
    pending,
    holding: send.status === "holding",
    cancelHold,
    sendBlock,
    runningRequestId: input.runningRequestId,
    field,
    submit,
    recall,
    browsingHistory: cursor.index !== -1,
  }
}

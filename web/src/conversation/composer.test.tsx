import { act, screen, waitFor } from "@testing-library/react"
import { onlineManager } from "@tanstack/react-query"
import { useState } from "react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { datasourceKeys, observeKeys } from "@/api/keys"
import { completing } from "@/test/api-fixtures"
import { renderWithProviders, testQueryClient } from "@/test/render"

import { Composer, holdingText } from "./composer"
import type { RunKind } from "./composer-kind"
import { ungated } from "./delivery"
import type { Subject } from "./send-plan"
import {
  agentFailedText,
  agentWaitMs,
  nothingSentText,
  supersededText,
  useComposer,
  type SentResult,
} from "./use-composer"
import { must } from "@/test/must"
import { anyString } from "@/test/matchers"

const session = vi.hoisted(() => ({ role: "editor" }))
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useRouteContext: () => ({ principal: { id: "u1", role: session.role } }),
}))

vi.mock("@/lib/auth", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/auth")>()),
  signedInPrincipalId: () => "u1",
}))

const toasts = vi.hoisted(() => ({ message: vi.fn(), error: vi.fn() }))
vi.mock("sonner", () => ({ toast: toasts }))

const dashboardId = "2f0f2c1e-6a53-4a35-8a0e-1d3b0d1f7a11"
const runningId = "7a1d2b3c-4d5e-4f60-8a9b-0c1d2e3f4a5b"

function stubCreate() {
  const fetch = vi.fn<(request: Request) => Promise<Response>>(
    async (request) => {
      const body = (await request.clone().json()) as { prompt: string }
      return new Response(
        JSON.stringify({ request: { id: "r1", prompt: body.prompt } }),
        { status: 202, headers: { "Content-Type": "application/json" } }
      )
    }
  )
  vi.stubGlobal("fetch", completing(fetch))
  return fetch
}

function ChatComposer({
  subject: initialSubject = null,
  removableSubject = false,
  movableChat = false,
  layout = "page",
  chatId: initialChatId = null,
  initialText,
  runningRequestId,
  defaultKind,
  onSent,
}: {
  subject?: Subject | null
  removableSubject?: boolean
  movableChat?: boolean
  layout?: "page" | "docked"
  chatId?: string | null
  initialText?: string
  runningRequestId?: string
  defaultKind?: RunKind
  onSent: (sent: SentResult) => void
}) {
  const [subject, setSubject] = useState(initialSubject)
  const [chatId, setChatId] = useState(initialChatId)
  const model = useComposer({
    subject,
    place: { kind: "chat", chatId },
    gate: ungated,
    initialText,
    runningRequestId,
    defaultKind,
    onSent,
  })
  return (
    <>
      <Composer
        model={model}
        layout={layout}
        label="Message the agent"
        placeholder="Describe a dashboard"
      />
      {removableSubject ? (
        <button type="button" onClick={() => setSubject(null)}>
          Remove chip
        </button>
      ) : null}
      {movableChat ? (
        <button type="button" onClick={() => setChatId("another-chat")}>
          Open another chat
        </button>
      ) : null}
    </>
  )
}

function renderComposer(
  props: Omit<Parameters<typeof ChatComposer>[0], "onSent"> = {},
  agentLoaded = true,
  models?: string[]
) {
  const queryClient = testQueryClient()
  if (agentLoaded) {
    queryClient.setQueryData(observeKeys.agent(), {
      available: true,
      provider: "anthropic",
      model: "claude-haiku-5-5",
      ...(models === undefined ? {} : { models }),
      effort: "medium",
      daily_max_cost_usd: null,
      today_cost_usd: null,
    })
  }
  queryClient.setQueryData(datasourceKeys.list(), { datasources: [] })
  if (props.runningRequestId !== undefined) {
    queryClient.setQueryData(observeKeys.request(props.runningRequestId), {
      id: runningId,
      status: "running",
      can_cancel: true,
      cancel_requested_at: null,
    })
  }
  const onSent = vi.fn<(sent: SentResult) => void>()
  const result = renderWithProviders(
    <ChatComposer {...props} onSent={onSent} />,
    { queryClient, route: { path: "/", url: "/" } }
  )
  return { ...result, onSent }
}

async function box() {
  return screen.findByRole("textbox", { name: "Message the agent" })
}

async function sentBody(fetch: ReturnType<typeof stubCreate>, call = 0) {
  return (await must(fetch.mock.calls[call])[0].clone().json()) as Record<
    string,
    unknown
  >
}

beforeEach(() => {
  localStorage.clear()
  session.role = "editor"
  toasts.message.mockReset()
})

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("Composer in a chat", () => {
  it("gives the keyboard hint to screen readers as the box's description", async () => {
    renderComposer()
    expect(await box()).toHaveAccessibleDescription(
      /Enter sends\. Shift\+Enter/
    )
  })

  it("names who reads the message in the footer, with no chips to turn", async () => {
    renderComposer()
    await box()
    expect(screen.getByText("Observe Agent")).toBeVisible()
    expect(screen.getByText("Only you")).toBeVisible()
    expect(screen.queryByText(/To:/)).toBeNull()
    expect(screen.queryByText(/Visible to:/)).toBeNull()
  })

  it("offers Ask and Investigate on Home and Revise only about a dashboard", async () => {
    renderComposer()
    await box()
    expect(screen.getByRole("button", { name: "Ask" })).toHaveAttribute(
      "aria-pressed",
      "true"
    )
    expect(screen.getByRole("button", { name: "Investigate" })).toBeEnabled()
    expect(screen.getByRole("button", { name: "Revise" })).toBeDisabled()
  })

  it("sends an investigation when Investigate is picked", async () => {
    const fetch = stubCreate()
    const { user, onSent } = renderComposer()
    await user.click(await screen.findByRole("button", { name: "Investigate" }))
    await user.type(await box(), "why is checkout slow{Enter}")
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    expect(await sentBody(fetch)).toMatchObject({
      prompt: "why is checkout slow",
      kind: "investigate",
    })
    expect(screen.getByRole("button", { name: "Ask" })).toHaveAttribute(
      "aria-pressed",
      "true"
    )
  })

  it("sends a revision of the chat's dashboard when Revise is picked", async () => {
    const fetch = stubCreate()
    const { user, onSent } = renderComposer({
      subject: { kind: "dashboard", id: dashboardId },
      chatId: "c1",
    })
    await user.click(await screen.findByRole("button", { name: "Revise" }))
    await user.type(await box(), "add a p95 row{Enter}")
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    const body = await sentBody(fetch)
    expect(body).toMatchObject({
      prompt: "add a p95 row",
      kind: "revise",
      dashboard_id: dashboardId,
      chat_id: "c1",
    })
    expect(body).not.toHaveProperty("from")
  })

  it("starts on the kind it is given and keeps a kind the person cannot use off", async () => {
    session.role = "commenter"
    renderComposer({
      subject: { kind: "dashboard", id: dashboardId },
      chatId: "c1",
      defaultKind: "investigate",
    })
    await box()
    expect(screen.getByRole("button", { name: "Investigate" })).toBeDisabled()
    expect(screen.getByRole("button", { name: "Ask" })).toHaveAttribute(
      "aria-pressed",
      "true"
    )
  })

  it("adds a new line on Shift+Enter and sends nothing", async () => {
    const fetch = stubCreate()
    const { user, onSent } = renderComposer()
    await user.type(await box(), "first{Shift>}{Enter}{/Shift}second")
    expect(await box()).toHaveValue("first\nsecond")
    expect(fetch).not.toHaveBeenCalled()
    expect(onSent).not.toHaveBeenCalled()
  })

  it("sends the trimmed prompt on Enter as an ask and opens the chat from Home", async () => {
    const fetch = stubCreate()
    const { user, onSent } = renderComposer()
    await user.type(await box(), "  checkout health  {Enter}")
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    expect(must(onSent.mock.calls[0])[0]).toMatchObject({
      via: "chat",
      opens: "chat",
    })
    expect(await sentBody(fetch)).toMatchObject({
      prompt: "checkout health",
      kind: "ask",
      client_id: anyString,
    })
    expect(await box()).toHaveValue("")
  })

  it("continues an open chat in place with a new client id per delivered message", async () => {
    const fetch = stubCreate()
    const { user, onSent } = renderComposer({ chatId: "c1" })
    await user.type(await box(), "one{Enter}")
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    await user.type(await box(), "two{Enter}")
    await waitFor(() => expect(onSent).toHaveBeenCalledTimes(2))
    const first = await sentBody(fetch, 0)
    const second = await sentBody(fetch, 1)
    expect(first).toMatchObject({ chat_id: "c1", kind: "ask" })
    expect(must(onSent.mock.calls[0])[0]).toMatchObject({ opens: "same" })
    expect(first.client_id).not.toBe(second.client_id)
  })

  it("asks about the dashboard the chat is about without changing it", async () => {
    const fetch = stubCreate()
    const { user, onSent } = renderComposer({
      subject: { kind: "dashboard", id: dashboardId },
      chatId: "c1",
    })
    await user.type(await box(), "add a p99 panel{Enter}")
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    expect(await sentBody(fetch)).toMatchObject({
      kind: "ask",
      dashboard_id: dashboardId,
      chat_id: "c1",
    })
  })

  it("recalls the sent prompt with the up arrow", async () => {
    stubCreate()
    const { user, onSent } = renderComposer()
    await user.type(await box(), "checkout health{Enter}")
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    await user.keyboard("{ArrowUp}")
    expect(await box()).toHaveValue("checkout health")
  })

  it.each([
    ["editor", true],
    ["admin", true],
    ["commenter", false],
    ["viewer", false],
  ])("offers /investigate in a chat to a %s: %s", async (role, offered) => {
    session.role = role
    const { user } = renderComposer({ chatId: "c1" })
    await user.type(await box(), "/inv")
    const hint = screen.queryByText(
      "asks a question and answers with a finding"
    )
    if (offered) expect(hint).toBeInTheDocument()
    else expect(hint).not.toBeInTheDocument()
  })

  it.each(["viewer", "commenter"])(
    "offers /investigate on Home to a %s",
    async (role) => {
      session.role = role
      const { user } = renderComposer()
      await user.type(await box(), "/inv")
      expect(
        screen.getByText("asks a question and answers with a finding")
      ).toBeInTheDocument()
    }
  )

  it("turns a typed /investigate into the Investigate kind and sends an investigation", async () => {
    const fetch = stubCreate()
    const { user, onSent } = renderComposer()
    await user.type(await box(), "/investigate ")
    expect(await box()).toHaveValue("")
    expect(screen.getByRole("button", { name: "Investigate" })).toHaveAttribute(
      "aria-pressed",
      "true"
    )
    await user.type(await box(), "why is checkout slow{Enter}")
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    expect(await sentBody(fetch)).toMatchObject({
      prompt: "why is checkout slow",
      kind: "investigate",
    })
  })

  it("offers no /revise", async () => {
    const { user } = renderComposer({
      subject: { kind: "dashboard", id: dashboardId },
    })
    await user.type(await box(), "/revise ")
    expect(await box()).toHaveValue("/revise ")
  })

  it("shows the model and effort in the footer", async () => {
    renderComposer()
    expect(
      await screen.findByText("claude-haiku-5-5, medium")
    ).toBeInTheDocument()
  })

  it("keeps the model as plain text when only one is allowed", async () => {
    renderComposer({}, true, ["claude-haiku-5-5"])
    expect(
      await screen.findByText("claude-haiku-5-5, medium")
    ).toBeInTheDocument()
    expect(screen.queryByRole("combobox", { name: "Model" })).toBeNull()
  })

  describe("with more than one model allowed", () => {
    const models = ["claude-haiku-5-5", "claude-sonnet-5-5"]

    it("sends no model until one is picked, so the server's default runs", async () => {
      const fetch = stubCreate()
      const { user, onSent } = renderComposer({}, true, models)
      expect(
        await screen.findByRole("combobox", { name: "Model" })
      ).toHaveTextContent("claude-haiku-5-5, medium")
      await user.type(await box(), "latency of checkout{Enter}")
      await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
      expect(await sentBody(fetch)).not.toHaveProperty("model")
    })

    it("lists the default first, sends the picked model and remembers it", async () => {
      const fetch = stubCreate()
      const { user, onSent, unmount } = renderComposer({}, true, models)
      await user.click(await screen.findByRole("combobox", { name: "Model" }))
      const options = await screen.findAllByRole("option")
      expect(options.map((option) => option.textContent)).toEqual([
        "claude-haiku-5-5default",
        "claude-sonnet-5-5",
      ])
      await user.click(must(options[1]))
      expect(screen.getByRole("combobox", { name: "Model" })).toHaveTextContent(
        "claude-sonnet-5-5, medium"
      )
      await user.type(await box(), "latency of checkout{Enter}")
      await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
      expect(await sentBody(fetch)).toMatchObject({
        model: "claude-sonnet-5-5",
      })
      unmount()

      renderComposer({}, true, models)
      expect(
        await screen.findByRole("combobox", { name: "Model" })
      ).toHaveTextContent("claude-sonnet-5-5, medium")
    })

    it("falls back to the default when the remembered model is no longer allowed", async () => {
      localStorage.setItem(
        "slashobserve-chat-model:u1",
        JSON.stringify("gone-m")
      )
      const fetch = stubCreate()
      const { user, onSent } = renderComposer({}, true, models)
      expect(
        await screen.findByRole("combobox", { name: "Model" })
      ).toHaveTextContent("claude-haiku-5-5, medium")
      await user.type(await box(), "latency of checkout{Enter}")
      await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
      expect(await sentBody(fetch)).not.toHaveProperty("model")
    })
  })

  it("asks for a question or a dashboard when empty, and for a change on a dashboard", async () => {
    stubCreate()
    const { user, unmount } = renderComposer()
    await user.click(await screen.findByRole("button", { name: "Send" }))
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Ask a question or describe a dashboard first."
    )
    unmount()
    const next = renderComposer({
      subject: { kind: "dashboard", id: dashboardId },
    })
    await next.user.click(await screen.findByRole("button", { name: "Send" }))
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Describe the change you want first."
    )
  })

  it("leaves a failure behind when the composer moves to another chat", async () => {
    stubCreate()
    const { user } = renderComposer({ movableChat: true })
    await user.click(await screen.findByRole("button", { name: "Send" }))
    expect(await screen.findByRole("alert")).toBeVisible()
    await user.click(screen.getByRole("button", { name: "Open another chat" }))
    expect(screen.queryByRole("alert")).toBeNull()
  })

  it("counts characters near the limit and marks an over-long prompt", async () => {
    const { user } = renderComposer()
    const field = await box()
    await user.click(field)
    await user.paste("a".repeat(3600))
    expect(screen.getByText("3600 of 4000")).toBeInTheDocument()
    await user.paste("a".repeat(401))
    expect(screen.getByText("4001 of 4000, too long")).toBeInTheDocument()
    expect(field).toHaveAttribute("aria-invalid", "true")
  })

  it("opens with a prefilled prompt and sends nothing until the person does", async () => {
    const fetch = stubCreate()
    renderComposer({ initialText: "Why is GET /api/products slow?" })
    expect(await box()).toHaveValue("Why is GET /api/products slow?")
    expect(fetch).not.toHaveBeenCalled()
  })

  it("offers Stop for the running request", async () => {
    stubCreate()
    renderComposer({ runningRequestId: runningId })
    expect(
      await screen.findByRole("button", { name: "Stop the run" })
    ).toBeInTheDocument()
  })

  describe("before the agent is known", () => {
    type AgentReply = (request: Request) => Promise<Response>

    function renderLoading(
      props: Parameters<typeof renderComposer>[0] = {
        initialText: "Why is it slow?",
      }
    ) {
      const posts: Record<string, unknown>[] = []
      const agentCalls: number[] = []
      const waiting: Array<(response: Response) => void> = []
      let reply: AgentReply = () =>
        new Promise<Response>((resolve) => {
          waiting.push(resolve)
        })
      vi.stubGlobal(
        "fetch",
        completing(
          vi.fn<(request: Request) => Promise<Response>>(async (request) => {
            if (request.method === "POST") {
              const body = (await request.clone().json()) as {
                prompt: string
              }
              posts.push(body)
              return json({ request: { id: "r1", prompt: body.prompt } }, 202)
            }
            if (new URL(request.url).pathname.endsWith("/agent")) {
              agentCalls.push(agentCalls.length)
              return reply(request)
            }
            return json({})
          })
        )
      )
      const view = renderComposer(props, false)
      return {
        ...view,
        posts,
        agentCalls,
        resolveAgent: (response: Response) => waiting.shift()?.(response),
        answerNext: (next: AgentReply) => {
          reply = next
        },
      }
    }

    function json(body: unknown, status = 200) {
      return new Response(JSON.stringify(body), {
        status,
        headers: { "Content-Type": "application/json" },
      })
    }

    const agentOk = () =>
      json({
        available: true,
        provider: "anthropic",
        model: "claude-haiku-5-5",
        effort: "medium",
        daily_max_cost_usd: null,
        today_cost_usd: null,
      })

    afterEach(() => {
      vi.useRealTimers()
      onlineManager.setOnline(true)
    })

    it("holds Enter, keeps the field editable and sends the latest text once", async () => {
      const { user, posts, resolveAgent } = renderLoading()
      const field = await box()
      await user.type(field, "{Enter}")
      expect(await screen.findByText(holdingText)).toBeVisible()
      expect(field).not.toHaveAttribute("readonly")
      await user.type(field, " Edited")
      await user.keyboard("{Enter}")
      expect(posts).toEqual([])
      resolveAgent(agentOk())
      await waitFor(() => expect(posts).toHaveLength(1))
      expect(posts[0]).toMatchObject({ prompt: "Why is it slow? Edited" })
      await waitFor(() => expect(screen.queryByText(holdingText)).toBeNull())
      expect(posts).toHaveLength(1)
      expect(toasts.message).not.toHaveBeenCalled()
    })

    it("shows the hold, the failure and the escape in a docked composer too", async () => {
      const { user, posts, resolveAgent } = renderLoading({
        initialText: "Why is it slow?",
        layout: "docked",
      })
      const field = await box()
      await user.type(field, "{Enter}")
      expect(await screen.findByText(holdingText)).toBeVisible()
      await user.keyboard("{Escape}")
      expect(screen.queryByText(holdingText)).toBeNull()
      await user.type(field, "{Enter}")
      await screen.findByText(holdingText)
      resolveAgent(json({}, 500))
      expect(await screen.findByText(agentFailedText)).toBeVisible()
      expect(posts).toEqual([])
    })

    it("holds a click on Send the same way", async () => {
      const { user, posts, resolveAgent } = renderLoading()
      await box()
      await user.click(screen.getByRole("button", { name: "Send" }))
      expect(await screen.findByText(holdingText)).toBeVisible()
      resolveAgent(agentOk())
      await waitFor(() => expect(posts).toHaveLength(1))
    })

    it("sends what the composer holds when the agent is ready, not when Enter was pressed", async () => {
      const { user, posts, resolveAgent } = renderLoading({
        initialText: "Why is it slow?",
        subject: { kind: "dashboard", id: dashboardId },
        removableSubject: true,
      })
      await box()
      await user.click(screen.getByRole("button", { name: "Send" }))
      await screen.findByText(holdingText)
      await user.click(screen.getByRole("button", { name: "Remove chip" }))
      resolveAgent(agentOk())
      await waitFor(() => expect(posts).toHaveLength(1))
      expect(posts[0]).not.toHaveProperty("dashboard_id")
    })

    it("drops the hold when the composer moves to another chat", async () => {
      const { user, posts, resolveAgent } = renderLoading({
        initialText: "Why is it slow?",
        movableChat: true,
      })
      await box()
      await user.click(screen.getByRole("button", { name: "Send" }))
      await screen.findByText(holdingText)
      await user.click(
        screen.getByRole("button", { name: "Open another chat" })
      )
      expect(screen.queryByText(holdingText)).toBeNull()
      resolveAgent(agentOk())
      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 20))
      })
      expect(posts).toEqual([])
    })

    it("cancels the hold on Escape", async () => {
      const { user, posts, resolveAgent } = renderLoading()
      const field = await box()
      await user.type(field, "{Enter}")
      await screen.findByText(holdingText)
      await user.keyboard("{Escape}")
      expect(screen.queryByText(holdingText)).toBeNull()
      resolveAgent(agentOk())
      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 20))
      })
      expect(posts).toEqual([])
    })

    it("cancels the hold when the text is cleared", async () => {
      const { user, posts, resolveAgent } = renderLoading()
      const field = await box()
      await user.type(field, "{Enter}")
      await screen.findByText(holdingText)
      await user.clear(field)
      expect(screen.queryByText(holdingText)).toBeNull()
      resolveAgent(agentOk())
      await act(async () => {
        await new Promise((resolve) => setTimeout(resolve, 20))
      })
      expect(posts).toEqual([])
    })

    it("never holds an empty prompt and says so at once", async () => {
      const { user, posts } = renderLoading({})
      await box()
      await user.click(screen.getByRole("button", { name: "Send" }))
      expect(await screen.findByRole("alert")).toHaveTextContent(
        "Ask a question or describe a dashboard first."
      )
      expect(screen.queryByText(holdingText)).toBeNull()
      expect(posts).toEqual([])
    })

    it("sends nothing and keeps the text when the agent cannot be reached, then holds again on the next send", async () => {
      const { user, posts, agentCalls, resolveAgent, answerNext } =
        renderLoading()
      const field = await box()
      await user.type(field, "{Enter}")
      await screen.findByText(holdingText)
      answerNext(() => Promise.resolve(json({}, 500)))
      resolveAgent(json({}, 500))
      expect(await screen.findByText(agentFailedText)).toBeVisible()
      expect(posts).toEqual([])
      expect(field).toHaveValue("Why is it slow?")
      const before = agentCalls.length
      let release: (response: Response) => void = () => undefined
      answerNext(
        () =>
          new Promise<Response>((resolve) => {
            release = resolve
          })
      )
      await user.type(field, "{Enter}")
      expect(await screen.findByText(holdingText)).toBeVisible()
      await waitFor(() => expect(agentCalls.length).toBe(before + 1))
      expect(posts).toEqual([])
      release(agentOk())
      await waitFor(() => expect(posts).toHaveLength(1))
    })

    it("fails the hold after the wait limit", async () => {
      vi.useFakeTimers({ shouldAdvanceTime: true })
      const { user, posts } = renderLoading()
      await user.type(await box(), "{Enter}")
      await screen.findByText(holdingText)
      await act(async () => {
        await vi.advanceTimersByTimeAsync(agentWaitMs)
      })
      expect(await screen.findByText(agentFailedText)).toBeVisible()
      expect(screen.queryByText(holdingText)).toBeNull()
      expect(posts).toEqual([])
    })

    it("fails at once while offline", async () => {
      onlineManager.setOnline(false)
      const { user, posts } = renderLoading()
      await user.type(await box(), "{Enter}")
      expect(await screen.findByText(agentFailedText)).toBeVisible()
      expect(posts).toEqual([])
    })

    it("says nothing was sent, with the no-model note, when the agent is off", async () => {
      const { user, posts, resolveAgent } = renderLoading()
      await user.type(await box(), "{Enter}")
      await screen.findByText(holdingText)
      resolveAgent(json({ available: false }))
      expect(await screen.findByText(nothingSentText)).toBeVisible()
      expect(
        screen.getByText("No model is connected to this server.")
      ).toBeVisible()
      expect(posts).toEqual([])
    })
  })
})

type Answer = Response | Error

function stubAnswers(...answers: Answer[]) {
  const bodies: Record<string, unknown>[] = []
  const fetch = vi.fn(async (request: Request) => {
    if (request.method !== "POST") {
      return reply({ service_accounts: [], connected: [], available: true })
    }
    bodies.push((await request.clone().json()) as Record<string, unknown>)
    const answer = answers.shift() ?? reply({}, 500)
    if (answer instanceof Error) throw answer
    return answer
  })
  vi.stubGlobal("fetch", completing(fetch))
  return bodies
}

function reply(body: unknown, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  })
}

function created(prompt: string) {
  return reply({ request: { id: "r1", prompt } }, 202)
}

function posted(replayed: boolean) {
  return reply(
    {
      thread: { id: "t1" },
      message: { id: "m1", thread_id: "t1", body: "first" },
      to: "everyone",
      replayed,
    },
    replayed ? 200 : 201
  )
}

const lost = () => new TypeError("Failed to fetch")
const broken = () => reply({ error: "boom", code: "internal" }, 503)
const reused = () =>
  reply({ error: "client id reused", code: "client_id_reused" }, 422)

function ThreadComposer({ onSent }: { onSent: (sent: SentResult) => void }) {
  const model = useComposer({
    subject: { kind: "dashboard", id: dashboardId },
    place: { kind: "thread", threadId: "t1", agent: null, agentOff: true },
    gate: ungated,
    onSent,
  })
  return (
    <Composer
      model={model}
      layout="page"
      label="Message the agent"
      placeholder="Reply"
    />
  )
}

function renderThread() {
  const queryClient = testQueryClient()
  const onSent = vi.fn<(sent: SentResult) => void>()
  const invalidate = vi.spyOn(queryClient, "invalidateQueries")
  const result = renderWithProviders(<ThreadComposer onSent={onSent} />, {
    queryClient,
    route: { path: "/", url: "/" },
  })
  return { ...result, onSent, invalidate }
}

describe("client ids", () => {
  beforeEach(() => toasts.error.mockReset())

  async function chatFailed() {
    await waitFor(() => expect(toasts.error).toHaveBeenCalled())
    toasts.error.mockReset()
  }

  it("keeps the id after a send whose outcome is unknown, even after an edit", async () => {
    const bodies = stubAnswers(broken(), created("second"))
    const { user, onSent } = renderComposer({ chatId: "c1" })
    const field = await box()
    await user.type(field, "first{Enter}")
    await chatFailed()
    await user.clear(field)
    await user.type(field, "first, again{Enter}")
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    expect(bodies).toHaveLength(2)
    expect(must(bodies[1]).client_id).toBe(must(bodies[0]).client_id)
  })

  it("keeps the id across a lost answer and its one resend", async () => {
    const bodies = stubAnswers(lost(), lost(), created("first"))
    const { user, onSent } = renderComposer({ chatId: "c1" })
    const field = await box()
    await user.type(field, "first{Enter}")
    await chatFailed()
    await user.type(field, "{Enter}")
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    expect(new Set(bodies.map((body) => body.client_id)).size).toBe(1)
  })

  it("says the first message was sent when the chat refuses the reused id, keeps the edit and sends it only when asked", async () => {
    const bodies = stubAnswers(broken(), reused(), created("edited"))
    const { user, onSent } = renderComposer({ chatId: "c1" })
    const field = await box()
    await user.type(field, "first{Enter}")
    await chatFailed()
    await user.clear(field)
    await user.type(field, "edited{Enter}")
    expect(await screen.findByText(supersededText)).toBeVisible()
    expect(field).toHaveValue("edited")
    expect(onSent).not.toHaveBeenCalled()
    expect(bodies).toHaveLength(2)
    await user.type(field, "{Enter}")
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    expect(bodies[2]).toMatchObject({ prompt: "edited" })
    expect(must(bodies[2]).client_id).not.toBe(must(bodies[0]).client_id)
  })

  it("takes a fresh id in another chat", async () => {
    const bodies = stubAnswers(broken(), created("first"))
    const { user, onSent } = renderComposer({ chatId: "c1", movableChat: true })
    await user.type(await box(), "first{Enter}")
    await chatFailed()
    await user.click(screen.getByRole("button", { name: "Open another chat" }))
    await user.type(await box(), "{Enter}")
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    expect(bodies[1]).toMatchObject({ chat_id: "another-chat" })
    expect(must(bodies[1]).client_id).not.toBe(must(bodies[0]).client_id)
  })

  it("refetches the thread and keeps the edit when a reply replays the first body", async () => {
    const bodies = stubAnswers(broken(), posted(true), posted(false))
    const { user, onSent, invalidate } = renderThread()
    const field = await box()
    await user.type(field, "first{Enter}")
    await screen.findByRole("alert")
    await user.clear(field)
    await user.type(field, "edited{Enter}")
    expect(await screen.findByText(supersededText)).toBeVisible()
    expect(field).toHaveValue("edited")
    expect(onSent).not.toHaveBeenCalled()
    expect(invalidate).toHaveBeenCalledWith({
      queryKey: ["threads", `dashboard:${dashboardId}`],
    })
    expect(must(bodies[1]).client_id).toBe(must(bodies[0]).client_id)
    await user.type(field, "{Enter}")
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    expect(bodies[2]).toMatchObject({ body: "edited" })
    expect(must(bodies[2]).client_id).not.toBe(must(bodies[0]).client_id)
  })

  it("treats a replay of the same body as sent", async () => {
    stubAnswers(broken(), posted(true))
    const { user, onSent } = renderThread()
    const field = await box()
    await user.type(field, "first{Enter}")
    await screen.findByRole("alert")
    await user.type(field, "{Enter}")
    await waitFor(() => expect(onSent).toHaveBeenCalledOnce())
    expect(screen.queryByText(supersededText)).toBeNull()
    expect(field).toHaveValue("")
  })
})

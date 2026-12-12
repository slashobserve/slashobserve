import { useState, type ReactNode } from "react"
import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import type { ObserveRequest } from "@/observe/queries"
import { PhoneHeaderHostContext } from "@/shell/phone-header"
import { TitleHostContext } from "@/shell/top-row-title"
import { fixture, type Partially } from "@/test/api-fixtures"
import { chatMessage, chatMessages } from "@/test/chat-messages"
import {
  ActionsHost,
  LeadHost,
  editor,
  fakeApi,
  problem,
  renderSignedIn,
} from "@/test/signed-in"

import { ThreadPane } from "./thread-pane"
import { ThreadView } from "./thread-view"

afterEach(() => vi.restoreAllMocks())

const agent = fixture(componentSchemas.AgentInfo, {
  available: true,
  model: "m1",
  effort: null,
})

function request(patch: Partially<ObserveRequest> = {}): ObserveRequest {
  return fixture(componentSchemas.AgentRequest, {
    id: "r1",
    kind: "investigate",
    state: "succeeded",
    status: "succeeded",
    started_at: "2026-12-09T13:41:00Z",
    finished_at: "2026-12-09T13:43:10Z",
    requested_by: { kind: "user", id: editor.id, name: "Ada" },
    steps: [
      fixture(componentSchemas.AgentStep, {
        message: "Queried checkout 5xx rate by route",
        status: "ok",
        duration_ms: 2100,
      }),
    ],
    live_text: null,
    usage: null,
    allowed_actions: ["rerun"],
    can_cancel: false,
    read_only: false,
    from: "2026-12-09T13:40:00Z",
    to: "2026-12-09T14:00:00Z",
    scope: null,
    finding: fixture(componentSchemas.Finding, {
      id: "f1",
      title: "payment timed out after its 13:40 deploy",
      markdown: "payment timed out",
      claims: [
        {
          text: "payment started timing out at 13:42",
          evidence: ["evidence-1"],
          inferred: false,
        },
      ],
      evidence: [{ id: "evidence-1", title: "payment request timeouts" }],
      evidence_windows: [],
      observation_id: null,
      ruled_out: ["Redis failover"],
      hypotheses: [],
      confidence: "high",
      from: "2026-12-09T13:40:00Z",
      to: "2026-12-09T14:00:00Z",
      as_of: null,
      checked: [],
      not_checked: [],
    }),
    ...patch,
  })
}

function root(resolvedAt: string | null = null) {
  return chatMessage({
    id: "m1",
    body: "Why did checkout 5xx jump at 13:40?",
    created_at: "2026-12-09T13:41:00Z",
    run: { id: "r1", kind: "investigate", state: "succeeded" },
    thread: {
      replies: 1,
      last_reply_at: null,
      resolved_at: resolvedAt,
      digest: {
        v: 1,
        root: "Why did checkout 5xx jump at 13:40?",
        run: { id: "r1", state: "succeeded", result_kind: "answer" },
        answer: { title: "payment timed out after its 13:40 deploy" },
      },
    },
  })
}

function reply() {
  return fixture(componentSchemas.Message, {
    id: "m2",
    thread_id: "m1",
    is_root: false,
    body: "Rolled payment back",
    created_at: "2026-12-09T13:58:00Z",
    can_edit: false,
    can_delete: false,
    mentions: [],
    reactions: [],
  })
}

function routes(
  run: ObserveRequest,
  extra: Record<string, unknown> = {},
  resolvedAt: string | null = null
) {
  return {
    "GET /agent": agent,
    "GET /chats/c1/messages": chatMessages([root(resolvedAt)]),
    "GET /chats/c1": fixture(componentSchemas.ChatDetail, {
      chat: fixture(componentSchemas.Chat, {
        id: "c1",
        title: "Checkout incident",
        visibility: "private",
        dashboard_id: null,
        observation_id: null,
        read_only: false,
        queued_turn: null,
      }),
      turns: [],
    }),
    "GET /threads/m1/messages": fixture(componentSchemas.ThreadPage, {
      threads: [],
      messages: [reply()],
      next_cursor: null,
      can_comment: true,
    }),
    "GET /observe/r1": { request: run },
    ...extra,
  }
}

function Hosts({ children }: { children: ReactNode }) {
  const [title, setTitle] = useState<HTMLElement | null>(null)
  const [phone, setPhone] = useState<HTMLElement | null>(null)
  return (
    <LeadHost>
      <ActionsHost>
        <TitleHostContext value={title}>
          <PhoneHeaderHostContext value={phone}>
            <div ref={setTitle} data-testid="title-host" />
            <div ref={setPhone} data-testid="phone-host" />
            {children}
          </PhoneHeaderHostContext>
        </TitleHostContext>
      </ActionsHost>
    </LeadHost>
  )
}

const place = { kind: "chat", chatId: "c1", threadId: "m1" } as const

function centre() {
  return (
    <Hosts>
      <ThreadView
        chatId="c1"
        threadId="m1"
        placement="centre"
        place={place}
        parentLabel="Checkout incident"
      />
    </Hosts>
  )
}

describe("thread in the right pane", () => {
  it("shows the thread, its run card and its replies under Thread and Evidence tabs", async () => {
    fakeApi(routes(request()))
    await renderSignedIn(
      <ThreadPane chatId="c1" threadId="m1" chatTitle="Checkout incident" />
    )
    expect(await screen.findByRole("heading", { name: "Thread" })).toBeVisible()
    expect(screen.getByRole("tab", { name: "Thread" })).toBeVisible()
    expect(screen.getByRole("tab", { name: /^Evidence/ })).toBeVisible()
    expect(await screen.findByText("Rolled payment back")).toBeVisible()
    const answer = await screen.findByRole("region", { name: "Answer" })
    expect(
      within(answer).getByText("payment timed out after its 13:40 deploy")
    ).toBeVisible()
    expect(within(answer).getByText("High confidence")).toBeVisible()
    expect(screen.getByRole("textbox", { name: "Message" })).toBeVisible()
  })

  it("expands to the page placement and closes back to the chat", async () => {
    fakeApi(routes(request()))
    const { router, user } = await renderSignedIn(
      <ThreadPane chatId="c1" threadId="m1" chatTitle="Checkout incident" />
    )
    expect(
      await screen.findByRole("link", { name: "Open as a page" })
    ).toHaveAttribute("href", "/chats/c1/t/m1?view=page")
    await user.click(screen.getByRole("button", { name: "Close thread" }))
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/chats/c1")
    )
  })

  it("resolves the thread", async () => {
    const api = fakeApi(
      routes(request(), {
        "POST /threads/m1/resolve": { thread: {} },
      })
    )
    const { user } = await renderSignedIn(
      <ThreadPane chatId="c1" threadId="m1" chatTitle="Checkout incident" />
    )
    await user.click(await screen.findByRole("button", { name: "Resolve" }))
    await waitFor(() =>
      expect(api.sent("POST", "/threads/m1/resolve")).toHaveLength(1)
    )
  })

  it("offers Reopen on a resolved thread", async () => {
    fakeApi(routes(request(), {}, "2026-12-09T14:30:00Z"))
    await renderSignedIn(
      <ThreadPane chatId="c1" threadId="m1" chatTitle="Checkout incident" />
    )
    expect(await screen.findByRole("button", { name: "Reopen" })).toBeVisible()
  })

  it("opens the cited evidence in the Evidence tab", async () => {
    fakeApi(routes(request()))
    const { user } = await renderSignedIn(
      <ThreadPane chatId="c1" threadId="m1" chatTitle="Checkout incident" />
    )
    await user.click(await screen.findByRole("button", { name: "Evidence 1" }))
    expect(screen.getByRole("tab", { name: /^Evidence/ })).toHaveAttribute(
      "aria-selected",
      "true"
    )
  })

  it("says so when the thread is not in the chat", async () => {
    fakeApi({
      ...routes(request()),
      "GET /chats/c1/messages": chatMessages([chatMessage({ id: "other" })]),
    })
    await renderSignedIn(
      <ThreadPane chatId="c1" threadId="m9" chatTitle="Checkout incident" />
    )
    expect(await screen.findByText("Thread not found")).toBeVisible()
  })
})

describe("thread in the centre", () => {
  it("shows the status line, title and the Thread, Steps and Evidence tabs", async () => {
    fakeApi(routes(request()))
    const { user } = await renderSignedIn(centre())
    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "payment timed out after its 13:40 deploy",
      })
    ).toBeVisible()
    expect(
      screen.getByText(/^Run at \d\d:\d\d · Investigation · Finding$/)
    ).toBeVisible()
    expect(screen.getAllByRole("tab").map((tab) => tab.textContent)).toEqual([
      "Thread",
      "Steps",
      "Evidence1",
    ])
    await user.click(screen.getByRole("tab", { name: "Steps" }))
    expect(
      await screen.findByText("Queried checkout 5xx rate by route")
    ).toBeVisible()
    expect(screen.getByText("2.1 s")).toBeVisible()
  })

  it("puts a back button to the chat, scrolled to the digest, before the breadcrumb", async () => {
    fakeApi(routes(request()))
    await renderSignedIn(centre())
    const link = await screen.findByRole("link", {
      name: "Back to Checkout incident",
    })
    expect(link).toHaveAttribute("href", "/chats/c1?message=m1")
    const crumb = await screen.findByRole("link", { name: "Checkout incident" })
    expect(crumb).toHaveAttribute("href", "/chats/c1")
  })

  it("stops a running run", async () => {
    const running = request({
      state: "running",
      status: "running",
      finished_at: null,
      can_cancel: true,
      finding: null,
      allowed_actions: ["cancel"],
    })
    const api = fakeApi(
      routes(running, {
        "POST /observe/r1/cancel": {
          request: { ...running, state: "canceling" },
        },
      })
    )
    const { user } = await renderSignedIn(centre())
    await user.click(await screen.findByRole("button", { name: "Stop" }))
    await waitFor(() =>
      expect(api.sent("POST", "/observe/r1/cancel")).toHaveLength(1)
    )
    expect(screen.queryByRole("button", { name: "Resolve" })).toBeNull()
  })

  it("resolves and re-runs a finished run", async () => {
    const api = fakeApi(
      routes(request(), {
        "POST /threads/m1/resolve": { thread: {} },
        "POST /observe/r1/rerun": { request: request({ id: "r2" }) },
      })
    )
    const { user } = await renderSignedIn(centre())
    await user.click(await screen.findByRole("button", { name: "Resolve" }))
    await waitFor(() =>
      expect(api.sent("POST", "/threads/m1/resolve")).toHaveLength(1)
    )
    const rerun = (await screen.findAllByRole("button", { name: "Re-run" }))[0]
    expect(rerun).toBeDefined()
    if (rerun !== undefined) await user.click(rerun)
    await waitFor(() =>
      expect(api.sent("POST", "/observe/r1/rerun")).toHaveLength(1)
    )
  })

  it("queues a follow-up sent while the run works", async () => {
    const running = request({
      state: "running",
      status: "running",
      finished_at: null,
      can_cancel: true,
      finding: null,
      allowed_actions: ["cancel"],
    })
    const api = fakeApi(
      routes(running, {
        "PUT /chats/c1/queued-turn": fixture(componentSchemas.Chat, {
          id: "c1",
          queued_turn: {
            prompt: "Also check cart",
            kind: "ask",
            state: "waiting",
            context: [],
            created_at: "2026-12-09T14:23:00Z",
            updated_at: "2026-12-09T14:23:00Z",
          },
        }),
      })
    )
    const { user } = await renderSignedIn(centre())
    const box = await screen.findByRole("textbox", { name: "Message" })
    await user.type(box, "Also check cart{Enter}")
    expect(
      await screen.findByText("Queued: starts when this step ends")
    ).toBeVisible()
    const [queued] = api.sent("PUT", "/chats/c1/queued-turn")
    expect(queued?.body).toMatchObject({
      prompt: "Also check cart",
      thread_id: "m1",
    })
  })

  it("draws the panel toggle only when a page gives one", async () => {
    fakeApi(routes(request()))
    const onToggle = vi.fn()
    const { user } = await renderSignedIn(
      <Hosts>
        <ThreadView
          chatId="c1"
          threadId="m1"
          placement="centre"
          place={place}
          parentLabel="Checkout incident"
          panel={{ label: "Observation", shown: true, onToggle }}
        />
      </Hosts>
    )
    await user.click(
      await screen.findByRole("button", { name: "Observation panel, shown" })
    )
    expect(onToggle).toHaveBeenCalledTimes(1)
  })

  it("draws no panel toggle on its own", async () => {
    fakeApi(routes(request()))
    await renderSignedIn(centre())
    await screen.findByRole("heading", { level: 1 })
    expect(screen.queryByRole("button", { name: /panel, / })).toBeNull()
  })

  it("shows a thread that is missing", async () => {
    fakeApi({
      ...routes(request()),
      "GET /threads/m9/messages": problem(404, "not_found"),
    })
    await renderSignedIn(
      <Hosts>
        <ThreadView
          chatId="c1"
          threadId="m9"
          placement="centre"
          place={place}
          parentLabel="Checkout incident"
        />
      </Hosts>
    )
    expect(await screen.findByText("Thread not found")).toBeVisible()
  })
})

describe("thread on a phone", () => {
  it("is its own page with the back button, Thread and Evidence tabs", async () => {
    const real = window.matchMedia.bind(window)
    vi.spyOn(window, "matchMedia").mockImplementation((query) =>
      Object.defineProperty(real(query), "matches", {
        value: query.includes("max-width: 899px"),
      })
    )
    fakeApi(routes(request()))
    await renderSignedIn(
      <Hosts>
        <ThreadView
          chatId="c1"
          threadId="m1"
          placement="phone"
          place={place}
          parentLabel="Checkout incident"
        />
      </Hosts>
    )
    const link = await screen.findByRole("link", { name: "Back to the chat" })
    expect(link).toHaveAttribute("href", "/chats/c1?message=m1")
    expect(screen.getByText("in Checkout incident")).toBeVisible()
    expect(screen.getAllByRole("tab").map((tab) => tab.textContent)).toEqual([
      "Thread",
      "Evidence1",
    ])
  })
})

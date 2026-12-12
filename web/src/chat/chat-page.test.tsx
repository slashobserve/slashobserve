import { screen, waitFor, within } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import type { Answer } from "@/answers/queries"
import type { ObserveRequest } from "@/observe/queries"
import { fixture, type Partially } from "@/test/api-fixtures"
import { chatMessage, chatMessages } from "@/test/chat-messages"
import { pageOf } from "@/test/paged"
import { editor, fakeApi, problem, renderSignedIn } from "@/test/signed-in"

import { ChatPage } from "./chat-page"

const thumbs = encodeURIComponent("👍")
const check = encodeURIComponent("✅")

const agent = fixture(componentSchemas.AgentInfo, {
  available: true,
  model: "m1",
  effort: null,
})

function request(patch: Partially<ObserveRequest> = {}): ObserveRequest {
  return fixture(componentSchemas.AgentRequest, {
    id: "r1",
    kind: "build",
    prompt: "Why is checkout slow?",
    investigation: false,
    chat_id: "c1",
    status: "succeeded",
    state: "succeeded",
    result_kind: "answer",
    dashboard_id: null,
    proposal_id: null,
    steps: [],
    usage: null,
    error: null,
    finding: null,
    read_only: false,
    redacted: false,
    requested_by: { kind: "user", id: editor.id, name: editor.name },
    started_at: "2026-11-25T14:00:00Z",
    finished_at: "2026-11-25T14:02:10Z",
    from: "2026-11-25T13:00:00Z",
    to: "2026-11-25T14:00:00Z",
    as_of: null,
    scope: null,
    ...patch,
  })
}

function answer(patch: Partially<Answer> = {}): Answer {
  return fixture(componentSchemas.Finding, {
    id: "f1",
    agent_request_id: "r1",
    observation_id: null,
    title: "Deploy raised latency",
    markdown: "The deploy raised latency.",
    evidence: [],
    from: "2026-11-25T13:00:00Z",
    to: "2026-11-25T14:00:00Z",
    as_of: null,
    suggested_change: null,
    ask_on: null,
    claims: [
      {
        text: "The deploy raised latency.",
        figures: [],
        evidence: [],
        inferred: true,
      },
    ],
    ...patch,
  })
}

function thread(patch: Record<string, unknown> = {}) {
  return {
    replies: 3,
    last_reply_at: new Date(Date.now() - 120_000).toISOString(),
    resolved_at: null,
    digest: fixture(componentSchemas.ThreadDigest, {
      v: 1,
      root: "Why is checkout slow?",
      run: { id: "r2", state: "succeeded", result_kind: "answer" },
      answer: { title: "Deploy raised latency" },
      participants: [
        {
          kind: "user",
          id: "u1",
          name: "Ada",
          agent_kind: null,
          client: null,
        },
        {
          kind: "agent",
          id: null,
          name: "Observer",
          agent_kind: "builtin",
          client: null,
        },
      ],
    }),
    ...patch,
  }
}

function serve(
  messages = [chatMessage()],
  extra: Record<string, unknown> = {},
  readOnly = false
) {
  return fakeApi({
    "GET /agent": agent,
    "GET /datasources": pageOf("datasources", []),
    "GET /chats/c1": fixture(componentSchemas.ChatDetail, { turns: [] }),
    "GET /chats/c1/pins": { pins: [] },
    "GET /chats/c1/messages": chatMessages(messages, { read_only: readOnly }),
    ...extra,
  })
}

describe("ChatPage", () => {
  it("lists the messages oldest first with one name each", async () => {
    serve([
      chatMessage({
        id: "m2",
        body: "And the cart?",
        created_at: "2026-11-25T14:05:00Z",
      }),
      chatMessage({ id: "m1", body: "Why is checkout slow?" }),
    ])
    await renderSignedIn(<ChatPage chatId="c1" />)
    const list = await screen.findByRole("region", { name: "Conversation" })
    const rows = await within(list).findAllByRole("article")
    expect(rows).toHaveLength(2)
    expect(rows[0]).toHaveTextContent("Why is checkout slow?")
    expect(rows[1]).toHaveTextContent("And the cart?")
    expect(within(rows[0] as HTMLElement).getByText("Ada")).toBeVisible()
  })

  it("shows a thread as a digest card that opens the thread", async () => {
    serve([chatMessage({ id: "m1", thread: thread() })], {
      "GET /observe/r2": { request: request({ id: "r2" }) },
    })
    await renderSignedIn(<ChatPage chatId="c1" />)
    const card = await screen.findByRole("link", {
      name: "Open thread: Deploy raised latency",
    })
    expect(card).toHaveAttribute("href", "/chats/c1/t/m1")
    const row = card.closest("article")
    await waitFor(() => expect(row).toHaveTextContent("Finding"))
    expect(row).toHaveTextContent("2 min 10 s")
    expect(row).toHaveTextContent("3 replies · last 2 min ago")
    expect(row).toHaveTextContent("Ada, Observer")
  })

  it("shows the live step of a running thread", async () => {
    const running = request({
      id: "r2",
      kind: "investigate",
      state: "running",
      status: "running",
      started_at: new Date(Date.now() - 60_000).toISOString(),
      finished_at: null,
      steps: [
        fixture(componentSchemas.AgentStep, { message: "Listed 37 metrics" }),
        fixture(componentSchemas.AgentStep, {
          message: "Reading cart traces from 13:30 to 14:00",
        }),
      ],
      usage: fixture(componentSchemas.AgentUsage, { call_limit: 12 }),
    })
    serve(
      [
        chatMessage({
          id: "m1",
          thread: thread({
            digest: fixture(componentSchemas.ThreadDigest, {
              v: 1,
              root: "Why is checkout slow?",
              run: { id: "r2", state: "running", result_kind: "none" },
            }),
          }),
        }),
      ],
      { "GET /observe/r2": { request: running } }
    )
    await renderSignedIn(<ChatPage chatId="c1" />)
    const card = await screen.findByRole("link", {
      name: "Open thread: Why is checkout slow?",
    })
    await waitFor(() =>
      expect(card.closest("article")).toHaveTextContent(
        "Investigation · step 2 of about 12 · Started 1 min ago"
      )
    )
    expect(
      screen.getByText("Reading cart traces from 13:30 to 14:00")
    ).toBeVisible()
  })

  it("applies a proposal from its digest", async () => {
    const proposal = fixture(componentSchemas.Proposal, {
      id: "p1",
      state: "open",
      revision: 2,
      allowed_actions: ["merge"],
      mergeability: "current",
      target_version: 4,
      conflicts: [],
    })
    const api = serve(
      [
        chatMessage({
          id: "m1",
          thread: thread({
            digest: fixture(componentSchemas.ThreadDigest, {
              v: 1,
              root: "Add a panel",
              run: { id: "r2", state: "succeeded", result_kind: "proposal" },
              proposal: { title: "Add an errors panel" },
            }),
          }),
        }),
      ],
      {
        "GET /observe/r2": {
          request: request({
            id: "r2",
            kind: "build",
            result_kind: "proposal",
            proposal_id: "p1",
          }),
        },
        "GET /proposals/p1": proposal,
        "POST /proposals/p1/merge": fixture(componentSchemas.ProposalSummary, {
          id: "p1",
          dashboard_id: "d1",
          state: "merged",
          merged_version: 4,
        }),
      }
    )
    const { user } = await renderSignedIn(<ChatPage chatId="c1" />)
    await user.click(
      await screen.findByRole("button", { name: "Apply as version 4" })
    )
    await waitFor(() =>
      expect(api.sent("POST", "/proposals/p1/merge")[0]?.body).toMatchObject({
        revision: 2,
      })
    )
  })

  it("answers an Ask inline and moves on in a thread", async () => {
    serve(
      [
        chatMessage({
          id: "m2",
          kind: "run",
          body: "The deploy raised latency.",
          run: { id: "r1", kind: "ask", state: "succeeded" },
        }),
      ],
      {
        "GET /observe/r1": { request: request({ finding: answer() }) },
      }
    )
    const { user, router } = await renderSignedIn(<ChatPage chatId="c1" />, {
      url: "/chats/c1",
    })
    expect(await screen.findByText("The deploy raised latency.")).toBeVisible()
    expect(
      await screen.findByRole("button", { name: "Save as observation" })
    ).toBeVisible()
    await user.click(
      screen.getByRole("button", { name: "Continue in a thread" })
    )
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/chats/c1/t/m2")
    )
  })

  it("does not offer a thread for an answer that is already in one", async () => {
    serve(
      [
        chatMessage({
          id: "m2",
          kind: "run",
          body: "The deploy raised latency.",
          run: { id: "r1", kind: "ask", state: "succeeded" },
          thread: {
            replies: 1,
            last_reply_at: null,
            resolved_at: null,
            digest: null,
          },
        }),
      ],
      {
        "GET /observe/r1": { request: request({ finding: answer() }) },
      }
    )
    await renderSignedIn(<ChatPage chatId="c1" />)
    expect(
      await screen.findByRole("button", { name: "Save as observation" })
    ).toBeVisible()
    expect(
      screen.queryByRole("button", { name: "Continue in a thread" })
    ).toBeNull()
  })

  it("saves an inline answer as an observation", async () => {
    const api = serve(
      [
        chatMessage({
          id: "m2",
          kind: "run",
          run: { id: "r1", kind: "ask", state: "succeeded" },
        }),
      ],
      {
        "GET /observe/r1": { request: request({ finding: answer() }) },
        "POST /observe/r1/observation": fixture(componentSchemas.AnswerSaved, {
          observation_id: "o1",
        }),
      }
    )
    const { user } = await renderSignedIn(<ChatPage chatId="c1" />)
    await user.click(
      await screen.findByRole("button", { name: "Save as observation" })
    )
    await waitFor(() =>
      expect(api.sent("POST", "/observe/r1/observation")).toHaveLength(1)
    )
  })

  it("says a message waits for an outside agent and cancels it", async () => {
    const waiting = request({
      id: "r3",
      state: "queued",
      status: "queued",
      finished_at: null,
      can_cancel: true,
      assigned_to: { kind: "grant", id: "g1", name: "Claude Code" },
    })
    const api = serve(
      [
        chatMessage({
          id: "m3",
          run: { id: "r3", kind: "ask", state: "queued" },
        }),
      ],
      {
        "GET /observe/r3": { request: waiting },
        "POST /observe/r3/cancel": {
          request: { ...waiting, state: "canceling" },
        },
      }
    )
    const { user } = await renderSignedIn(<ChatPage chatId="c1" />)
    expect(
      await screen.findByText("Waiting for Claude Code to pick this up…")
    ).toBeVisible()
    await user.click(screen.getByRole("button", { name: "Cancel" }))
    await waitFor(() =>
      expect(api.sent("POST", "/observe/r3/cancel")).toHaveLength(1)
    )
  })

  it("offers a reply in a thread on each message", async () => {
    serve()
    await renderSignedIn(<ChatPage chatId="c1" />)
    expect(
      await screen.findByRole("link", { name: "Reply in thread" })
    ).toHaveAttribute("href", "/chats/c1/t/m1")
  })

  it("toggles a reaction and says who reacted", async () => {
    let reactions = [
      {
        emoji: "👍",
        count: 1,
        mine: false,
        actors: [{ kind: "person" as const, id: "u2", name: "Grace" }],
      },
    ]
    const api = serve([], {
      "GET /chats/c1/messages": () =>
        chatMessages([chatMessage({ reactions })]),
      [`PUT /messages/m1/reactions/${thumbs}`]: () => {
        reactions = [
          {
            emoji: "👍",
            count: 2,
            mine: true,
            actors: [
              { kind: "person", id: "u2", name: "Grace" },
              { kind: "person", id: "u1", name: "Ada" },
            ],
          },
        ]
        return { message_id: "m1", reactions }
      },
      [`DELETE /messages/m1/reactions/${thumbs}`]: () => {
        reactions = [
          {
            emoji: "👍",
            count: 1,
            mine: false,
            actors: [{ kind: "person", id: "u2", name: "Grace" }],
          },
        ]
        return { message_id: "m1", reactions }
      },
    })
    const { user } = await renderSignedIn(<ChatPage chatId="c1" />)
    const chip = await screen.findByRole("button", {
      name: "1 reacted 👍, Grace",
    })
    expect(chip).toHaveAttribute("aria-pressed", "false")
    await user.click(chip)
    const mine = await screen.findByRole("button", {
      name: "2 reacted 👍, Grace, Ada",
    })
    expect(mine).toHaveAttribute("aria-pressed", "true")
    await user.click(mine)
    expect(
      await screen.findByRole("button", { name: "1 reacted 👍, Grace" })
    ).toHaveAttribute("aria-pressed", "false")
    expect(api.sent("PUT", `/messages/m1/reactions/${thumbs}`)).toHaveLength(1)
    expect(api.sent("DELETE", `/messages/m1/reactions/${thumbs}`)).toHaveLength(
      1
    )
  })

  it("shows a reaction at once and sends a second one while the first is in flight", async () => {
    const rocket = encodeURIComponent("🚀")
    let release: () => void = () => undefined
    const held = new Promise<void>((resolve) => {
      release = resolve
    })
    const api = serve([chatMessage()], {
      [`PUT /messages/m1/reactions/${thumbs}`]: async () => {
        await held
        return {
          message_id: "m1",
          reactions: [
            {
              emoji: "👍",
              count: 1,
              mine: true,
              actors: [{ kind: "person", id: "u1", name: "Ada" }],
            },
          ],
        }
      },
      [`PUT /messages/m1/reactions/${rocket}`]: {
        message_id: "m1",
        reactions: [],
      },
    })
    const { user } = await renderSignedIn(<ChatPage chatId="c1" />)
    await user.click(await screen.findByRole("button", { name: "React" }))
    await user.click(
      await screen.findByRole("button", { name: "React with 👍" })
    )
    expect(
      await screen.findByRole("button", { name: "1 reacted 👍, Ada" })
    ).toHaveAttribute("aria-pressed", "true")
    await user.click(screen.getByRole("button", { name: "Add a reaction" }))
    await user.click(
      await screen.findByRole("button", { name: "React with 🚀" })
    )
    expect(
      await screen.findByRole("button", { name: "1 reacted 🚀, Ada" })
    ).toBeVisible()
    await waitFor(() =>
      expect(api.sent("PUT", `/messages/m1/reactions/${rocket}`)).toHaveLength(
        1
      )
    )
    release()
  })

  it("takes a reaction back when it cannot be saved", async () => {
    const api = serve([chatMessage()], {
      [`PUT /messages/m1/reactions/${thumbs}`]: problem(500, "internal"),
    })
    const { user } = await renderSignedIn(<ChatPage chatId="c1" />)
    await user.click(await screen.findByRole("button", { name: "React" }))
    await user.click(
      await screen.findByRole("button", { name: "React with 👍" })
    )
    await waitFor(() =>
      expect(api.sent("PUT", `/messages/m1/reactions/${thumbs}`)).toHaveLength(
        1
      )
    )
    await waitFor(() =>
      expect(
        screen.queryByRole("button", { name: "1 reacted 👍, Ada" })
      ).toBeNull()
    )
  })

  it("reacts with the check mark from the picker", async () => {
    const api = serve([chatMessage()], {
      [`PUT /messages/m1/reactions/${check}`]: {
        message_id: "m1",
        reactions: [{ emoji: "✅", count: 1, mine: true, actors: [] }],
      },
    })
    const { user } = await renderSignedIn(<ChatPage chatId="c1" />)
    await user.click(await screen.findByRole("button", { name: "React" }))
    await user.click(
      await screen.findByRole("button", { name: "React with ✅" })
    )
    await waitFor(() =>
      expect(api.sent("PUT", `/messages/m1/reactions/${check}`)).toHaveLength(1)
    )
  })

  it("counts the evidence of the running answer in the header", async () => {
    const running = request({
      id: "r3",
      kind: "investigate",
      state: "running",
      status: "running",
      finished_at: null,
      steps: [
        fixture(componentSchemas.AgentStep, {
          query: fixture(componentSchemas.AgentStepQuery, {}),
        }),
        fixture(componentSchemas.AgentStep, {
          query: fixture(componentSchemas.AgentStepQuery, {}),
        }),
      ],
    })
    serve([chatMessage()], {
      "GET /chats/c1": fixture(componentSchemas.ChatDetail, {
        turns: [running],
      }),
      "GET /observe/r3": { request: running },
    })
    await renderSignedIn(<ChatPage chatId="c1" />)
    expect(
      await screen.findByRole("button", { name: "Evidence 2" })
    ).toBeVisible()
  })

  it("shows no composer in a read-only chat", async () => {
    serve([chatMessage()], {}, true)
    await renderSignedIn(<ChatPage chatId="c1" />)
    expect(await screen.findByText("Why is checkout slow?")).toBeVisible()
    expect(
      screen.queryByRole("textbox", { name: "Message the agent" })
    ).toBeNull()
  })

  it("loads earlier messages on request", async () => {
    let calls = 0
    fakeApi({
      "GET /agent": agent,
      "GET /datasources": pageOf("datasources", []),
      "GET /chats/c1": fixture(componentSchemas.ChatDetail, { turns: [] }),
      "GET /chats/c1/pins": { pins: [] },
      "GET /chats/c1/messages": (sent: { search: URLSearchParams }) => {
        calls += 1
        return sent.search.get("cursor") === null
          ? chatMessages([chatMessage({ id: "m2", body: "Newer" })], {
              next_cursor: "older",
              total_count: 2,
            })
          : chatMessages([chatMessage({ id: "m1", body: "Older" })], {
              total_count: 2,
            })
      },
    })
    const { user } = await renderSignedIn(<ChatPage chatId="c1" />)
    await user.click(
      await screen.findByRole("button", { name: "Earlier messages" })
    )
    const rows = await screen.findAllByRole("article")
    expect(rows[0]).toHaveTextContent("Older")
    expect(rows[1]).toHaveTextContent("Newer")
    expect(calls).toBeGreaterThanOrEqual(2)
  })

  it("says when the chat is not there and retries", async () => {
    fakeApi({
      "GET /agent": agent,
      "GET /datasources": pageOf("datasources", []),
      "GET /chats/c1": problem(404, "not_found"),
      "GET /chats/c1/messages": problem(404, "not_found"),
    })
    await renderSignedIn(<ChatPage chatId="c1" />)
    expect(await screen.findByText("Chat not found")).toBeVisible()
    expect(screen.getByRole("button", { name: "Retry" })).toBeVisible()
  })
})

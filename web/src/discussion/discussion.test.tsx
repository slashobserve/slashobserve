import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { threadKeys } from "@/api/keys"
import { componentSchemas } from "@/api/schema.zod.gen"
import type {
  Message,
  Thread,
  ThreadWithMessages,
} from "@/comments/thread-queries"
import { fixture, type Partially } from "@/test/api-fixtures"
import { problem, serveApi } from "@/test/api-routes"
import { renderAuthed } from "@/test/authed-render"

import { Discussion, DiscussionFeed } from "./discussion"
import { filterEntries, isFiltered, noFilter } from "./discussion-filter"
import {
  discussionEntries,
  discussionModel,
  messageVerb,
  quotedText,
  threadAllowsReply,
  type DiscussionChange,
} from "./discussion-model"
import { threadParam } from "./thread-param"

const target = "observation:o1"

function actor(id: string, label: string) {
  return {
    kind: "user" as const,
    id,
    name: label,
    label,
    origin: null,
    client: null,
    run_id: null,
    acting_for: null,
    agent: null,
  }
}

function thread(partial: Partially<Thread>): Thread {
  return fixture(componentSchemas.Thread, {
    status: "open",
    allowed_actions: ["reply", "resolve"],
    anchor: null,
    block_id: null,
    created_at: "2026-12-01T10:00:00Z",
    ...partial,
  })
}

function message(partial: Partially<Message>): Message {
  return fixture(componentSchemas.Message, {
    is_root: partial.id === partial.thread_id,
    actor: actor("u2", "Grace"),
    created_at: "2026-12-01T10:00:00Z",
    block_id: null,
    reply_to: null,
    edited_at: null,
    ...partial,
  })
}

function change(partial: Partial<DiscussionChange>): DiscussionChange {
  return {
    key: "c1",
    at: "2026-12-01T10:30:00Z",
    actor: actor("u3", "Lin"),
    verb: "edited",
    subject: { id: "b1", title: "Latency" },
    detail: null,
    ...partial,
  }
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("threadParam", () => {
  it.each([
    ["t-1_A", "t-1_A"],
    [["t1", "t2"], "t1"],
    ["bad id", undefined],
    ["x".repeat(65), undefined],
    [3, undefined],
  ])("reads %j as %j", (value, id) => {
    expect(threadParam(value)).toBe(id)
  })
})

describe("discussion model", () => {
  const page = thread({ id: "t1" })
  const block = thread({ id: "t2", block_id: "b1", allowed_actions: ["reply"] })
  const closed = thread({ id: "t3", block_id: "b2", allowed_actions: [] })

  it.each([
    [message({ id: "m1", thread_id: "m1" }), "commented"],
    [message({ id: "m2", thread_id: "m1" }), "replied"],
    [message({ id: "m1", thread_id: "t0", is_root: true }), "commented"],
    [
      message({
        id: "m2",
        thread_id: "m1",
        reply_to: { id: "m1", actor: actor("u1", "Ada"), excerpt: "" },
      }),
      "replied to Ada",
    ],
    [
      message({
        id: "m1",
        thread_id: "m1",
        mentions: [{ kind: "agent", id: "a", name: "observe" }],
      }),
      "mentioned the agent",
    ],
    [
      message({
        id: "m1",
        thread_id: "m1",
        mentions: [{ kind: "agent", id: "a", name: "observe" }],
        run: { id: "r1", status: "running", assigned_kind: "builtin" },
      }),
      "asked the agent",
    ],
    [
      message({
        id: "m1",
        thread_id: "m1",
        mentions: [{ kind: "user", id: "u1", name: "Ada" }],
      }),
      "commented",
    ],
  ])("names what a message did", (item, verb) => {
    expect(messageVerb(item)).toBe(verb)
  })

  it("posts to the page thread when it allows replies", () => {
    const model = discussionModel(
      [
        {
          thread: page,
          messages: [message({ id: "b", created_at: "2026-12-01T11:00:00Z" })],
        },
        {
          thread: block,
          messages: [message({ id: "a", created_at: "2026-12-01T11:00:00Z" })],
        },
      ],
      false,
      null
    )
    expect(model.messages.map((item) => item.id)).toEqual(["a", "b"])
    expect(model.posting.thread?.thread).toBe(page)
    expect(model.posting.canWrite).toBe(true)
  })

  it("leaves a thread on a panel out of the page thread", () => {
    const onPanel = thread({ id: "t4", panel_id: "p1" })
    expect(
      discussionModel([{ thread: onPanel, messages: [] }], true, null).posting
    ).toEqual({ thread: null, canWrite: true })
    expect(
      discussionModel(
        [
          { thread: onPanel, messages: [] },
          { thread: page, messages: [] },
        ],
        true,
        null
      ).posting.thread?.thread
    ).toBe(page)
  })

  it("posts into the quoted thread when replying, if it allows replies", () => {
    const threads = [
      { thread: block, messages: [] },
      { thread: closed, messages: [] },
    ]
    expect(
      discussionModel(threads, false, { thread_id: "t2" }).posting.thread
        ?.thread
    ).toBe(block)
    expect(discussionModel(threads, true, { thread_id: "t3" }).posting).toEqual(
      {
        thread: null,
        canWrite: true,
      }
    )
  })

  it("cannot write when the page thread refuses replies", () => {
    const readOnly = thread({ id: "t1", allowed_actions: [] })
    expect(
      discussionModel([{ thread: readOnly, messages: [] }], true, null).posting
    ).toEqual({
      thread: null,
      canWrite: false,
    })
  })

  it("knows which threads take replies", () => {
    const threads: ThreadWithMessages[] = [
      { thread: page, messages: [message({ id: "a" }), message({ id: "b" })] },
      { thread: closed, messages: [message({ id: "c" })] },
    ]
    expect(threadAllowsReply(threads, "t1")).toBe(true)
    expect(threadAllowsReply(threads, "t3")).toBe(false)
    expect(threadAllowsReply(threads, "zz")).toBe(false)
  })

  it("quotes mentions by name", () => {
    expect(
      quotedText("hi @[Ada](user:11111111-1111-4111-8111-111111111111) look")
    ).toBe("hi @Ada look")
  })

  it("orders changes before messages at the same moment", () => {
    const entries = discussionEntries(
      [
        message({
          id: "m1",
          thread_id: "m1",
          created_at: "2026-12-01T10:30:00Z",
        }),
      ],
      [change({ key: "b" }), change({ key: "a", at: "2026-12-01T09:00:00Z" })]
    )
    expect(entries.map((entry) => entry.key)).toEqual([
      "change:a",
      "change:b",
      "message:m1",
    ])
  })
})

describe("filterEntries", () => {
  const root = message({ id: "m1", thread_id: "m1", block_id: "b1" })
  const reply = message({
    id: "m2",
    thread_id: "m1",
    reply_to: { id: "m1", actor: actor("u2", "Grace"), excerpt: "" },
  })
  const other = message({ id: "m3", thread_id: "m3", block_id: "b2" })
  const entries = discussionEntries(
    [root, reply, other],
    [
      change({ key: "on-b1" }),
      change({ key: "on-b2", subject: { id: "b2", title: "B2" } }),
    ]
  )
  const keys = (filter: typeof noFilter) =>
    filterEntries(entries, filter).map((entry) => entry.key)

  it("matches a message to a block through the given lookup", () => {
    const onPanel = message({ id: "m4", thread_id: "m4" })
    expect(
      filterEntries(
        discussionEntries([onPanel, other], []),
        { show: "everything", blockId: "p1" },
        (item) => (item.id === "m4" ? "p1" : null)
      ).map((entry) => entry.key)
    ).toEqual(["message:m4"])
  })

  it.each([
    [
      noFilter,
      [
        "message:m1",
        "message:m2",
        "message:m3",
        "change:on-b1",
        "change:on-b2",
      ].sort(),
    ],
    [
      { show: "messages", blockId: null },
      ["message:m1", "message:m2", "message:m3"],
    ],
    [{ show: "changes", blockId: null }, ["change:on-b1", "change:on-b2"]],
    [
      { show: "everything", blockId: "b1" },
      ["change:on-b1", "message:m1", "message:m2"],
    ],
  ] as const)("keeps what the filter asks for", (filter, kept) => {
    expect(keys(filter).sort()).toEqual([...kept].sort())
    expect(isFiltered(filter)).toBe(filter !== noFilter)
  })
})

describe("Discussion", () => {
  function serveThreads(pages: {
    threads: Thread[]
    messages: Message[]
    can_comment: boolean
  }) {
    return serveApi({
      "GET /threads": { ...pages, next_cursor: null },
      "GET /mentionables": { people: [], agents: [] },
    })
  }

  it("shows messages and changes by day and jumps to a changed block", async () => {
    serveThreads({
      threads: [thread({ id: "m1", block_id: "b1" })],
      messages: [
        message({
          id: "m1",
          thread_id: "m1",
          body: "Latency is up",
          block_id: "b1",
        }),
        message({
          id: "m2",
          thread_id: "m1",
          body: "Agreed",
          actor: actor("u1", "Ada"),
          created_at: "2026-12-01T12:00:00Z",
          edited_at: "2026-12-01T12:05:00Z",
          reply_to: {
            id: "m1",
            actor: actor("u2", "Grace"),
            excerpt:
              "Latency @[Ada](user:11111111-1111-4111-8111-111111111111)",
          },
        }),
      ],
      can_comment: true,
    })
    const onSelect = vi.fn()
    const onShow = vi.fn()
    const { user } = renderAuthed(
      <DiscussionFeed
        target={target}
        emptyText="Nothing yet"
        changes={{ entries: [change({})], onSelect }}
        blocks={{
          items: [{ id: "b1", title: "Latency" }],
          anchor: null,
          onAnchorChange: () => {},
          onShow,
        }}
      />
    )
    const list = await screen.findByRole("list", { name: "Discussion" })
    expect(within(list).getByText("Latency is up")).toBeInTheDocument()
    expect(within(list).getByText("Latency @Ada")).toBeInTheDocument()
    expect(within(list).getByText("replied to Grace")).toBeInTheDocument()
    expect(within(list).getByText("edited")).toBeInTheDocument()
    await user.click(within(list).getByRole("button", { name: "Show Latency" }))
    expect(onShow).toHaveBeenCalledWith("b1")
    expect(
      screen.getByRole("combobox", { name: "Write on" })
    ).toHaveTextContent("On the whole page")
  })

  it("docks the composer under the messages of a page feed", async () => {
    serveThreads({
      threads: [thread({ id: "m1" })],
      messages: [message({ id: "m1", thread_id: "m1", body: "First" })],
      can_comment: true,
    })
    renderAuthed(
      <DiscussionFeed layout="page" target={target} emptyText="Nothing yet" />
    )
    const list = await screen.findByRole("list", { name: "Discussion" })
    expect(within(list).getByText("First")).toBeInTheDocument()
    const field = screen.getByPlaceholderText("Write a comment")
    expect(
      list.compareDocumentPosition(field) & Node.DOCUMENT_POSITION_FOLLOWING
    ).not.toBe(0)
  })

  it("asks the picked agent from a new comment and names the block it is on", async () => {
    const api = serveApi({
      "GET /threads": {
        threads: [],
        messages: [],
        next_cursor: null,
        can_comment: true,
      },
      "GET /mentionables": { people: [], agents: [] },
      "GET /agents": fixture(componentSchemas.AgentsOverview, {
        default_agent_id: "o1",
        agents: [
          fixture(componentSchemas.AgentListItem, {
            id: "o1",
            kind: "builtin",
            name: "Observer",
          }),
        ],
      }),
      "POST /threads": fixture(componentSchemas.ThreadSent, {
        thread: { id: "t9" },
        to: "everyone",
        replayed: false,
      }),
    })
    const { user } = renderAuthed(
      <DiscussionFeed
        target={target}
        emptyText="Nothing yet"
        blocks={{
          items: [{ id: "b1", title: "Latency" }],
          anchor: "b1",
          onAnchorChange: () => {},
          onShow: () => {},
        }}
      />
    )
    expect(await screen.findByText("Latency")).toBeVisible()
    await screen.findByRole("button", { name: /^Agent: Observer/ })
    const field = screen.getByPlaceholderText("Write a comment")
    await user.type(field, "Why?{Enter}")
    await waitFor(() => expect(api.calls("POST", "/threads")).toHaveLength(1))
    expect(api.calls("POST", "/threads")[0]?.body).toMatchObject({
      target,
      body: "Why? @observer",
      to: "agent",
      block_id: "b1",
    })
  })

  it("lets a reader reply to a message and stop replying", async () => {
    serveThreads({
      threads: [thread({ id: "m1" })],
      messages: [message({ id: "m1", thread_id: "m1", body: "First" })],
      can_comment: true,
    })
    const { user } = renderAuthed(
      <DiscussionFeed
        target={target}
        emptyText="Nothing yet"
        messageActions={(_, { reply }) =>
          reply === null ? null : (
            <button type="button" onClick={reply}>
              Reply
            </button>
          )
        }
      />
    )
    await user.click(await screen.findByRole("button", { name: "Reply" }))
    expect(screen.getByText("Replying to Grace")).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Stop replying" }))
    expect(screen.queryByText("Replying to Grace")).not.toBeInTheDocument()
  })

  it("hides the panel to write on while replying to a dashboard message", async () => {
    serveThreads({
      threads: [thread({ id: "m1" })],
      messages: [message({ id: "m1", thread_id: "m1", body: "First" })],
      can_comment: true,
    })
    const { user } = renderAuthed(
      <DiscussionFeed
        target="dashboard:d1"
        emptyText="Nothing yet"
        blocks={{
          items: [{ id: "p1", title: "Errors" }],
          anchor: "p1",
          onAnchorChange: () => {},
          onShow: () => {},
        }}
        messageActions={(_, { reply }) =>
          reply === null ? null : (
            <button type="button" onClick={reply}>
              Reply
            </button>
          )
        }
      />
    )
    await user.click(await screen.findByRole("button", { name: "Reply" }))
    expect(screen.queryByRole("combobox", { name: "Write on" })).toBeNull()
    await user.click(screen.getByRole("button", { name: "Stop replying" }))
    expect(
      screen.getByRole("combobox", { name: "Write on" })
    ).toBeInTheDocument()
  })

  describe("reactions", () => {
    const thumbs = "%F0%9F%91%8D"
    const rocket = "%F0%9F%9A%80"
    const grace = { kind: "person" as const, id: "u2", name: "Grace" }
    const ada = { kind: "person" as const, id: "u1", name: "Ada" }
    type Reactions = Message["reactions"]

    function serveReactions(
      initial: Reactions,
      react: (emoji: string, on: boolean) => Reactions,
      canComment = true
    ) {
      let current = initial
      const held: { release: () => void; stale: Reactions | null } = {
        release: () => {},
        stale: null,
      }
      const api = serveApi({
        "GET /threads": async () => {
          const stale = held.stale
          held.stale = null
          if (stale !== null) {
            await new Promise<void>((resolve) => {
              held.release = resolve
            })
          }
          const answer = stale ?? current
          return {
            threads: [thread({ id: "m1" })],
            messages: [
              message({ id: "m1", thread_id: "m1", reactions: answer }),
            ],
            next_cursor: null,
            can_comment: canComment,
          }
        },
        "GET /mentionables": { people: [], agents: [] },
        [`PUT /messages/m1/reactions/${thumbs}`]: () => {
          current = react("👍", true)
          return { message_id: "m1", reactions: current }
        },
        [`DELETE /messages/m1/reactions/${thumbs}`]: () => {
          current = react("👍", false)
          return { message_id: "m1", reactions: current }
        },
        [`PUT /messages/m1/reactions/${rocket}`]: () => {
          current = react("🚀", true)
          return { message_id: "m1", reactions: current }
        },
      })
      return { api, held }
    }

    const graceThumb: Reactions = [
      { emoji: "👍", count: 1, mine: false, actors: [grace] },
    ]

    it("adds the caller's reaction to an emoji others used and takes it back", async () => {
      const { api } = serveReactions(graceThumb, (_, on) =>
        on
          ? [{ emoji: "👍", count: 2, mine: true, actors: [grace, ada] }]
          : graceThumb
      )
      const { user } = renderAuthed(
        <DiscussionFeed target={target} emptyText="Nothing yet" />
      )
      const chip = await screen.findByRole("button", {
        name: "1 reacted 👍, Grace",
      })
      expect(chip).toHaveAttribute("aria-pressed", "false")
      await user.click(chip)
      const mine = await screen.findByRole("button", {
        name: "2 reacted 👍, Grace, Ada",
      })
      expect(mine).toHaveAttribute("aria-pressed", "true")
      expect(api.calls("PUT", `/messages/m1/reactions/${thumbs}`)).toHaveLength(
        1
      )
      await user.click(mine)
      expect(
        await screen.findByRole("button", { name: "1 reacted 👍, Grace" })
      ).toHaveAttribute("aria-pressed", "false")
      expect(
        api.calls("DELETE", `/messages/m1/reactions/${thumbs}`)
      ).toHaveLength(1)
    })

    it("offers a palette for a new reaction, also to someone who cannot comment, and sends it once", async () => {
      const { api } = serveReactions(
        [],
        () => [{ emoji: "🚀", count: 1, mine: true, actors: [ada] }],
        false
      )
      const { user } = renderAuthed(
        <DiscussionFeed target={target} emptyText="Nothing yet" />
      )
      await user.click(
        await screen.findByRole("button", { name: "Add a reaction" })
      )
      const rocketButton = await screen.findByRole("button", {
        name: "React with 🚀",
      })
      await user.dblClick(rocketButton)
      expect(
        await screen.findByRole("button", { name: "1 reacted 🚀, Ada" })
      ).toHaveAttribute("aria-pressed", "true")
      expect(api.calls("PUT", `/messages/m1/reactions/${rocket}`)).toHaveLength(
        1
      )
    })

    it("moves focus to the add button when the last reaction of an emoji goes", async () => {
      serveReactions(
        [{ emoji: "👍", count: 1, mine: true, actors: [ada] }],
        () => []
      )
      const { user } = renderAuthed(
        <DiscussionFeed target={target} emptyText="Nothing yet" />
      )
      await user.click(
        await screen.findByRole("button", { name: "1 reacted 👍, Ada" })
      )
      await waitFor(() =>
        expect(
          screen.getByRole("button", { name: "Add a reaction" })
        ).toHaveFocus()
      )
    })

    it("keeps a reaction made while a refetch was already in flight", async () => {
      const { held } = serveReactions(graceThumb, () => [
        { emoji: "👍", count: 2, mine: true, actors: [grace, ada] },
      ])
      const { user, queryClient } = renderAuthed(
        <DiscussionFeed target={target} emptyText="Nothing yet" />
      )
      const chip = await screen.findByRole("button", {
        name: "1 reacted 👍, Grace",
      })
      held.stale = graceThumb
      void queryClient.invalidateQueries({ queryKey: threadKeys.list(target) })
      await user.click(chip)
      held.release()
      expect(
        await screen.findByRole("button", {
          name: "2 reacted 👍, Grace, Ada",
        })
      ).toHaveAttribute("aria-pressed", "true")
      await new Promise((resolve) => setTimeout(resolve, 50))
      expect(
        screen.getByRole("button", { name: "2 reacted 👍, Grace, Ada" })
      ).toBeInTheDocument()
    })
  })

  it("folds resolved threads away until they are asked for", async () => {
    serveThreads({
      threads: [
        thread({ id: "m1" }),
        thread({ id: "m2", status: "resolved", allowed_actions: ["reopen"] }),
        thread({ id: "m3", status: "resolved", allowed_actions: ["reopen"] }),
      ],
      messages: [
        message({ id: "m1", thread_id: "m1", body: "Still open" }),
        message({ id: "m2", thread_id: "m2", body: "Settled one" }),
        message({ id: "m3", thread_id: "m3", body: "Settled two" }),
      ],
      can_comment: true,
    })
    const { user } = renderAuthed(
      <DiscussionFeed target={target} emptyText="Nothing yet" />
    )
    expect(await screen.findByText("Still open")).toBeInTheDocument()
    expect(screen.queryByText("Settled one")).not.toBeInTheDocument()
    const fold = screen.getByRole("button", { name: "2 resolved threads" })
    expect(fold).toHaveAttribute("aria-expanded", "false")
    await user.click(fold)
    expect(screen.getByText("Settled one")).toBeInTheDocument()
    expect(screen.getByText("Settled two")).toBeInTheDocument()
    expect(fold).toHaveAttribute("aria-expanded", "true")
    await user.click(fold)
    expect(screen.queryByText("Settled one")).not.toBeInTheDocument()
  })

  it("keeps the focused thread out of the fold", async () => {
    serveThreads({
      threads: [
        thread({ id: "m1" }),
        thread({ id: "m2", status: "resolved", allowed_actions: ["reopen"] }),
        thread({ id: "m3", status: "resolved", allowed_actions: ["reopen"] }),
      ],
      messages: [
        message({ id: "m1", thread_id: "m1", body: "Still open" }),
        message({ id: "m2", thread_id: "m2", body: "Settled one" }),
        message({ id: "m3", thread_id: "m3", body: "Settled two" }),
      ],
      can_comment: true,
    })
    renderAuthed(
      <DiscussionFeed
        target={target}
        emptyText="Nothing yet"
        focusedThreadId="m2"
      />
    )
    expect(await screen.findByText("Settled one")).toBeInTheDocument()
    expect(screen.queryByText("Settled two")).not.toBeInTheDocument()
    expect(
      screen.getByRole("button", { name: "1 resolved thread" })
    ).toBeInTheDocument()
  })

  it("highlights the root of a focused thread whose id is not its root message id", async () => {
    serveThreads({
      threads: [thread({ id: "legacy" })],
      messages: [
        message({
          id: "m1",
          thread_id: "legacy",
          is_root: true,
          body: "The root",
        }),
        message({
          id: "m2",
          thread_id: "legacy",
          is_root: false,
          body: "A reply",
        }),
      ],
      can_comment: true,
    })
    renderAuthed(
      <DiscussionFeed
        target={target}
        emptyText="Nothing yet"
        focusedThreadId="legacy"
      />
    )
    const root = (await screen.findByText("The root")).closest("li")
    expect(root).toHaveAttribute("aria-current", "true")
    expect(screen.getByText("A reply").closest("li")).not.toHaveAttribute(
      "aria-current"
    )
  })

  it("says so when every thread is resolved and folded", async () => {
    serveThreads({
      threads: [
        thread({ id: "m2", status: "resolved", allowed_actions: ["reopen"] }),
      ],
      messages: [message({ id: "m2", thread_id: "m2", body: "Settled" })],
      can_comment: true,
    })
    renderAuthed(
      <DiscussionFeed target={target} emptyText="Nothing yet" />
    )
    expect(
      await screen.findByText("Every thread here is resolved.")
    ).toBeInTheDocument()
    expect(screen.queryByText("Nothing yet")).not.toBeInTheDocument()
    expect(screen.queryByText("Settled")).not.toBeInTheDocument()
  })

  it("offers no fold when every thread is open", async () => {
    serveThreads({
      threads: [thread({ id: "m1" })],
      messages: [message({ id: "m1", thread_id: "m1", body: "Open" })],
      can_comment: true,
    })
    renderAuthed(
      <DiscussionFeed target={target} emptyText="Nothing yet" />
    )
    expect(await screen.findByText("Open")).toBeInTheDocument()
    expect(screen.queryByText(/resolved thread/)).not.toBeInTheDocument()
  })

  it("explains an empty discussion and a filtered one", async () => {
    serveThreads({ threads: [], messages: [], can_comment: true })
    const onClear = vi.fn()
    const { user } = renderAuthed(
      <>
        <DiscussionFeed target={target} emptyText="No messages yet" />
        <DiscussionFeed
          target={target}
          emptyText="unused"
          view={{ filter: { show: "changes", blockId: null }, onClear }}
        />
      </>
    )
    expect(await screen.findByText("No messages yet")).toBeInTheDocument()
    expect(
      screen.getByText("No entries match these filters.")
    ).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Clear filters" }))
    expect(onClear).toHaveBeenCalledOnce()
  })

  it("shows a read-only reader the read-only action instead of writing", async () => {
    serveThreads({
      threads: [thread({ id: "t1", allowed_actions: [] })],
      messages: [],
      can_comment: false,
    })
    renderAuthed(
      <DiscussionFeed
        target={target}
        emptyText="Nothing"
        readOnlyAction={<button type="button">Ask for access</button>}
      />
    )
    expect(
      await screen.findByRole("button", { name: "Ask for access" })
    ).toBeInTheDocument()
  })

  it("offers a retry when the discussion cannot load", async () => {
    let fail = true
    serveApi({
      "GET /threads": () =>
        fail
          ? problem(500, "internal", "database is down")
          : { threads: [], messages: [], next_cursor: null, can_comment: true },
    })
    const { user } = renderAuthed(
      <DiscussionFeed target={target} emptyText="Nothing here" />
    )
    expect(
      await screen.findByText("Could not load the discussion")
    ).toBeInTheDocument()
    expect(screen.getByText("Database is down.")).toBeInTheDocument()
    fail = false
    await user.click(screen.getByRole("button", { name: /Try again|Retry/ }))
    expect(await screen.findByText("Nothing here")).toBeInTheDocument()
  })

  it("announces new messages from other people", async () => {
    let messages = [message({ id: "m1", thread_id: "m1" })]
    serveApi({
      "GET /threads": () => ({
        threads: [thread({ id: "m1" })],
        messages,
        next_cursor: null,
        can_comment: true,
      }),
    })
    const { queryClient } = renderAuthed(
      <Discussion target={target} emptyText="Nothing" />
    )
    expect(
      await screen.findByRole("complementary", { name: "Discussion" })
    ).toBeInTheDocument()
    await screen.findByRole("list", { name: "Discussion" })
    messages = [
      ...messages,
      message({
        id: "m2",
        thread_id: "m1",
        actor: actor("u5", "Lin"),
        created_at: "2026-12-01T11:00:00Z",
      }),
      message({
        id: "m3",
        thread_id: "m1",
        actor: actor("u1", "Ada"),
        created_at: "2026-12-01T11:01:00Z",
      }),
    ]
    await queryClient.invalidateQueries()
    const statusText = () =>
      screen
        .getAllByRole("status")
        .map((status) => status.textContent)
        .join(" ")
    await waitFor(() => expect(statusText()).toContain("New message from Lin"))
    expect(statusText()).not.toContain("from Ada")
  })
})

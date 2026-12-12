import { screen, waitFor, within } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture, type Partially } from "@/test/api-fixtures"
import { must } from "@/panels/must"
import {
  ActionsHost,
  editor,
  fakeApi,
  problem,
  renderSignedIn,
  respond,
} from "@/test/signed-in"

import { blockSubject } from "./discussion-changes"
import { ObservationPage } from "./observation-page"
import type { Block, Observation } from "./queries"

const actor = {
  kind: "user" as const,
  id: editor.id,
  name: editor.name,
  origin: "web" as const,
  run_id: null,
  client: null,
  label: editor.name,
}

function block(patch: Partially<Block> = {}): Block {
  return fixture(componentSchemas.ObservationBlock, {
    id: "b1",
    observation_id: "o1",
    kind: "text",
    state: "live",
    position: 0,
    width: "full",
    height: null,
    version: 1,
    body: { markdown: "Checkout latency **doubled** after the deploy." },
    created_by: actor,
    agent_text: false,
    allowed_actions: ["update", "remove"],
    ...patch,
  })
}

function observation(patch: Partially<Observation> = {}): Observation {
  return fixture(componentSchemas.Observation, {
    id: "o1",
    folder_id: "f1",
    title: "Checkout slowed down",
    state: "open",
    summary: null,
    from: null,
    to: null,
    thread_id: null,
    run_id: null,
    dashboard_id: null,
    pinned: false,
    can_pin: false,
    message_count: 0,
    created_by: actor,
    allowed_actions: ["update", "move", "delete", "resolve"],
    blocks: [block()],
    ...patch,
  })
}

const reader = { comment: false, edit: false, manage: false, create: false }

function envelope(
  patch: Partially<Observation> = {},
  permissions = { comment: true, edit: true, manage: false, create: true }
) {
  return fixture(componentSchemas.ObservationEnvelope, {
    observation: observation(patch),
    folder: { id: "f1", title: "Payments", general: false, personal: false },
    permissions,
  })
}

function routes(extra: Record<string, unknown> = {}) {
  return {
    "GET /observations/o1": envelope(),
    "GET /observations/o1/rcas": { rcas: [] },
    "GET /threads": {
      threads: [],
      messages: [],
      next_cursor: null,
      can_comment: true,
    },
    "GET /agent": fixture(componentSchemas.AgentInfo, { available: true }),
    ...extra,
  }
}

function page() {
  return (
    <ActionsHost>
      <ObservationPage
        observationId="o1"
        rca={{ open: false, onOpenChange: vi.fn() }}
      />
    </ActionsHost>
  )
}

const agentBlock = block({
  id: "b2",
  position: 1,
  run_id: "r1",
  agent_text: true,
  created_by: { ...actor, run_id: "r1" },
  body: {
    markdown:
      'Root cause <img src=x onerror="alert(1)"> in `checkout` ![chart](https://evil.test/x.png) [see](https://evil.test)',
  },
})

describe("ObservationPage", () => {
  it("holds the discussion in the centre and the observation in a right panel", async () => {
    fakeApi(routes())
    await renderSignedIn(page(), { url: "/o/o1" })
    const panel = await screen.findByRole("complementary", {
      name: "Observation",
    })
    expect(
      within(panel).getByRole("button", { name: "Checkout slowed down" })
    ).toBeVisible()
    expect(within(panel).getByText("doubled")).toBeVisible()
    const feed = await screen.findByRole("list", { name: "Discussion" })
    expect(panel).not.toContainElement(feed)
    expect(
      screen.getByPlaceholderText("Comment, or type @ to ask an agent")
    ).toBeVisible()
    expect(
      within(panel).queryByPlaceholderText("Comment, or type @ to ask an agent")
    ).toBeNull()
  })

  it("keeps the focused thread out of the resolved fold", async () => {
    const thread = (id: string, status: "open" | "resolved") =>
      fixture(componentSchemas.Thread, {
        id,
        status,
        allowed_actions: status === "open" ? ["reply", "resolve"] : ["reopen"],
        anchor: null,
        block_id: null,
        created_at: "2026-12-01T10:00:00Z",
      })
    const message = (id: string, body: string) =>
      fixture(componentSchemas.Message, {
        id,
        thread_id: id,
        body,
        actor,
        created_at: "2026-12-01T10:00:00Z",
        block_id: null,
        reply_to: null,
        edited_at: null,
      })
    fakeApi(
      routes({
        "GET /threads": {
          threads: [
            thread("m1", "open"),
            thread("m2", "resolved"),
            thread("m3", "resolved"),
          ],
          messages: [
            message("m1", "Still open"),
            message("m2", "Settled one"),
            message("m3", "Settled two"),
          ],
          next_cursor: null,
          can_comment: true,
        },
      })
    )
    await renderSignedIn(
      <ActionsHost>
        <ObservationPage
          observationId="o1"
          focusedThreadId="m2"
          rca={{ open: false, onOpenChange: vi.fn() }}
        />
      </ActionsHost>,
      { url: "/o/o1" }
    )
    expect(await screen.findByText("Settled one")).toBeVisible()
    expect(screen.queryByText("Settled two")).toBeNull()
    expect(
      screen.getByRole("button", { name: "1 resolved thread" })
    ).toBeVisible()
  })

  it("hides the observation panel and brings it back from the top row", async () => {
    fakeApi(routes())
    const { user } = await renderSignedIn(page(), { url: "/o/o1" })
    const toggle = await screen.findByRole("button", { name: "Observation" })
    expect(toggle).toHaveAttribute("aria-pressed", "true")
    await user.click(
      screen.getByRole("button", { name: "Hide the observation" })
    )
    expect(
      screen.queryByRole("complementary", { name: "Observation" })
    ).toBeNull()
    expect(screen.queryByText("doubled")).toBeNull()
    expect(toggle).toHaveAttribute("aria-pressed", "false")
    expect(toggle).toHaveFocus()
    expect(
      screen.getByPlaceholderText("Comment, or type @ to ask an agent")
    ).toBeVisible()
    await user.click(toggle)
    expect(
      await screen.findByRole("complementary", { name: "Observation" })
    ).toBeVisible()
    expect(screen.getByText("doubled")).toBeVisible()
    expect(screen.getByRole("heading", { name: "Observation" })).toHaveFocus()
  })

  it("opens the observation panel when the discussion shows a block", async () => {
    fakeApi(routes())
    const { user } = await renderSignedIn(page(), { url: "/o/o1" })
    await user.click(
      await screen.findByRole("button", { name: "Hide the observation" })
    )
    const feed = await screen.findByRole("list", { name: "Discussion" })
    await user.click(
      within(feed).getByRole("button", { name: blockSubject(block()) })
    )
    expect(
      await screen.findByRole("complementary", { name: "Observation" })
    ).toBeVisible()
    expect(screen.getByText("doubled")).toBeVisible()
  })

  it("closes the block editor and shows the panel when the discussion shows a block", async () => {
    fakeApi(routes())
    const { user } = await renderSignedIn(page(), { url: "/o/o1" })
    await user.click(await screen.findByRole("button", { name: "Edit" }))
    expect(screen.getByRole("textbox", { name: "Text block" })).toBeVisible()
    expect(
      screen.getByRole("complementary", { name: "Observation", hidden: true })
    ).not.toBeVisible()
    const feed = await screen.findByRole("list", { name: "Discussion" })
    await user.click(
      within(feed).getByRole("button", { name: blockSubject(block()) })
    )
    await waitFor(() =>
      expect(screen.queryByRole("textbox", { name: "Text block" })).toBeNull()
    )
    expect(
      screen.getByRole("complementary", { name: "Observation" })
    ).toBeVisible()
    expect(screen.getByText("doubled")).toBeVisible()
  })

  it("renders an observation from its own record", async () => {
    const api = fakeApi(
      routes({
        "GET /observations/o1": envelope({ blocks: [block(), agentBlock] }),
      })
    )
    await renderSignedIn(page(), { url: "/o/o1" })
    expect(
      await screen.findByRole("button", { name: "Checkout slowed down" })
    ).toBeVisible()
    expect(screen.getByText("Open")).toBeVisible()
    expect(screen.getByRole("link", { name: "Payments" })).toHaveAttribute(
      "href",
      "/f/f1"
    )
    expect(screen.getByText("doubled").tagName).toBe("STRONG")
    const answer = screen.getByRole("region", { name: /^Root cause/ })
    expect(answer).toHaveTextContent(/Root cause in checkout/)
    expect(answer.querySelector("img, script")).toBeNull()
    expect(within(answer).getByRole("link", { name: /chart/ })).toHaveAttribute(
      "href",
      "https://evil.test/x.png"
    )
    expect(within(answer).getByText("checkout").tagName).toBe("CODE")
    await waitFor(() =>
      expect(document.title).toBe(
        "Checkout slowed down - Observations - SlashObserve"
      )
    )
    expect(
      api.requests.some((request) => request.path.startsWith("/chats"))
    ).toBe(false)
  })

  it.each([
    [404, "not_found"],
    [400, "invalid"],
  ])("explains an observation that answers %i", async (status, code) => {
    fakeApi(routes({ "GET /observations/o1": problem(status, code) }))
    await renderSignedIn(page(), { url: "/o/o1" })
    expect(
      await screen.findByRole("heading", { name: "Observation not found" })
    ).toBeVisible()
    expect(
      screen.getByRole("link", { name: "Back to Observations" })
    ).toHaveAttribute("href", "/observations")
  })

  it("retries an observation that could not load", async () => {
    let calls = 0
    fakeApi(
      routes({
        "GET /observations/o1": () =>
          ++calls === 1
            ? problem(500, "internal", "server fell over")
            : envelope(),
      })
    )
    const { user } = await renderSignedIn(page(), { url: "/o/o1" })
    expect(
      await screen.findByText("Could not load this observation")
    ).toBeVisible()
    await user.click(screen.getByRole("button", { name: "Retry" }))
    expect(
      await screen.findByRole("button", { name: "Checkout slowed down" })
    ).toBeVisible()
  })

  it("renames the observation and reports a refused title", async () => {
    let calls = 0
    const api = fakeApi(
      routes({
        "PATCH /observations/o1": () =>
          ++calls === 1
            ? problem(422, "invalid", "title is too long")
            : envelope({ title: "Checkout is slow" }),
      })
    )
    const { user } = await renderSignedIn(page(), { url: "/o/o1" })
    await user.click(
      await screen.findByRole("button", { name: "Checkout slowed down" })
    )
    const field = screen.getByRole("textbox", { name: "Title" })
    await user.clear(field)
    await user.type(field, "Checkout is slow{Enter}")
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Title is too long."
    )
    await user.type(field, "{Enter}")
    expect(
      await screen.findByRole("button", { name: "Checkout is slow" })
    ).toBeVisible()
    expect(api.sent("PATCH", "/observations/o1").at(-1)?.body).toEqual({
      title: "Checkout is slow",
    })
  })

  it("leaves the title alone on Escape or when unchanged", async () => {
    const api = fakeApi(routes())
    const { user } = await renderSignedIn(page(), { url: "/o/o1" })
    await user.click(
      await screen.findByRole("button", { name: "Checkout slowed down" })
    )
    await user.type(
      screen.getByRole("textbox", { name: "Title" }),
      " now{Escape}"
    )
    await user.click(
      screen.getByRole("button", { name: "Checkout slowed down" })
    )
    await user.type(screen.getByRole("textbox", { name: "Title" }), "{Enter}")
    expect(
      screen.getByRole("button", { name: "Checkout slowed down" })
    ).toBeVisible()
    expect(api.sent("PATCH", "/observations/o1")).toEqual([])
  })

  it("shows a plain title to someone who cannot rename", async () => {
    fakeApi(
      routes({ "GET /observations/o1": envelope({ allowed_actions: [] }) })
    )
    await renderSignedIn(page(), { url: "/o/o1" })
    expect(
      await screen.findByRole("heading", {
        level: 1,
        name: "Checkout slowed down",
      })
    ).toBeVisible()
    expect(
      screen.queryByRole("button", { name: "Checkout slowed down" })
    ).toBeNull()
    expect(screen.queryByRole("button", { name: "More actions" })).toBeNull()
  })

  it("resolves with a one-line summary", async () => {
    let calls = 0
    const api = fakeApi(
      routes({
        "POST /observations/o1/resolve": () =>
          ++calls === 1
            ? problem(409, "invalid_transition", "already resolved")
            : envelope({
                state: "resolved",
                summary: "Rolled back",
                allowed_actions: ["reopen"],
              }),
      })
    )
    const { user } = await renderSignedIn(page(), { url: "/o/o1" })
    await user.click(await screen.findByRole("button", { name: "Resolve" }))
    const dialog = await screen.findByRole("dialog", {
      name: "Resolve this observation",
    })
    const resolve = within(dialog).getByRole("button", { name: "Resolve" })
    expect(resolve).toHaveAttribute("aria-disabled", "true")
    const field = within(dialog).getByRole("textbox", { name: "Summary" })
    await user.type(field, "x".repeat(501))
    expect(
      within(dialog).getByText("Keep it under 500 characters")
    ).toBeVisible()
    await user.clear(field)
    await user.type(field, "Rolled back")
    expect(within(dialog).getByText("11/500")).toBeVisible()
    await user.click(resolve)
    expect(await within(dialog).findByText("Already resolved.")).toBeVisible()
    await user.click(resolve)
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull())
    expect(api.sent("POST", "/observations/o1/resolve").at(-1)?.body).toEqual({
      summary: "Rolled back",
    })
    expect(await screen.findByText("Resolved")).toBeVisible()
    expect(screen.getByText("Rolled back")).toBeVisible()
  })

  it("reopens a resolved observation and reports a failure", async () => {
    const { Toaster } = await import("@/components/ui/sonner")
    let calls = 0
    fakeApi(
      routes({
        "GET /observations/o1": envelope({
          state: "resolved",
          summary: "Rolled back",
          allowed_actions: ["reopen"],
        }),
        "POST /observations/o1/reopen": () =>
          ++calls === 1 ? problem(403, "forbidden") : envelope(),
      })
    )
    const { user } = await renderSignedIn(
      <>
        <Toaster />
        {page()}
      </>,
      { url: "/o/o1" }
    )
    await user.click(await screen.findByRole("button", { name: "Reopen" }))
    expect(
      await screen.findByText("The change could not be saved. Try again.")
    ).toBeInTheDocument()
    await user.click(screen.getByRole("button", { name: "Reopen" }))
    expect(await screen.findByText("Open")).toBeVisible()
  })

  it("edits a text block, keeping an empty or stale edit from saving", async () => {
    const theirs = block({ version: 2, body: { markdown: "Their words" } })
    let calls = 0
    const api = fakeApi(
      routes({
        "PATCH /blocks/b1": () =>
          ++calls === 1
            ? respond(409, {
                error: "stale",
                code: "version_conflict",
                current: theirs,
              })
            : {
                block: block({
                  version: 3,
                  body: { markdown: "Their words, and mine" },
                }),
              },
      })
    )
    const { user } = await renderSignedIn(page(), { url: "/o/o1" })
    await user.click(await screen.findByRole("button", { name: "Edit" }))
    const field = screen.getByRole("textbox", { name: "Text block" })
    await user.clear(field)
    await user.click(screen.getByRole("button", { name: "Save" }))
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Write something, or delete the block"
    )

    await user.type(field, "Mine")
    await user.keyboard("{Control>}{Enter}{/Control}")
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "Someone changed this block while you were editing"
    )
    await user.click(screen.getByRole("button", { name: "Use their version" }))
    expect(field).toHaveValue("Their words")
    await user.type(field, ", and mine")
    await user.click(screen.getByRole("button", { name: "Save" }))
    await waitFor(() =>
      expect(screen.queryByRole("textbox", { name: "Text block" })).toBeNull()
    )
    expect(api.sent("PATCH", "/blocks/b1").at(-1)?.body).toEqual({
      version: 2,
      body: { markdown: "Their words, and mine" },
    })
  })

  it("cancels a text edit with Escape", async () => {
    fakeApi(routes())
    const { user } = await renderSignedIn(page(), { url: "/o/o1" })
    await user.click(await screen.findByRole("button", { name: "Edit" }))
    await user.type(
      screen.getByRole("textbox", { name: "Text block" }),
      " more{Escape}"
    )
    expect(screen.queryByRole("textbox", { name: "Text block" })).toBeNull()
    expect(screen.getByRole("button", { name: "Edit" })).toHaveFocus()
  })

  it("deletes a person's block at once and asks before deleting an agent's", async () => {
    const api = fakeApi(
      routes({
        "GET /observations/o1": envelope({ blocks: [block(), agentBlock] }),
        "DELETE /blocks/b1": undefined,
        "DELETE /blocks/b2": undefined,
      })
    )
    const { user } = await renderSignedIn(page(), { url: "/o/o1" })
    const [first, second] = await screen.findAllByRole("button", {
      name: "Block actions",
    })
    await user.click(must(first))
    await user.click(
      await screen.findByRole("menuitem", { name: "Delete block" })
    )
    await waitFor(() =>
      expect(api.sent("DELETE", "/blocks/b1")).toHaveLength(1)
    )
    expect(api.sent("DELETE", "/blocks/b1")[0]?.search.get("version")).toBe("1")

    await user.click(must(second))
    await user.click(
      await screen.findByRole("menuitem", { name: "Delete block" })
    )
    const dialog = await screen.findByRole("alertdialog", {
      name: "Delete this block?",
    })
    expect(dialog).toHaveTextContent("was written by an agent")
    await user.click(
      within(dialog).getByRole("button", { name: "Delete block" })
    )
    await waitFor(() =>
      expect(api.sent("DELETE", "/blocks/b2")).toHaveLength(1)
    )
  })

  it("arranges blocks from a block's menu", async () => {
    const two = [
      block({ id: "a", position: 0 }),
      block({ id: "b", position: 1, body: { markdown: "Second" } }),
    ]
    const api = fakeApi(
      routes({
        "GET /observations/o1": envelope({ blocks: two }),
        "PUT /observations/o1/layout": { blocks: two },
      })
    )
    const { user } = await renderSignedIn(page(), { url: "/o/o1" })
    const [first] = await screen.findAllByRole("button", {
      name: "Block actions",
    })
    await user.click(must(first))
    expect(screen.queryByRole("menuitem", { name: "Move up" })).toBeNull()
    await user.click(await screen.findByRole("menuitem", { name: "Move down" }))
    await waitFor(() =>
      expect(api.sent("PUT", "/observations/o1/layout")).toHaveLength(1)
    )
    expect(api.sent("PUT", "/observations/o1/layout")[0]?.body).toEqual({
      blocks: [{ id: "b" }, { id: "a" }],
    })
  })

  it("keeps and discards suggested blocks", async () => {
    const suggested = block({
      id: "s1",
      state: "requested",
      position: 1,
      allowed_actions: ["keep", "discard"],
      body: { markdown: "Suggested" },
    })
    const other = block({
      id: "s2",
      state: "requested",
      position: 2,
      allowed_actions: ["keep", "discard"],
      body: { markdown: "Another" },
    })
    const api = fakeApi(
      routes({
        "GET /observations/o1": envelope({
          blocks: [block(), suggested, other],
        }),
        "POST /blocks/s1/keep": {
          block: { ...suggested, state: "live", version: 2 },
        },
        "POST /blocks/s2/discard": undefined,
      })
    )
    const { user } = await renderSignedIn(page(), { url: "/o/o1" })
    expect(await screen.findAllByText("Ada suggests this block")).toHaveLength(
      2
    )
    const [keep] = screen.getAllByRole("button", { name: "Keep" })
    await user.click(must(keep))
    await waitFor(() =>
      expect(api.sent("POST", "/blocks/s1/keep")[0]?.body).toEqual({
        version: 1,
      })
    )
    const [, discard] = screen.getAllByRole("button", { name: "Discard" })
    await user.click(must(discard))
    await waitFor(() =>
      expect(api.sent("POST", "/blocks/s2/discard")).toHaveLength(1)
    )
  })

  it("deletes the observation and returns to the list", async () => {
    const api = fakeApi(routes({ "DELETE /observations/o1": undefined }))
    const { user, router } = await renderSignedIn(page(), { url: "/o/o1" })
    await user.click(
      await screen.findByRole("button", { name: "More actions" })
    )
    await user.click(
      await screen.findByRole("menuitem", { name: "Delete observation" })
    )
    const dialog = await screen.findByRole("alertdialog", {
      name: "Delete this observation?",
    })
    await user.click(
      within(dialog).getByRole("button", { name: "Delete observation" })
    )
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/observations")
    )
    expect(api.sent("DELETE", "/observations/o1")).toHaveLength(1)
  })

  it("keeps the delete dialog open with the reason it failed", async () => {
    fakeApi(routes({ "DELETE /observations/o1": problem(403, "forbidden") }))
    const { user } = await renderSignedIn(page(), { url: "/o/o1" })
    await user.click(
      await screen.findByRole("button", { name: "More actions" })
    )
    await user.click(
      await screen.findByRole("menuitem", { name: "Delete observation" })
    )
    const dialog = await screen.findByRole("alertdialog")
    await user.click(
      within(dialog).getByRole("button", { name: "Delete observation" })
    )
    expect(
      await within(dialog).findByText(/^One observation could not be deleted/)
    ).toBeVisible()
  })

  it("pins the observation to its dashboard", async () => {
    const { Toaster } = await import("@/components/ui/sonner")
    const api = fakeApi(
      routes({
        "GET /observations/o1": envelope({ can_pin: true, dashboard_id: "d1" }),
        "POST /observations/o1/pin": {
          dashboard_id: "d1",
          annotation_id: "a1",
        },
      })
    )
    const { user } = await renderSignedIn(
      <>
        <Toaster />
        {page()}
      </>,
      { url: "/o/o1" }
    )
    await user.click(
      await screen.findByRole("button", { name: "More actions" })
    )
    await user.click(
      await screen.findByRole("menuitem", { name: "Pin to dashboard" })
    )
    expect(
      await screen.findByText("Pinned to the dashboard")
    ).toBeInTheDocument()
    expect(api.sent("POST", "/observations/o1/pin")).toHaveLength(1)
  })

  it("copies a link to the observation", async () => {
    const { Toaster } = await import("@/components/ui/sonner")
    fakeApi(routes())
    const { user } = await renderSignedIn(
      <>
        <Toaster />
        {page()}
      </>,
      { url: "/o/o1" }
    )
    const writeText = vi.fn(() => Promise.resolve())
    Object.defineProperty(navigator, "clipboard", {
      value: { writeText },
      configurable: true,
    })
    await user.click(await screen.findByRole("button", { name: "Share" }))
    expect(await screen.findByText("Link copied")).toBeInTheDocument()
    expect(writeText).toHaveBeenCalledWith(`${window.location.origin}/o/o1`)
  })

  it("offers to publish an RCA when allowed", async () => {
    const onOpenChange = vi.fn()
    fakeApi(
      routes({
        "GET /observations/o1": envelope({ allowed_actions: ["publish"] }),
      })
    )
    const { user } = await renderSignedIn(
      <ActionsHost>
        <ObservationPage
          observationId="o1"
          rca={{ open: false, onOpenChange }}
        />
      </ActionsHost>,
      { url: "/o/o1" }
    )
    await user.click(
      await screen.findByRole("button", { name: "Publish as RCA" })
    )
    expect(onOpenChange).toHaveBeenCalledWith(true)
  })

  it("invites a first block on an empty page", async () => {
    fakeApi(routes({ "GET /observations/o1": envelope({ blocks: [] }) }))
    await renderSignedIn(page(), { url: "/o/o1" })
    expect(await screen.findByText(/Nothing on this page yet/)).toBeVisible()
  })

  it("folds a long agent answer", async () => {
    const long = [
      "Checkout slowed because the cache was cold. ".repeat(10),
      "Later detail ".repeat(30),
    ].join("\n\n")
    fakeApi(
      routes({
        "GET /observations/o1": envelope(
          {
            blocks: [
              block({
                run_id: "r1",
                agent_text: true,
                allowed_actions: [],
                body: { markdown: long },
              }),
            ],
          },
          reader
        ),
      })
    )
    const { user } = await renderSignedIn(page(), {
      url: "/o/o1",
      principal: { ...editor, role: "viewer" },
    })
    const more = await screen.findByRole("button", {
      name: "The rest of the answer",
    })
    expect(screen.queryByText(/Later detail/)).toBeNull()
    await user.click(more)
    expect(screen.getByText(/Later detail/)).toBeVisible()
  })
})

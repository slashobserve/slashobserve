import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, beforeEach, describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import type { RequestSummary } from "@/observe/queries"
import { usePromptPanel } from "@/prompts/prompt-panel-store"
import { fixture, type Partially } from "@/test/api-fixtures"
import { editor, fakeApi, problem, renderSignedIn } from "@/test/signed-in"

import { ChatHistory } from "./chat-history"
import { useHistoryPanel } from "./history-store"

function request(patch: Partially<RequestSummary> = {}): RequestSummary {
  return fixture(componentSchemas.RequestSummary, {
    id: "r1",
    title: "Slow checkout",
    prompt: "Why is checkout slow?",
    kind: "build",
    intent: "ask",
    base_version: null,
    comment_id: null,
    state: "succeeded",
    status: "succeeded",
    result_kind: "answer",
    dashboard_id: "d1",
    dashboard_title: "Checkout",
    observation_id: null,
    observation_title: null,
    pinned_at: null,
    created_at: "2026-11-25T09:00:00Z",
    ...patch,
  })
}

function page(requests: RequestSummary[], next: string | null = null) {
  return { requests, next_cursor: next, summary: null }
}

function imported(
  id: string,
  counts: Partial<Record<"total" | "unverified" | "placeholder", number>>
) {
  return fixture(componentSchemas.ImportMeta, {
    id,
    dashboard_id: `d-${id}`,
    title: `Imported ${id}`,
    counts: {
      total: 1,
      imported: 1,
      partial: 0,
      placeholder: 0,
      unverified: 0,
      ...counts,
    },
    created_at: "2026-11-25T09:00:00Z",
  })
}

beforeEach(() => {
  useHistoryPanel.setState({ open: true, tab: "chats" })
})

afterEach(() => {
  usePromptPanel.setState({ target: null })
})

describe("ChatHistory", () => {
  it("groups one's chats and opens the one picked", async () => {
    fakeApi({
      "GET /observe": page([
        request(),
        request({
          id: "r2",
          title: "Pinned chat",
          pinned_at: "2026-11-25T10:00:00Z",
        }),
      ]),
    })
    const { user, router } = await renderSignedIn(
      <ChatHistory currentChatId="r1" />
    )

    const pinned = await screen.findByRole("region", { name: "Pinned" })
    expect(within(pinned).getByText("Pinned chat")).toBeVisible()
    const checkout = screen.getByRole("region", { name: "Checkout" })
    const row = within(checkout).getByRole("button", { name: /^Slow checkout/ })
    expect(row).toHaveAttribute("aria-current", "true")
    await user.click(row)
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/chats/r1")
    )
  })

  it("searches the chats", async () => {
    const api = fakeApi({
      "GET /observe": (sent: { search: URLSearchParams }) =>
        sent.search.get("q") === null ? page([request()]) : page([]),
    })
    const { user } = await renderSignedIn(<ChatHistory />)
    await screen.findByText("Slow checkout")
    await user.type(
      screen.getByRole("searchbox", { name: "Search chats" }),
      "nothing"
    )
    expect(await screen.findByText('No chats match "nothing".')).toBeVisible()
    expect(api.requests.at(-1)?.search.get("q")).toBe("nothing")
  })

  it("invites a first request", async () => {
    fakeApi({ "GET /observe": page([]) })
    await renderSignedIn(<ChatHistory />)
    expect(
      await screen.findByText(
        "No requests yet. Ask for a dashboard to start one."
      )
    ).toBeVisible()
  })

  it("retries a list that could not load", async () => {
    let calls = 0
    fakeApi({
      "GET /observe": () =>
        ++calls === 1 ? problem(500, "internal") : page([request()]),
    })
    const { user } = await renderSignedIn(<ChatHistory />)
    expect(
      await screen.findByText("Could not load your requests.")
    ).toBeVisible()
    await user.click(screen.getByRole("button", { name: "Retry" }))
    expect(await screen.findByText("Slow checkout")).toBeVisible()
  })

  it("loads older chats on request", async () => {
    fakeApi({
      "GET /observe": (sent: { search: URLSearchParams }) =>
        sent.search.get("cursor") === null
          ? page([request()], "next")
          : page([request({ id: "r3", title: "Older chat" })]),
    })
    const { user } = await renderSignedIn(<ChatHistory />)
    await user.click(await screen.findByRole("button", { name: "Load more" }))
    expect(await screen.findByText("Older chat")).toBeVisible()
  })

  it("saves a chat's prompt for later", async () => {
    fakeApi({ "GET /observe": page([request()]) })
    const { user } = await renderSignedIn(<ChatHistory />)
    await user.click(await screen.findByRole("button", { name: "Save prompt" }))
    expect(usePromptPanel.getState().target).toEqual({
      kind: "create",
      body: "Why is checkout slow?",
      returnFocusId: "history-save-prompt-r1",
    })
  })

  it("offers no prompt saving to a viewer", async () => {
    fakeApi({ "GET /observe": page([request()]) })
    await renderSignedIn(<ChatHistory />, {
      principal: { ...editor, role: "viewer" },
    })
    await screen.findByText("Slow checkout")
    expect(screen.queryByRole("button", { name: "Save prompt" })).toBeNull()
  })

  it("deletes the open chat and leaves for Observe", async () => {
    const api = fakeApi({
      "GET /observe": page([request()]),
      "DELETE /observe/r1": undefined,
    })
    const { user, router } = await renderSignedIn(
      <ChatHistory currentChatId="r1" />
    )
    await user.click(
      await screen.findByRole("button", { name: "Chat actions: Slow checkout" })
    )
    await user.click(await screen.findByRole("menuitem", { name: "Delete" }))
    const dialog = await screen.findByRole("alertdialog")
    expect(
      within(dialog).getByText(/The answer stays on the chat page/)
    ).toBeVisible()
    await user.click(
      within(dialog).getByRole("button", { name: "Delete chat" })
    )
    await waitFor(() => expect(router.state.location.pathname).toBe("/ask"))
    expect(api.sent("DELETE", "/observe/r1")).toHaveLength(1)
  })

  it("renames a chat in place", async () => {
    const api = fakeApi({
      "GET /observe": page([request()]),
      "PATCH /observe/r1": {
        request: fixture(componentSchemas.AgentRequest, { id: "r1" }),
      },
    })
    const { user } = await renderSignedIn(<ChatHistory />)
    await user.click(
      await screen.findByRole("button", { name: "Chat actions: Slow checkout" })
    )
    await user.click(await screen.findByRole("menuitem", { name: "Rename" }))
    await user.type(
      screen.getByRole("textbox", { name: "Chat title" }),
      " now{Enter}"
    )
    await waitFor(() =>
      expect(api.sent("PATCH", "/observe/r1")[0]?.body).toEqual({
        title: "Slow checkout now",
      })
    )
  })

  it("lists imports with their status", async () => {
    useHistoryPanel.setState({ tab: "imports" })
    fakeApi({
      "GET /observe": page([]),
      "GET /imports": {
        imports: [
          imported("i1", { total: 3, unverified: 2 }),
          imported("i2", { placeholder: 1 }),
          imported("i3", {}),
        ],
        next_cursor: null,
      },
    })
    await renderSignedIn(<ChatHistory />)
    expect(
      await screen.findByRole("link", { name: /Imported i1/ })
    ).toHaveTextContent("2 unverified")
    expect(screen.getByRole("link", { name: /Imported i1/ })).toHaveTextContent(
      "3 panels"
    )
    expect(screen.getByRole("link", { name: /Imported i2/ })).toHaveTextContent(
      "1 placeholder"
    )
    expect(screen.getByRole("link", { name: /Imported i3/ })).toHaveTextContent(
      "Imported"
    )
  })

  it("invites a first import and retries a failed list", async () => {
    useHistoryPanel.setState({ tab: "imports" })
    let calls = 0
    fakeApi({
      "GET /observe": page([]),
      "GET /imports": () =>
        ++calls === 1
          ? problem(500, "internal")
          : { imports: [], next_cursor: null },
    })
    const { user } = await renderSignedIn(<ChatHistory />)
    expect(
      await screen.findByText("Could not load your imports.")
    ).toBeVisible()
    await user.click(screen.getByRole("button", { name: "Retry" }))
    expect(await screen.findByText("No imports yet.")).toBeVisible()
  })

  it("loads more imports and switches tabs", async () => {
    useHistoryPanel.setState({ tab: "imports" })
    fakeApi({
      "GET /observe": page([request()]),
      "GET /imports": (sent: { search: URLSearchParams }) => ({
        imports: [
          imported(sent.search.get("cursor") === null ? "i1" : "i2", {}),
        ],
        next_cursor: sent.search.get("cursor") === null ? "next" : null,
      }),
    })
    const { user } = await renderSignedIn(<ChatHistory />)
    await user.click(await screen.findByRole("button", { name: "Load more" }))
    expect(
      await screen.findByRole("link", { name: /Imported i2/ })
    ).toBeVisible()
    await user.click(screen.getByRole("tab", { name: "Chats" }))
    expect(useHistoryPanel.getState().tab).toBe("chats")
    expect(await screen.findByText("Slow checkout")).toBeVisible()
  })
})

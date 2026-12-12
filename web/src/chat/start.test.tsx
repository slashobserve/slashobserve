import { screen, waitFor } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { editor, fakeApi, problem, renderSignedIn } from "@/test/signed-in"

import { ExampleChips } from "./example-chips"
import { NoAgentNote } from "./no-agent-note"
import { RecentChats } from "./recent-chats"

const agentOn = fixture(componentSchemas.AgentInfo, { available: true })

const datasources = {
  datasources: [
    fixture(componentSchemas.DatasourceStatus, {
      uid: "prom",
      type: "prometheus",
      name: "Prometheus",
      healthy: true,
    }),
  ],
}

const dashboards = {
  dashboards: [
    fixture(componentSchemas.DashboardListItem, {
      id: "d1",
      title: "Checkout",
      permissions: { comment: true, edit: true, manage: false, create: false },
      updated_by: { id: editor.id, name: editor.name },
    }),
  ],
  next_cursor: null,
  total_count: 1,
}

function chat(id: string, patch: object = {}) {
  return fixture(componentSchemas.Chat, {
    id,
    title: `Chat ${id}`,
    dashboard_id: null,
    last_turn: null,
    scope: null,
    last_turn_at: "2026-11-25T09:00:00Z",
    ...patch,
  })
}

describe("RecentChats", () => {
  it("lists the latest chats by kind and state", async () => {
    const api = fakeApi({
      "GET /chats": {
        chats: [
          chat("c1"),
          chat("c2", {
            dashboard_id: "d1",
            last_turn: fixture(componentSchemas.ChatTurnSummary, {
              state: "running",
              investigation: false,
            }),
          }),
          chat("c3", {
            last_turn: fixture(componentSchemas.ChatTurnSummary, {
              state: "succeeded",
              investigation: true,
            }),
          }),
        ],
        next_cursor: null,
      },
    })
    await renderSignedIn(<RecentChats />)
    expect(
      await screen.findByRole("link", { name: /Chat c1/ })
    ).toHaveAttribute("href", "/chats/c1")
    expect(screen.getByRole("img", { name: "Ask" })).toBeInTheDocument()
    expect(
      screen.getByRole("img", { name: "About a dashboard" })
    ).toBeInTheDocument()
    expect(
      screen.getByRole("img", { name: "Investigation" })
    ).toBeInTheDocument()
    expect(screen.getByRole("link", { name: /Chat c2/ })).toHaveTextContent(
      "Running"
    )
    expect(screen.getByRole("link", { name: "All chats" })).toHaveAttribute(
      "href",
      "/chats"
    )
    expect(api.requests[0]?.search.get("limit")).toBe("5")
  })

  it("hides itself with no chats and retries a failed list", async () => {
    let calls = 0
    fakeApi({
      "GET /chats": () =>
        ++calls === 1
          ? problem(500, "internal")
          : { chats: [], next_cursor: null },
    })
    const { user } = await renderSignedIn(<RecentChats />)
    expect(
      await screen.findByText("Could not load recent chats.")
    ).toBeVisible()
    await user.click(screen.getByRole("button", { name: "Retry" }))
    await waitFor(() =>
      expect(screen.queryByText("Your recent chats")).toBeNull()
    )
  })
})

describe("ExampleChips", () => {
  it("asks an example question in a new chat", async () => {
    const api = fakeApi({
      "GET /agent": agentOn,
      "GET /datasources": datasources,
      "GET /dashboards": dashboards,
      "POST /observe": {
        request: fixture(componentSchemas.AgentRequest, {
          id: "r9",
          chat_id: null,
        }),
      },
    })
    const { user, router } = await renderSignedIn(<ExampleChips />)
    const group = await screen.findByRole("group", { name: "Example prompts" })
    expect(group).toBeVisible()
    await user.click(
      screen.getByRole("button", {
        name: "Which routes are slowest right now?",
      })
    )
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/chats/r9")
    )
    expect(api.sent("POST", "/observe")[0]?.body).toMatchObject({
      prompt: "Which routes are slowest right now?",
      kind: "ask",
    })
  })

  it("opens a change to one's own dashboard in the composer", async () => {
    fakeApi({
      "GET /agent": agentOn,
      "GET /datasources": datasources,
      "GET /dashboards": dashboards,
    })
    const { user, router } = await renderSignedIn(<ExampleChips />)
    await user.click(
      await screen.findByRole("button", {
        name: "Add a latency row to Checkout",
      })
    )
    await waitFor(() =>
      expect(router.state.location.search).toMatchObject({
        prompt: "Add a latency row to Checkout",
        dashboard: "d1",
        kind: "revise",
      })
    )
  })

  it("reports an example that could not be sent", async () => {
    const { Toaster } = await import("@/components/ui/sonner")
    fakeApi({
      "GET /agent": agentOn,
      "GET /datasources": datasources,
      "GET /dashboards": dashboards,
      "POST /observe": problem(429, "too_many_requests", "too many runs"),
    })
    const { user } = await renderSignedIn(
      <>
        <Toaster />
        <ExampleChips />
      </>
    )
    await user.click(
      await screen.findByRole("button", {
        name: "Which routes are slowest right now?",
      })
    )
    expect(
      await screen.findByText(/Too many runs\. Try again when one finishes\./)
    ).toBeInTheDocument()
  })

  it("shows nothing while no model is connected", async () => {
    fakeApi({
      "GET /agent": { ...agentOn, available: false },
      "GET /datasources": datasources,
      "GET /dashboards": dashboards,
    })
    await renderSignedIn(<ExampleChips />)
    await waitFor(() => expect(screen.queryByRole("group")).toBeNull())
  })
})

describe("NoAgentNote", () => {
  it("says how to connect a model", async () => {
    fakeApi({})
    await renderSignedIn(<NoAgentNote />)
    expect(
      screen.getByText("No model is connected to this server.")
    ).toBeVisible()
    expect(screen.getByText("SLASHOBSERVE_LLM_PROVIDER").tagName).toBe("CODE")
  })

  it("says the built-in agent is off and links to connecting one, with no provider advice", async () => {
    fakeApi({
      "GET /me": fixture(componentSchemas.Me, {
        ...editor,
        builtin_agent: false,
        studio: false,
      }),
    })
    await renderSignedIn(<NoAgentNote />)
    expect(await screen.findByText("The built-in agent is off.")).toBeVisible()
    expect(
      screen.getByRole("link", { name: "Connect an agent" })
    ).toHaveAttribute("href", "/agents?connect=1")
    expect(screen.queryByText("SLASHOBSERVE_LLM_PROVIDER")).toBeNull()
    expect(
      screen.queryByText("No model is connected to this server.")
    ).toBeNull()
  })
})

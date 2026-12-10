import type { ReactNode } from "react"
import { QueryClientProvider } from "@tanstack/react-query"
import { act, renderHook, screen, waitFor } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { dashboardKeys, answerKeys, observeKeys } from "@/api/keys"
import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture, type Partially } from "@/test/api-fixtures"
import { testQueryClient } from "@/test/render"
import {
  created,
  fakeApi,
  problem,
  renderSignedIn,
  respond,
} from "@/test/signed-in"

import { useSaveBuild } from "./build"
import { BuildWaiting, NothingSaved } from "./build-waiting"
import {
  agentInfoQuery,
  sharePreviewQuery,
  useCreateObserveRequest,
  useDeleteChatTurns,
  useMyRequests,
  useObserveRequest,
  usePinChat,
  usePollFailures,
  useRenameChat,
  useRetryRequest,
  useSaveAnswer,
  useShareAnswer,
  useWithdrawShare,
  type ObserveRequest,
} from "./queries"
import type { RunPageMove } from "./run-page"
import { useRunPageMove } from "./use-run-page-move"
import { useSettledRefresh } from "./use-settled-refresh"

function run(patch: Partially<ObserveRequest> = {}): ObserveRequest {
  return fixture(componentSchemas.AgentRequest, { id: "r1", ...patch })
}

function hook<T>(use: () => T) {
  const queryClient = testQueryClient()
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={queryClient}>{children}</QueryClientProvider>
  )
  return { ...renderHook(use, { wrapper }), queryClient }
}

describe("observe requests", () => {
  it("sends a prompt with only the context it was given", async () => {
    const api = fakeApi({ "POST /observe": { request: run() } })
    const { result, queryClient } = hook(() => useCreateObserveRequest())

    await act(() =>
      result.current.mutateAsync({
        prompt: "why",
        kind: "investigate",
        chatId: "c1",
        clientId: "k1",
        dashboardId: "d1",
        observationId: "o1",
        panelId: "p1",
        blockId: "b1",
        anchor: fixture(componentSchemas.Anchor, {}),
        from: "now-1h",
        to: "now",
        timeZone: "Europe/Berlin",
        asOf: "2026-01-01T00:00:00Z",
        datasourceUids: ["prom"],
        services: ["checkout"],
        model: "m1",
      })
    )
    await act(() =>
      result.current.mutateAsync({
        kind: "revise",
        appliesFindingId: "f1",
        dashboardId: "d1",
        datasourceUids: [],
        services: [],
      })
    )

    const [first, second] = api.sent("POST", "/observe")
    expect(first?.body).toMatchObject({
      prompt: "why",
      kind: "investigate",
      chat_id: "c1",
      client_id: "k1",
      dashboard_id: "d1",
      observation_id: "o1",
      panel_id: "p1",
      block_id: "b1",
      from: "now-1h",
      to: "now",
      time_zone: "Europe/Berlin",
      as_of: "2026-01-01T00:00:00Z",
      datasource_uids: ["prom"],
      services: ["checkout"],
      model: "m1",
    })
    expect(second?.body).toEqual({
      applies_finding_id: "f1",
      kind: "revise",
      dashboard_id: "d1",
      time_zone: expect.any(String) as string,
    })
    expect(queryClient.getQueryData(observeKeys.request("r1"))).toMatchObject({
      id: "r1",
    })
  })

  it("refreshes the agent when it turns out to be off", async () => {
    fakeApi({
      "POST /observe": problem(503, "agent_unavailable"),
      "GET /agent": fixture(componentSchemas.AgentInfo, { available: true }),
    })
    const { result, queryClient } = hook(() => useCreateObserveRequest())
    await queryClient.query(agentInfoQuery())
    await act(async () => {
      await result.current
        .mutateAsync({ prompt: "x", kind: "ask" })
        .catch(() => undefined)
    })
    expect(queryClient.getQueryState(observeKeys.agent())?.isInvalidated).toBe(
      true
    )
  })

  it("lists one's requests with the filters asked for", async () => {
    const summary = fixture(componentSchemas.RequestSummary, {
      id: "r1",
      status: "succeeded",
    })
    const api = fakeApi({
      "GET /observe": {
        requests: [summary, summary],
        next_cursor: null,
        summary: null,
      },
    })
    const { result } = hook(() =>
      useMyRequests({
        q: "slow",
        pinned: true,
        dashboardId: "d1",
        observationId: "o1",
        chatId: "c1",
        scope: "all",
        states: ["running"],
        anchored: true,
      })
    )
    await waitFor(() => expect(result.current.requests).toHaveLength(1))
    expect(Object.fromEntries(api.requests[0]?.search ?? [])).toEqual({
      q: "slow",
      pinned: "true",
      dashboard_id: "d1",
      observation_id: "o1",
      chat_id: "c1",
      scope: "all",
      state: "running",
      anchored: "true",
      limit: "20",
    })
  })

  it("reads a request and counts its failed polls", async () => {
    fakeApi({ "GET /observe/r1": { request: run({ status: "succeeded" }) } })
    const { result } = hook(() => ({
      request: useObserveRequest("r1"),
      failures: usePollFailures("r1"),
    }))
    await waitFor(() => expect(result.current.request.data?.id).toBe("r1"))
    expect(result.current.failures).toBe(0)
  })

  it.each([
    ["  ", null],
    [" Checkout ", "Checkout"],
  ])("renames a chat %j to %j", async (title, sent) => {
    const api = fakeApi({ "PATCH /observe/r1": { request: run() } })
    const { result } = hook(() => useRenameChat("r1"))
    await act(() => result.current.mutateAsync(title))
    expect(api.sent("PATCH", "/observe/r1")[0]?.body).toEqual({ title: sent })
  })

  it("pins, deletes, retries and saves runs", async () => {
    const api = fakeApi({
      "PATCH /observe/r1": { request: run() },
      "DELETE /observe/r1": undefined,
      "DELETE /observe/r2": undefined,
      "POST /observe/r1/retry": respond(202, { request: run({ id: "r3" }) }),
      "POST /observe/r1/observation": created({
        observation_id: "o1",
        url: "/o/o1",
        replayed: false,
        outcome: "created",
      }),
    })
    const { result } = hook(() => ({
      pin: usePinChat("r1"),
      remove: useDeleteChatTurns(["r1", "r2"]),
      retry: useRetryRequest("r1"),
      save: useSaveAnswer("r1"),
    }))
    await act(async () => {
      await result.current.pin.mutateAsync(true)
      await result.current.remove.mutateAsync()
      await result.current.retry.mutateAsync()
      await result.current.save.mutateAsync()
    })
    expect(api.sent("PATCH", "/observe/r1")[0]?.body).toEqual({ pinned: true })
    expect(
      api.requests.map((request) => `${request.method} ${request.path}`)
    ).toEqual([
      "PATCH /observe/r1",
      "DELETE /observe/r1",
      "DELETE /observe/r2",
      "POST /observe/r1/retry",
      "POST /observe/r1/observation",
    ])
  })

  it("previews, shares and withdraws an answer in a thread", async () => {
    const api = fakeApi({
      "GET /observe/r1/share-preview": fixture(componentSchemas.SharePreview, {
        run_id: "r1",
      }),
      "POST /observe/r1/share": created({
        thread_id: "t1",
        message_id: "m1",
        replayed: false,
      }),
      "DELETE /threads/t1/share": undefined,
    })
    const { result, queryClient } = hook(() => ({
      share: useShareAnswer("r1", "dashboard:d1"),
      withdraw: useWithdrawShare("r1", "dashboard:d1"),
    }))
    await queryClient.query(sharePreviewQuery("r1", { observationId: "o1" }))
    await act(async () => {
      await result.current.share.mutateAsync({ threadId: "t1", note: "fyi" })
      await result.current.share.mutateAsync({ observationId: "o1" })
      await result.current.withdraw.mutateAsync("t1")
    })
    expect(api.requests[0]?.search.toString()).toBe("observation_id=o1")
    expect(api.sent("POST", "/observe/r1/share").map((r) => r.body)).toEqual([
      { thread_id: "t1", note: "fyi" },
      { observation_id: "o1" },
    ])
    expect(api.sent("DELETE", "/threads/t1/share")).toHaveLength(1)
  })

  it("saves a build into its dashboard", async () => {
    const api = fakeApi({
      "POST /observe/r1/build/save": created({
        dashboard_id: "d1",
        version: 2,
        url: "/d/d1",
        replayed: false,
      }),
    })
    const { result } = hook(() => useSaveBuild("r1"))
    await act(() => result.current.mutateAsync())
    expect(api.sent("POST", "/observe/r1/build/save")).toHaveLength(1)
  })
})

describe("refreshing when a run settles", () => {
  it("invalidates the lists and the dashboard once the run stops", () => {
    fakeApi({})
    const { rerender, queryClient } = hook(() => undefined)
    const keys = [
      observeKeys.mineAll(),
      dashboardKeys.list(),
      dashboardKeys.revisions("d1"),
      dashboardKeys.latest("d1"),
      answerKeys.savedOnDashboard("d1"),
    ]
    for (const key of keys) queryClient.setQueryData(key, 1)

    const settled = renderHook(
      ({ active }: { active: boolean }) =>
        useSettledRefresh({ active, status: "succeeded", dashboardId: "d1" }),
      {
        initialProps: { active: true },
        wrapper: ({ children }: { children: ReactNode }) => (
          <QueryClientProvider client={queryClient}>
            {children}
          </QueryClientProvider>
        ),
      }
    )
    expect(
      keys.map((key) => queryClient.getQueryState(key)?.isInvalidated)
    ).toEqual([false, false, false, false, false])
    settled.rerender({ active: false })
    expect(
      keys.map((key) => queryClient.getQueryState(key)?.isInvalidated)
    ).toEqual([true, true, true, true, true])
    rerender()
  })
})

describe("moving a run's page", () => {
  function Mover({ decision }: { decision: RunPageMove }) {
    useRunPageMove(decision)
    return <p>page</p>
  }

  it.each<[RunPageMove, string]>([
    [{ move: "stay" }, "/c/r1"],
    [{ move: "replace", to: { kind: "chat", requestId: "r2" } }, "/c/r2"],
    [{ move: "replace", to: { kind: "build", requestId: "r2" } }, "/b/r2"],
  ])("follows %j", async (decision, path) => {
    fakeApi({})
    const { router } = await renderSignedIn(<Mover decision={decision} />, {
      url: "/c/r1",
    })
    await waitFor(() => expect(router.state.location.pathname).toBe(path))
  })

  it("refreshes the chat before opening the dashboard with it", async () => {
    const api = fakeApi({
      "GET /chats/c1": fixture(componentSchemas.ChatDetail, {
        chat: { id: "c1" },
      }),
    })
    const { router } = await renderSignedIn(
      <Mover
        decision={{
          move: "replace",
          to: { kind: "dashboard", dashboardId: "d1", chatId: "c1" },
        }}
      />,
      { url: "/c/r1" }
    )
    await waitFor(() => expect(router.state.location.pathname).toBe("/d/d1"))
    expect(router.state.location.search).toEqual({ tab: "chat", chat: "c1" })
    expect(api.sent("GET", "/chats/c1")).toHaveLength(1)
  })
})

describe("build placeholders", () => {
  it("shows where the first panel will appear, and when nothing was saved", async () => {
    fakeApi({})
    await renderSignedIn(
      <>
        <BuildWaiting />
        <NothingSaved />
      </>
    )
    expect(
      screen.getByText("The first panel appears here when the agent saves it.")
    ).toBeVisible()
    expect(screen.getByText("Nothing was saved.")).toBeVisible()
    expect(
      screen.getByRole("link", { name: "Back to Observe" })
    ).toHaveAttribute("href", "/ask")
  })
})

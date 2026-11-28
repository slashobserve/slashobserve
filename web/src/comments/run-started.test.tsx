import { fireEvent, screen, waitFor } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import type { ObserveRequest } from "@/observe/queries"
import { completing } from "@/test/api-fixtures"
import { renderWithProviders } from "@/test/render"

import { RunStarted } from "./run-started"

const runId = "6f1e2d3c-4b5a-4968-8776-655443322110"

function renderLine(props: Parameters<typeof RunStarted>[0]) {
  return renderWithProviders(<RunStarted {...props} />, {
    route: { path: "/", url: "/" },
  })
}

function stubRequest(request: Partial<ObserveRequest>) {
  vi.stubGlobal(
    "fetch",
    completing(
      vi.fn(() =>
        Promise.resolve(
          new Response(JSON.stringify({ request }), {
            status: 200,
            headers: { "Content-Type": "application/json" },
          })
        )
      )
    )
  )
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("RunStarted", () => {
  it("says the Observe Agent is working and links to the run", async () => {
    stubRequest({ id: runId, status: "running" })
    renderLine({
      run: { id: runId, status: "queued", assigned_kind: "builtin" },
      refusal: null,
      agentName: "Observe Agent",
    })
    expect(await screen.findByRole("status")).toHaveTextContent(
      "Observe Agent is working on it"
    )
    expect(screen.getByRole("link", { name: "View the run" })).toHaveAttribute(
      "href",
      `/c/${runId}`
    )
  })

  it.each([
    ["succeeded", "Observe Agent finished"],
    ["failed", "Observe Agent could not finish"],
  ] as const)(
    "follows the run to %s and keeps the link to it",
    async (status, text) => {
      stubRequest({ id: runId, status })
      renderLine({
        run: { id: runId, status: "queued", assigned_kind: "builtin" },
        refusal: null,
        agentName: "Observe Agent",
      })
      await waitFor(() =>
        expect(screen.getByRole("status")).toHaveTextContent(text)
      )
      expect(
        screen.getByRole("link", { name: "View the run" })
      ).toHaveAttribute("href", `/c/${runId}`)
    }
  )

  it("offers Stop while the run can be canceled and cancels it", async () => {
    const fetchMock = vi.fn((input: Request | string | URL) => {
      const request = input instanceof Request ? input : new Request(input)
      const canceled = request.method === "POST"
      return Promise.resolve(
        new Response(
          JSON.stringify({
            request: {
              id: runId,
              status: canceled ? "failed" : "running",
              state: canceled ? "canceled" : "running",
              can_cancel: !canceled,
            },
          }),
          { status: 200, headers: { "Content-Type": "application/json" } }
        )
      )
    })
    vi.stubGlobal("fetch", completing(fetchMock))
    renderLine({
      run: { id: runId, status: "queued", assigned_kind: "builtin" },
      refusal: null,
      agentName: "Observe Agent",
    })
    fireEvent.click(await screen.findByRole("button", { name: "Stop" }))
    await waitFor(() =>
      expect(screen.getByRole("status")).toHaveTextContent("Stopped")
    )
    expect(screen.queryByRole("button", { name: "Stop" })).toBeNull()
    expect(
      fetchMock.mock.calls.some(
        ([input]) =>
          input instanceof Request &&
          input.method === "POST" &&
          input.url.endsWith(`/observe/${runId}/cancel`)
      )
    ).toBe(true)
  })

  it("shows Stopped for a run that was canceled", async () => {
    stubRequest({
      id: runId,
      status: "failed",
      state: "canceled",
      can_cancel: false,
    })
    renderLine({
      run: { id: runId, status: "queued", assigned_kind: "builtin" },
      refusal: null,
      agentName: "Observe Agent",
    })
    await waitFor(() =>
      expect(screen.getByRole("status")).toHaveTextContent("Stopped")
    )
    expect(screen.queryByRole("button")).toBeNull()
    expect(screen.getByRole("link", { name: "View the run" })).toHaveAttribute(
      "href",
      `/c/${runId}`
    )
  })

  it("offers no Stop for a run that cannot be canceled", async () => {
    stubRequest({ id: runId, status: "succeeded", can_cancel: false })
    renderLine({
      run: { id: runId, status: "queued", assigned_kind: "builtin" },
      refusal: null,
      agentName: "Observe Agent",
    })
    await waitFor(() =>
      expect(screen.getByRole("status")).toHaveTextContent("finished")
    )
    expect(screen.queryByRole("button")).toBeNull()
  })

  it.each(["grant", "service_account"] as const)(
    "names a %s agent and offers no link",
    async (assigned_kind) => {
      renderLine({
        run: { id: runId, status: "queued", assigned_kind },
        refusal: null,
        agentName: "Claude Code",
      })
      expect(await screen.findByRole("status")).toHaveTextContent(
        "Claude Code was asked"
      )
      expect(screen.queryByRole("link")).toBeNull()
    }
  )

  it("shows the server's refusal as a sentence", async () => {
    renderLine({
      run: null,
      refusal: {
        code: "too_many_runs",
        message: "this dashboard already has 5 runs waiting",
      },
      agentName: "Observe Agent",
    })
    expect(await screen.findByRole("status")).toHaveTextContent(
      "This dashboard already has 5 runs waiting."
    )
    expect(screen.queryByRole("link")).toBeNull()
  })

  it("renders nothing when no run started and none was refused", () => {
    const { container } = renderLine({
      run: null,
      refusal: null,
      agentName: "",
    })
    expect(container.textContent).toBe("")
  })
})

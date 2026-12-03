import { Suspense } from "react"
import { screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { completing } from "@/test/api-fixtures"
import { renderWithProviders } from "@/test/render"

import { PublicRcaPage } from "./public-rca-page"
import { packRows } from "@/observations/block-rows"
import type { RcaBlock } from "./queries"

const token = `pub_${"a".repeat(43)}`
const snapshotId = "5c1f2d9e-0b53-4c43-9d3a-0e6b8f4c7a21"
const leakedQuery = "sum(rate(http_requests_total[5m]))"

const from = new Date(2026, 10, 6, 10, 0).toISOString()
const to = new Date(2026, 10, 6, 11, 30).toISOString()

const view = {
  revision: 2,
  title: "Checkout outage",
  summary: "A bad deploy doubled the error rate.",
  observation_state: "resolved",
  from,
  to,
  published_by: "Priya",
  created_at: to,
  superseded_by: null as number | null,
  blocks: [
    {
      kind: "text",
      markdown: "## Cause\n\nThe **new build** timed out.",
      width: "full",
    },
    {
      kind: "snapshot",
      snapshot_id: snapshotId,
      title: "Error rate",
      panel: { type: "timeseries", query: leakedQuery },
      width: "full",
    },
  ],
}

const frames = {
  frames: [],
  meta: {
    kind: "range",
    from,
    to,
    step_ms: 60000,
    queries: [],
    cached: false,
    executed_at: to,
  },
}

function json(body: unknown): Response {
  return new Response(JSON.stringify(body), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  })
}

function mockServer(
  newest: number | null = null,
  height?: number,
  added: readonly object[] = []
) {
  const paths: string[] = []
  vi.stubGlobal(
    "fetch",
    completing(
      vi.fn((request: Request) => {
        const path = new URL(request.url).pathname
        paths.push(path)
        if (path === `/api/v1/public/${token}/rca`) {
          const blocks =
            height === undefined
              ? view.blocks
              : view.blocks.map((block) =>
                  block.kind === "snapshot" ? { ...block, height } : block
                )
          return Promise.resolve(
            json({
              ...view,
              blocks: [...blocks, ...added],
              superseded_by: newest,
            })
          )
        }
        if (path === `/api/v1/public/${token}/rca/snapshots/${snapshotId}`) {
          return Promise.resolve(json(frames))
        }
        return Promise.resolve(new Response(null, { status: 401 }))
      })
    )
  )
  return paths
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("PublicRcaPage", () => {
  it("shows the frozen revision, its text and one panel, and asks only the public routes", async () => {
    const paths = mockServer()
    const { container } = renderWithProviders(
      <Suspense fallback={null}>
        <PublicRcaPage token={token} />
      </Suspense>
    )

    expect(
      await screen.findByRole("heading", { name: "Checkout outage", level: 1 })
    ).toBeTruthy()
    expect(screen.getByText(/^Revision 2, published by Priya, /)).toBeTruthy()
    expect(screen.getByText("Resolved")).toBeTruthy()
    expect(
      screen.getByText("A bad deploy doubled the error rate.")
    ).toBeTruthy()
    expect(screen.getByRole("heading", { name: "Cause" })).toBeTruthy()
    expect(screen.getByText("new build").tagName).toBe("STRONG")
    expect(
      await screen.findByText(
        /^Frozen, 2026-11-06 10:00 to 2026-11-06 11:30 \S+$/
      )
    ).toBeTruthy()
    expect(await screen.findByText("Error rate")).toBeTruthy()
    expect(await screen.findByText("No data")).toBeTruthy()
    expect(container.innerHTML).not.toContain("http_requests_total")
    expect(paths.length).toBeGreaterThan(0)
    for (const path of paths) {
      expect(path.startsWith("/api/v1/public/")).toBe(true)
    }
  })
})

describe("PublicRcaPage panel heights", () => {
  it("draws a panel at the height it was published with and at the default for its width without one", async () => {
    mockServer(null, 600)
    const set = renderWithProviders(
      <Suspense fallback={null}>
        <PublicRcaPage token={token} />
      </Suspense>
    )
    await set.findByText("Error rate")
    expect(
      set.container.querySelector('[style*="height: 600px"]')
    ).not.toBeNull()
    set.unmount()

    mockServer()
    const unset = renderWithProviders(
      <Suspense fallback={null}>
        <PublicRcaPage token={token} />
      </Suspense>
    )
    await unset.findByText("Error rate")
    expect(
      unset.container.querySelector('[style*="height: 280px"]')
    ).not.toBeNull()
  })
})

describe("PublicRcaPage superseded revisions", () => {
  it("shows an image in text an agent wrote as a link and loads a person's", async () => {
    mockServer(null, undefined, [
      {
        kind: "text",
        markdown: "![agent chart](https://charts.example.com/a.png)",
        agent_text: true,
        width: "full",
      },
      {
        kind: "text",
        markdown: "![person chart](https://charts.example.com/p.png)",
        width: "full",
      },
    ])
    const { container } = renderWithProviders(
      <Suspense fallback={null}>
        <PublicRcaPage token={token} />
      </Suspense>
    )
    expect(
      await screen.findByRole("link", { name: "agent chart" })
    ).toHaveAttribute("href", "https://charts.example.com/a.png")
    const images = [...container.querySelectorAll("img")]
    expect(images.map((image) => image.getAttribute("alt"))).toEqual([
      "person chart",
    ])
  })

  it("tells a reader of an old link that a newer revision exists", async () => {
    mockServer(3)
    renderWithProviders(
      <Suspense fallback={null}>
        <PublicRcaPage token={token} />
      </Suspense>
    )
    expect(
      await screen.findByText(
        /Revision 3 is newer, so this one may be out of date/
      )
    ).toBeTruthy()
  })

  it("says nothing on the newest revision", async () => {
    mockServer()
    renderWithProviders(
      <Suspense fallback={null}>
        <PublicRcaPage token={token} />
      </Suspense>
    )
    await screen.findByRole("heading", { name: "Checkout outage", level: 1 })
    expect(screen.queryByText(/is newer/)).toBeNull()
  })
})

describe("packRows on an RCA", () => {
  function block(
    kind: "text" | "snapshot",
    width: RcaBlock["width"]
  ): RcaBlock {
    return kind === "text"
      ? { kind, markdown: "text", width }
      : { kind, snapshot_id: snapshotId, title: "Panel", panel: {}, width }
  }

  it("pairs consecutive half blocks and leaves a lone half block on its own", () => {
    const rows = packRows([
      block("text", "full"),
      block("snapshot", "half"),
      block("snapshot", "half"),
      block("snapshot", "half"),
      block("text", "full"),
    ])
    expect(rows.map((row) => row.length)).toEqual([1, 2, 1, 1])
  })

  it("packs a third beside two thirds", () => {
    const rows = packRows([
      block("snapshot", "third"),
      block("snapshot", "two_thirds"),
      block("text", "full"),
    ])
    expect(rows.map((row) => row.length)).toEqual([2, 1])
  })
})

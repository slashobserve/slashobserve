import type { ReactNode } from "react"
import { screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { evidencePanels } from "@/findings/queries"
import { fixture } from "@/test/api-fixtures"
import { renderWithProviders } from "@/test/render"

import { Claims, EvidenceFigure } from "./claims"
import { evidenceItems } from "./claims-model"
import { EvidenceRailContext, RunEvidenceContext } from "./evidence-context"
import { useRailStore } from "./rail-store"

const finding = fixture(componentSchemas.Finding, {
  id: "f1",
  agent_request_id: "r1",
  from: "2026-12-02T14:49:00Z",
  to: "2026-12-02T15:49:00Z",
  evidence: [
    {
      id: "evidence-1",
      type: "timeseries",
      title: "Checkout 5xx per minute",
      datasource: "prom",
      gridPos: { x: 0, y: 0, w: 12, h: 8 },
      queries: [{ query: "sum(rate(http_server_requests_total[1m]))" }],
    },
  ],
  claims: [
    {
      text: "Checkout 5xx rose from 11/min to 37/min at 20:41.",
      figures: [],
      evidence: ["evidence-1"],
      inferred: false,
    },
  ],
})

const items = evidenceItems(finding)
const run = { requestId: "r1", finding, panels: evidencePanels(finding) }

function inBench(ui: ReactNode, docked: boolean) {
  const pick = vi.fn()
  const result = renderWithProviders(
    <EvidenceRailContext value={{ routed: docked, pick }}>
      <RunEvidenceContext value={run}>{ui}</RunEvidenceContext>
    </EvidenceRailContext>,
    { route: { path: "/", url: "/" } }
  )
  return { ...result, pick }
}

afterEach(() => useRailStore.setState({ picked: null, closed: false }))

describe("evidence chips", () => {
  it("unfold the evidence in place when the rail is not docked", async () => {
    const onPick = vi.fn()
    const { user, pick } = inBench(
      <Claims
        claims={finding.claims ?? []}
        items={items}
        selected={null}
        onPick={onPick}
      />,
      false
    )
    await user.click(
      await screen.findByRole("button", { name: /^Evidence E1/ })
    )
    expect(onPick).toHaveBeenCalledWith("evidence-1")
    expect(pick).not.toHaveBeenCalled()
  })

  it("highlight their evidence in the docked rail", async () => {
    const onPick = vi.fn()
    const { user, pick } = inBench(
      <Claims
        claims={finding.claims ?? []}
        items={items}
        selected={null}
        onPick={onPick}
      />,
      true
    )
    const chip = await screen.findByRole("button", { name: /^Evidence E1/ })
    await user.click(chip)
    expect(pick).toHaveBeenCalledWith("r1", "evidence-1")
    expect(onPick).not.toHaveBeenCalled()
  })

  it("tint the claim the person picked while its evidence is focused", async () => {
    const { user } = inBench(
      <Claims
        claims={finding.claims ?? []}
        items={items}
        selected={null}
        onPick={vi.fn()}
      />,
      true
    )
    const chip = await screen.findByRole("button", { name: /^Evidence E1/ })
    const row = chip.closest("li")
    expect(row).not.toHaveAttribute("aria-current")
    await user.click(chip)
    useRailStore.setState({ picked: { runId: "r1", evidenceId: "evidence-1" } })
    await vi.waitFor(() => {
      expect(row).toHaveAttribute("aria-current", "true")
    })
    useRailStore.setState({ picked: { runId: "r1", evidenceId: "evidence-9" } })
    await vi.waitFor(() => {
      expect(row).not.toHaveAttribute("aria-current")
    })
  })

  it("show the rail's pick as pressed", async () => {
    useRailStore.setState({ picked: { runId: "r1", evidenceId: "evidence-1" } })
    inBench(
      <Claims
        claims={finding.claims ?? []}
        items={items}
        selected={null}
        onPick={vi.fn()}
      />,
      true
    )
    expect(
      await screen.findByRole("button", { name: /^Evidence E1/ })
    ).toHaveAttribute("aria-pressed", "true")
  })
})

describe("EvidenceFigure", () => {
  const item = items[0]
  if (item === undefined) throw new Error("no evidence item")

  it("draws the chart with its actions inline", async () => {
    inBench(
      <EvidenceFigure item={item} requestId="r1" selected={false}>
        <p>chart</p>
      </EvidenceFigure>,
      false
    )
    expect(await screen.findByText("chart")).toBeInTheDocument()
    expect(
      screen.getByRole("button", {
        name: "Evidence actions: E1 Checkout 5xx per minute",
      })
    ).toBeInTheDocument()
  })
})

import { screen } from "@testing-library/react"
import { beforeAll, describe, expect, it, vi } from "vitest"

import {
  EvidenceRailContext,
  RunEvidenceContext,
} from "@/bench/evidence-context"
import { DropdownMenuItem } from "@/components/ui/dropdown-menu"
import { must } from "@/test/must"
import { renderWithProviders } from "@/test/render"

import { FindingCard } from "./finding-card"
import { evidencePanels, type Finding } from "./queries"

vi.mock("./evidence-panel", () => ({
  EvidencePanel: ({ panel }: { panel: { title: string } }) => (
    <article aria-label={panel.title} />
  ),
}))

vi.mock("@/bench/lead-chart", () => ({
  LeadChart: ({ item }: { item: { title: string } }) => (
    <figure aria-label={`Lead chart: ${item.title}`} />
  ),
}))

const text = "The error rate **doubled** at 10:02."

function finding(): Finding {
  return {
    id: "f1",
    observation_id: "f1",
    agent_request_id: "r1",
    dashboard_id: null,
    folder_id: null,
    ask_on: null,
    title: "Checkout errors rose after the deploy",
    markdown: text,
    evidence: [
      { id: "evidence-1", type: "timeseries", title: "Error rate" },
      { id: "evidence-2", type: "timeseries", title: "Latency" },
    ],
    from: "2026-11-06T10:00:00Z",
    to: "2026-11-06T11:00:00Z",
    as_of: null,
    annotation_id: null,
    created_by: { kind: "user", id: "u1", name: "Ada" },
    actor: {
      kind: "user",
      id: "u1",
      name: "Ada",
      origin: "web",
      client: null,
      run_id: "r1",
      label: "Observe Agent for Ada",
    },
    created_at: "2026-11-06T11:05:00Z",
    url: "",
    suggested_change: null,
    observe_worthy: false,
    restricted: false,
  }
}

function investigated(): Finding {
  return {
    ...finding(),
    observation_id: null,
    root_cause: {
      component: "checkout",
      kind: "deploy",
      summary: "Deploy 2.14.0 broke the payment client.",
    },
    causes: [
      {
        component: { kind: "service", name: "checkout", namespace: null },
        kind: "deploy",
        mechanism: "Its retries exhausted the connection pool.",
        trigger: { kind: "deploy", key: "2.14.0", value: null },
        onset: "2026-11-06T10:02:00Z",
        affected: [],
        relation: "independent",
        knock_on_of: null,
        evidence: {
          panels: ["evidence-1"],
          facts: [],
          trace_ids: [],
          queries: [],
        },
        estimate: null,
        confidence: null,
        band: null,
        stated: true,
      },
    ],
    strength: 3,
    hypotheses: [
      {
        text: "The deploy",
        status: "confirmed",
        evidence: ["evidence-1"],
        detail: "Timing matches within 20 s.",
      },
      {
        text: "Frontend retries",
        status: "ruled_out",
        evidence: ["evidence-2"],
        detail: null,
      },
    ],
    not_checked: [
      {
        name: "logs",
        datasource: "loki-uid",
        datasource_name: "loki",
        reason: "unreachable",
        note: null,
      },
    ],
    next_steps: ["Roll back 2.14.0."],
  }
}

function renderCard(variant?: "card" | "page", showOpenLink = false) {
  return renderWithProviders(
    <FindingCard
      finding={{ ...finding(), observation_id: "o9" }}
      showOpenLink={showOpenLink}
      variant={variant}
    />,
    { route: { path: "/", url: "/" } }
  )
}

async function frameOf() {
  const range = await screen.findByText(/^Evidence from/)
  return { range, frame: range.parentElement }
}

describe("FindingCard", () => {
  beforeAll(() => import("./finding-markdown"))

  it("draws the bordered card with its lead chart by default", async () => {
    renderCard()
    const { frame } = await frameOf()
    expect(frame).toHaveClass("rounded-card", "border")
    expect(await screen.findByText("doubled")).toBeInTheDocument()
    expect(
      screen.getByRole("figure", { name: "Lead chart: Error rate" })
    ).toBeInTheDocument()
  })

  it("reads as a page with a 15px measured text and no border", async () => {
    renderCard("page")
    const { frame } = await frameOf()
    expect(frame).not.toHaveClass("border")
    expect(frame).not.toHaveClass("rounded-card")
    const body = (await screen.findByText("doubled")).closest(
      '[class~="text-[15px]"]'
    )
    expect(body).toHaveClass("max-w-[680px]")
    expect(body?.querySelector('[class*="text-"]')).toBeNull()
  })

  it("unfolds the other evidence under the lead chart", async () => {
    const { user } = renderCard()
    expect(screen.queryByRole("article", { name: "Latency" })).toBeNull()
    await user.click(
      await screen.findByRole("button", { name: /2 evidence panels/ })
    )
    expect(screen.getByRole("article", { name: "Latency" })).toBeVisible()
    expect(screen.queryByRole("article", { name: "Error rate" })).toBeNull()
  })

  it("leaves the other evidence to the run's docked rail", async () => {
    const answer = finding()
    renderWithProviders(
      <EvidenceRailContext value={{ docked: true, pick: vi.fn() }}>
        <RunEvidenceContext
          value={{
            requestId: "r1",
            finding: answer,
            panels: evidencePanels(answer),
          }}
        >
          <FindingCard finding={answer} showOpenLink={false} />
        </RunEvidenceContext>
      </EvidenceRailContext>,
      { route: { path: "/", url: "/" } }
    )
    expect(await screen.findByText("doubled")).toBeInTheDocument()
    expect(
      screen.getByRole("figure", { name: "Lead chart: Error rate" })
    ).toBeInTheDocument()
    expect(screen.queryByRole("button", { name: /evidence panels/ })).toBeNull()
    expect(screen.queryByText(/^Evidence from/)).toBeNull()
  })

  it("links to the finding's observation, not to the finding", async () => {
    renderCard("card", true)
    const link = await screen.findByRole("link", { name: "Open observation" })
    expect(link).toHaveAttribute("href", "/o/o9")
  })

  it("names the evidence range on the page", async () => {
    renderCard("page")
    const { range } = await frameOf()
    expect(range.textContent).toMatch(/^Evidence from .+\.$/)
  })

  it("puts extra answer actions in its menu with Copy answer", async () => {
    const { user } = renderWithProviders(
      <FindingCard
        finding={finding()}
        showOpenLink={false}
        actions={<DropdownMenuItem>Ask again</DropdownMenuItem>}
      />,
      { route: { path: "/", url: "/" } }
    )
    await user.click(
      await screen.findByRole("button", { name: "Finding actions" })
    )
    expect(
      await screen.findByRole("menuitem", { name: "Ask again" })
    ).toBeInTheDocument()
    expect(
      screen.getByRole("menuitem", { name: "Copy answer" })
    ).toBeInTheDocument()
  })
})

describe("FindingCard table", () => {
  it("lays an investigation out as cause, strength, ruled out, not checked and next step", async () => {
    renderWithProviders(
      <FindingCard finding={investigated()} showOpenLink={false} canSave />,
      { route: { path: "/", url: "/" } }
    )
    await screen.findByRole("button", { name: "Create observation" })
    const table = must(
      document.querySelector<HTMLElement>('dl[aria-label="Finding"]') ??
        undefined
    )
    expect(
      [...table.querySelectorAll("dt")].map((term) => term.textContent)
    ).toEqual(["Cause", "Strength", "Ruled out", "Not checked", "Next step"])
    expect(table).toHaveTextContent(
      "Deploy 2.14.0 broke the payment client. Its retries exhausted the connection pool."
    )
    expect(table).toHaveTextContent("Confirmed by 3 reads")
    expect(table).toHaveTextContent("Timing matches within 20 s.")
    expect(table).toHaveTextContent("Frontend retries")
    expect(table).toHaveTextContent("logs (unreachable)")
    expect(table).toHaveTextContent("Roll back 2.14.0.")
    expect(
      screen.getByRole("button", { name: /^Evidence E2/ })
    ).toBeInTheDocument()
    expect(
      screen.getByText(
        "The observation starts with the cause, E1 and the ledger."
      )
    ).toBeInTheDocument()
  })

  it("leaves Share into a thread out until it is switched on", async () => {
    renderWithProviders(
      <FindingCard finding={investigated()} showOpenLink={false} canSave />,
      { route: { path: "/", url: "/" } }
    )
    await screen.findByRole("button", { name: "Create observation" })
    expect(
      screen.queryByRole("button", { name: "Share into a thread" })
    ).toBeNull()
  })

  it("offers Share into a thread when it is switched on", async () => {
    const onShare = vi.fn()
    const { user } = renderWithProviders(
      <FindingCard
        finding={investigated()}
        showOpenLink={false}
        canSave
        onShareIntoThread={onShare}
      />,
      { route: { path: "/", url: "/" } }
    )
    await user.click(
      await screen.findByRole("button", { name: "Share into a thread" })
    )
    expect(onShare).toHaveBeenCalled()
  })
})

describe("FindingCard copy", () => {
  it("copies the answer text", async () => {
    const { user } = renderCard()
    const writeText = vi.spyOn(navigator.clipboard, "writeText")
    await user.click(
      await screen.findByRole("button", { name: "Finding actions" })
    )
    await user.click(
      await screen.findByRole("menuitem", { name: "Copy answer" })
    )
    expect(writeText).toHaveBeenCalledWith(text)
  })
})

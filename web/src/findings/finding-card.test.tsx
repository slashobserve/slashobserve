import { screen } from "@testing-library/react"
import { beforeAll, describe, expect, it, vi } from "vitest"

import {
  EvidenceRailContext,
  RunEvidenceContext,
} from "@/bench/evidence-context"
import { renderWithProviders } from "@/test/render"

import { FindingCard } from "./finding-card"
import { evidencePanels, type Finding } from "./queries"

vi.mock("./evidence-panel", () => ({
  EvidencePanel: ({ panel }: { panel: { title: string } }) => (
    <article aria-label={panel.title} />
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
    evidence: [{ id: "evidence-1", type: "timeseries", title: "Error rate" }],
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
  const range = await screen.findByText(/^(Found|Evidence from)/)
  return { range, frame: range.parentElement }
}

describe("FindingCard", () => {
  beforeAll(() => import("./finding-markdown"))

  it("draws the bordered card by default", async () => {
    renderCard()
    const { frame, range } = await frameOf()
    expect(frame).toHaveClass("rounded-card", "border")
    expect(range).toHaveTextContent(/^Found/)
    expect(await screen.findByText("doubled")).toBeInTheDocument()
    expect(screen.getByRole("article", { name: "Error rate" })).toBeVisible()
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
    expect(screen.getByRole("article", { name: "Error rate" })).toBeVisible()
  })

  it("draws no chart of its own while the run's evidence rail is docked", async () => {
    const answer = finding()
    const pick = vi.fn()
    const { user } = renderWithProviders(
      <EvidenceRailContext value={{ docked: true, pick }}>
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
    expect(screen.queryByRole("article", { name: "Error rate" })).toBeNull()
    await user.click(
      screen.getByRole("button", {
        name: "Show the evidence in the rail",
      })
    )
    expect(pick).toHaveBeenCalledWith("r1", "evidence-1")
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

  it("puts extra answer actions in the same row as Copy answer", async () => {
    renderWithProviders(
      <FindingCard
        finding={finding()}
        showOpenLink={false}
        actions={<button type="button">Ask again</button>}
      />,
      { route: { path: "/", url: "/" } }
    )
    const copy = await screen.findByRole("button", { name: "Copy answer" })
    expect(copy.parentElement).toContainElement(
      screen.getByRole("button", { name: "Ask again" })
    )
  })
})

describe("FindingCard copy", () => {
  it("copies the answer text", async () => {
    const { user } = renderCard()
    const writeText = vi.spyOn(navigator.clipboard, "writeText")
    await user.click(await screen.findByRole("button", { name: "Copy answer" }))
    expect(writeText).toHaveBeenCalledWith(text)
  })
})

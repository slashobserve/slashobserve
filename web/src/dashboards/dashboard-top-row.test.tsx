import { screen } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { renderWithProviders } from "@/test/render"
import { fakeApi } from "@/test/signed-in"

import { DashboardTopRow } from "./dashboard-top-row"

function screenWidth(width: number) {
  const real = window.matchMedia.bind(window)
  vi.spyOn(window, "matchMedia").mockImplementation((query) => {
    const max = /max-width:\s*(\d+)px/.exec(query)
    return Object.defineProperty(real(query), "matches", {
      value: max === null ? false : width <= Number(max[1]),
    })
  })
}

function renderRow() {
  fakeApi({})
  return renderWithProviders(
    <DashboardTopRow
      title="Checkout service"
      madeBy={null}
      versionControl={null}
      controls={[]}
      actions={[]}
    />,
    { route: { path: "/", url: "/" } }
  )
}

describe("the dashboard top row", () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it("shows the title on a wide screen", async () => {
    screenWidth(1440)
    renderRow()
    const heading = await screen.findByRole("heading", {
      name: "Checkout service",
    })
    expect(heading).not.toHaveClass("sr-only")
  })

  it("keeps the title for screen readers only on a phone, where the phone bar shows it", async () => {
    screenWidth(390)
    renderRow()
    const heading = await screen.findByRole("heading", {
      name: "Checkout service",
    })
    expect(heading).toHaveClass("sr-only")
  })
})

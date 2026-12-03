import { screen } from "@testing-library/react"
import { describe, expect, it, vi } from "vitest"

import { renderWithProviders } from "@/test/render"

import { BenchSetup } from "./bench-setup"

const session = vi.hoisted(() => ({ role: "viewer" }))
vi.mock("@tanstack/react-router", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@tanstack/react-router")>()),
  useRouteContext: () => ({ principal: { id: "u1", role: session.role } }),
}))

function renderSetup(role: string, besideScopeBar?: boolean) {
  session.role = role
  renderWithProviders(
    besideScopeBar === undefined ? (
      <BenchSetup />
    ) : (
      <BenchSetup besideScopeBar={besideScopeBar} />
    ),
    { route: { path: "/", url: "/" } }
  )
}

describe("BenchSetup", () => {
  it("offers an Admin every way in", async () => {
    renderSetup("admin")
    expect(
      await screen.findByRole("link", { name: "Add a datasource" })
    ).toHaveAttribute("href", "/datasources")
    expect(screen.getByRole("link", { name: "Import" })).toHaveAttribute(
      "href",
      "/import"
    )
    expect(
      screen.getByRole("link", { name: "Connect an agent" })
    ).toHaveAttribute("href", "/agents?connect=1")
  })

  it("tells a Viewer to ask an Admin and offers no import", async () => {
    renderSetup("viewer")
    expect(
      await screen.findByText(/Only an Admin can add one/)
    ).toBeInTheDocument()
    expect(screen.queryByRole("link", { name: "Add a datasource" })).toBeNull()
    expect(screen.queryByRole("link", { name: "Import" })).toBeNull()
    expect(
      screen.getByRole("link", { name: "Connect an agent" })
    ).toBeInTheDocument()
  })

  it("points at the scope bar only where there is one", async () => {
    renderSetup("editor")
    expect(
      await screen.findByText(
        "The agent answers only from your datasources. Connect one and the scope bar fills in."
      )
    ).toBeVisible()
    expect(screen.getByText("make demo")).toBeVisible()
    expect(screen.queryByRole("link", { name: /demo/ })).toBeNull()
  })

  it("asks Home to connect one to start asking", async () => {
    renderSetup("editor", false)
    expect(
      await screen.findByText(
        "The agent answers only from your datasources. Connect one to start asking."
      )
    ).toBeVisible()
  })
})

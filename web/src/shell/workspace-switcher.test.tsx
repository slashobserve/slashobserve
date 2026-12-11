import { screen, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { ada, renderApp, type Routes } from "@/test/web-app"

function screenWidth(width: number) {
  const real = window.matchMedia.bind(window)
  vi.spyOn(window, "matchMedia").mockImplementation((query) => {
    const max = /max-width:\s*(\d+)px/.exec(query)
    return Object.defineProperty(real(query), "matches", {
      value: max === null ? false : width <= Number(max[1]),
    })
  })
}

function workspace(
  slug: string,
  name: string,
  role: "admin" | "editor" | "viewer",
  state: "active" | "suspended" = "active"
) {
  return { slug, name, role, state, url: `http://localhost/w/${slug}/` }
}

const multi: Routes = {
  "GET /instance": { workspace_mode: "multi" },
  "GET /me/workspaces": {
    workspaces: [
      workspace("payments", "Payments", "admin"),
      workspace("search", "Search", "viewer"),
      workspace("support", "Support", "editor", "suspended"),
    ],
    ask: [],
  },
}

async function inPayments(
  options: { installAdmin?: boolean; url?: string } = {}
) {
  history.replaceState(null, "", `/w/payments${options.url ?? "/agents"}`)
  vi.resetModules()
  const app = await import("@/test/web-app")
  return app.renderApp(options.url ?? "/agents", {
    base: "/w/payments",
    principal: { ...app.ada, install_admin: options.installAdmin ?? false },
    routes: multi,
  })
}

async function mainNav() {
  const nav = await screen.findByRole("navigation", { name: "Main" })
  await within(nav).findByRole("link", { name: "Home" })
  return nav
}

afterEach(() => {
  history.replaceState(null, "", "/")
  vi.unstubAllGlobals()
  vi.restoreAllMocks()
  localStorage.clear()
})

describe("the workspace in a single-workspace server", () => {
  it("names the workspace with a greyed chevron and nothing to open", async () => {
    screenWidth(1400)
    renderApp("/agents", {
      principal: { ...ada, install_admin: true },
      routes: {
        "GET /instance": { workspace_mode: "single" },
        "GET /me/workspaces": {
          workspaces: [workspace("default", "Acme", "admin")],
          ask: [],
        },
      },
    })
    const nav = await mainNav()
    const name = await within(nav).findByText("Acme")
    expect(name).toBeVisible()
    expect(name.parentElement?.querySelector("svg.opacity-40")).not.toBeNull()
    expect(
      within(nav).queryByRole("button", { name: /^Workspace/ })
    ).not.toBeInTheDocument()
  })
})

describe("the workspace switcher", () => {
  it("lists the person's workspaces with their roles and opens each at its base", async () => {
    screenWidth(1400)
    const { user } = await inPayments({ installAdmin: true })
    const nav = await mainNav()
    await user.click(
      await within(nav).findByRole("button", { name: "Workspace: Payments" })
    )
    const menu = await screen.findByRole("menu", { name: "Workspaces" })
    const rows = within(menu).getAllByRole("menuitem")
    expect(rows.map((row) => row.getAttribute("href"))).toEqual([
      "/w/payments/",
      "/w/search/",
      "/w/support/",
      "/workspaces?from=payments",
    ])
    expect(rows.map((row) => row.textContent)).toEqual([
      "PPaymentsAdmin",
      "SSearchViewer",
      "SSupportEditorSuspended",
      "Manage workspaces",
    ])
    expect(rows[0]).toHaveAttribute("aria-current", "true")
    expect(rows[1]).not.toHaveAttribute("aria-current")
  })

  it("offers Manage workspaces only to an install Admin", async () => {
    screenWidth(1400)
    const { user } = await inPayments()
    const nav = await mainNav()
    await user.click(
      await within(nav).findByRole("button", { name: "Workspace: Payments" })
    )
    const menu = await screen.findByRole("menu", { name: "Workspaces" })
    expect(within(menu).getAllByRole("menuitem")).toHaveLength(3)
    expect(
      within(menu).queryByRole("menuitem", { name: "Manage workspaces" })
    ).not.toBeInTheDocument()
  })

  it("shows the workspace mark in the rail and opens the list beside it", async () => {
    screenWidth(1000)
    const { user } = await inPayments()
    const nav = await mainNav()
    await user.click(
      await within(nav).findByRole("button", { name: "Workspace: Payments" })
    )
    const menu = await screen.findByRole("menu", { name: "Workspaces" })
    expect(
      within(menu).getByRole("menuitem", { name: /Search/ })
    ).toHaveAttribute("href", "/w/search/")
  })

  it("names the workspace under the phone title and starts the menu with the switcher", async () => {
    screenWidth(390)
    const { user } = await inPayments({ url: "/settings" })
    const menuButton = await screen.findByRole("button", { name: "Menu" })
    const bar = within(menuButton.closest("header") ?? document.body)
    expect(await bar.findByText("Payments")).toBeVisible()
    await user.click(menuButton)
    const sheet = await screen.findByRole("dialog", { name: "Menu" })
    const buttons = await within(sheet).findAllByRole("button")
    expect(buttons[0]).toHaveAccessibleName("Workspace: Payments")
  })

  it("names the workspace under the wordmark on the phone Home", async () => {
    screenWidth(390)
    await inPayments({ url: "/" })
    const menuButton = await screen.findByRole("button", { name: "Menu" })
    const bar = within(menuButton.closest("header") ?? document.body)
    expect(bar.getByRole("link", { name: "/observe home" })).toBeVisible()
    expect(await bar.findByText("Payments")).toBeVisible()
  })
})

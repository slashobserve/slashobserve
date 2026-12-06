import { screen, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import type { Routes } from "@/test/web-app"

function workspace(
  slug: string,
  name: string,
  state: "active" | "suspended" = "active"
) {
  return {
    slug,
    name,
    role: "editor" as const,
    state,
    url: `http://localhost/w/${slug}/`,
  }
}

async function openSupport(routes: Routes) {
  history.replaceState(null, "", "/w/support/dashboards")
  vi.resetModules()
  const app = await import("@/test/web-app")
  return app.renderApp("/dashboards", {
    base: "/w/support",
    routes: {
      "GET /me": app.problem(404, "not_found", "Not found"),
      ...routes,
    },
  })
}

afterEach(() => {
  history.replaceState(null, "", "/")
  vi.unstubAllGlobals()
})

describe("a workspace the person cannot open", () => {
  it("says so at the root when the person's only workspace is suspended", async () => {
    const app = await import("@/test/web-app")
    app.renderApp("/", {
      routes: {
        "GET /auth/session": {
          authenticated: true,
          principal: { ...app.ada, role: "" },
        },
        "GET /me/workspaces": {
          workspaces: [workspace("support", "Support", "suspended")],
          ask: [{ name: "Grace", email: "grace@example.com" }],
        },
      },
    })
    expect(
      await screen.findByRole("heading", { name: "Support is suspended" })
    ).toBeVisible()
    expect(
      screen.getByRole("list", { name: "Install Admins who can resume it" })
    ).toHaveTextContent("Grace grace@example.com")
  })

  it("says a suspended workspace is suspended and offers the others", async () => {
    await openSupport({
      "GET /me/workspaces": {
        workspaces: [
          workspace("payments", "Payments"),
          workspace("support", "Support", "suspended"),
          workspace("search", "Search", "suspended"),
        ],
        ask: [],
      },
    })
    expect(
      await screen.findByRole("heading", { name: "Support is suspended" })
    ).toBeVisible()
    expect(screen.getByText(/an install Admin can resume it/)).toBeVisible()
    const others = screen.getByRole("navigation", {
      name: "Your other workspaces",
    })
    expect(
      within(others)
        .getAllByRole("link")
        .map((link) => link.getAttribute("href"))
    ).toEqual(["/w/payments/"])
    expect(screen.queryByRole("button", { name: "Sign out" })).toBeNull()
  })

  it("names install Admins to ask when it was the person's only workspace", async () => {
    await openSupport({
      "GET /me/workspaces": {
        workspaces: [workspace("support", "Support", "suspended")],
        ask: [{ name: "Grace", email: "grace@example.com" }],
      },
    })
    expect(
      await screen.findByRole("heading", { name: "Support is suspended" })
    ).toBeVisible()
    expect(
      screen.getByRole("list", { name: "Install Admins who can resume it" })
    ).toHaveTextContent("Grace grace@example.com")
    expect(screen.getByRole("button", { name: "Sign out" })).toBeVisible()
  })

  it("says Workspace not found when the person has no such workspace", async () => {
    await openSupport({
      "GET /me/workspaces": {
        workspaces: [workspace("payments", "Payments")],
        ask: [],
      },
    })
    expect(
      await screen.findByRole("heading", { name: "Workspace not found" })
    ).toBeVisible()
  })
})

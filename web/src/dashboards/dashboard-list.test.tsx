import { screen, waitFor, within } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import {
  envelopeFixture,
  fakeServer,
  json,
  problem,
  renderRoute,
  session,
  type Sent,
} from "@/test/dashboard-app"

const folders = {
  folders: [
    {
      id: "f1",
      title: "Payments",
      permissions: { create: true, edit: true },
      allowed_actions: ["create_in", "move_into"],
      dashboard_count: 2,
    },
    {
      id: "f2",
      title: "Search",
      permissions: { create: true, edit: true },
      allowed_actions: ["create_in", "move_into"],
      dashboard_count: 1,
    },
  ],
}

function item(id: string, title: string, folder: "f1" | "f2") {
  return {
    id,
    title,
    tags: ["web"],
    latest_version: 2,
    created_at: "2026-11-01T10:00:00Z",
    updated_at: "2026-11-02T10:00:00Z",
    updated_by: { kind: "user", id: "u1", name: "Ada" },
    creator: {
      author: { kind: "user", id: "u1", name: "Ada" },
      via: "direct",
      actor: { kind: "user", id: "u1", name: "Ada", label: "Ada" },
    },
    datasource_uids: ["ch"],
    open_comment_count: 1,
    view_count: 4,
    folder: {
      id: folder,
      title: folder === "f1" ? "Payments" : "Search",
      general: false,
      personal: false,
    },
    permissions: { comment: true, edit: true, manage: false, create: true },
    can_delete: true,
    can_annotate: true,
    managed_by: "workspace",
  }
}

const listed = [
  item("d1", "Checkout", "f1"),
  item("d2", "Refunds", "f1"),
  item("d3", "Query latency", "f2"),
]

function list(
  routes: Parameters<typeof fakeServer>[0] = {},
  url = "/dashboards"
) {
  const server = fakeServer({
    "GET /auth/session": session("editor"),
    "GET /folders": folders,
    "GET /dashboards": (request: Sent) => {
      const params = new URLSearchParams(request.search)
      const q = params.get("q")
      const dashboards =
        q === null ? listed : listed.filter((entry) => entry.title.includes(q))
      return { dashboards, next_cursor: null, total_count: dashboards.length }
    },
    "GET /dashboards/tags": { tags: [{ name: "web", count: 3 }] },
    ...routes,
  })
  return { ...renderRoute(url), server }
}

function lastList(server: ReturnType<typeof fakeServer>) {
  return new URLSearchParams(server.calls("GET", "/dashboards").at(-1)?.search)
}

describe("the dashboard list", () => {
  it("groups dashboards under their folders", async () => {
    list()
    expect(await screen.findByText("Checkout")).toBeInTheDocument()
    expect(screen.getByText("Refunds")).toBeInTheDocument()
    expect(screen.getByText("Query latency")).toBeInTheDocument()
    expect(screen.getAllByText("Payments").length).toBeGreaterThan(0)
    expect(screen.getAllByText("Search").length).toBeGreaterThan(0)
  })

  it("writes a large view count with thousands separators", async () => {
    list({
      "GET /dashboards": {
        dashboards: [{ ...item("d1", "Checkout", "f1"), view_count: 12345678 }],
        next_cursor: null,
        total_count: 1,
      },
    })
    expect(await screen.findByText("12,345,678")).toBeInTheDocument()
  })

  it("filters by the typed title", async () => {
    const { server, user, router } = list()
    await screen.findByText("Checkout")
    await user.type(screen.getByPlaceholderText("Filter by title"), "Ref")
    await waitFor(() => expect(lastList(server).get("q")).toBe("Ref"))
    await waitFor(() => expect(screen.queryByText("Checkout")).toBeNull())
    expect(router.state.location.search).toMatchObject({ q: "Ref" })
  })

  it("offers only the filters the repair queue honours", async () => {
    list(
      {
        "GET /agent": { available: true },
        "GET /repairs": { dashboards: [], next_cursor: null, total_count: 0 },
      },
      "/dashboards?kind=imported"
    )
    expect(
      await screen.findByText(
        "No imported dashboard has failing panels or placeholders."
      )
    ).toBeInTheDocument()
    expect(screen.getByRole("button", { name: /^Folder:/ })).toBeVisible()
    expect(screen.getByRole("button", { name: /^Problem:/ })).toBeVisible()
    expect(screen.queryByPlaceholderText("Filter by title")).toBeNull()
    expect(screen.queryByRole("button", { name: /^Made by:/ })).toBeNull()
    expect(screen.queryByRole("button", { name: /^Datasource:/ })).toBeNull()
    expect(screen.queryByRole("button", { name: /^Tags:/ })).toBeNull()
  })

  it("says no dashboard matches the filters", async () => {
    const { user } = list()
    await screen.findByText("Checkout")
    await user.type(screen.getByPlaceholderText("Filter by title"), "zzz")
    expect(
      await screen.findByText("No dashboards match these filters.")
    ).toBeInTheDocument()
  })

  it.each([
    ["Sort: by folder", "Name", "order", "name"],
    ["Made by: anyone", "Me", "made_by", "me"],
  ])("sends the %s choice %s", async (trigger, choice, key, value) => {
    const { server, user } = list()
    await screen.findByText("Checkout")
    await user.click(
      screen.getByRole("button", {
        name: new RegExp(`^${trigger.split(":")[0]}`),
      })
    )
    await user.click(await screen.findByRole("menuitemradio", { name: choice }))
    await waitFor(() => expect(lastList(server).get(key)).toBe(value))
  })

  it("moves the selected dashboards to another folder", async () => {
    const { server, user } = list({
      "PATCH /dashboards/{id}": (_, [id]) =>
        envelopeFixture(
          {
            specVersion: "0",
            title: "x",
            time: { from: "now-1h", to: "now" },
            panels: [],
          },
          { id }
        ),
    })
    await user.click(
      await screen.findByRole("checkbox", { name: "Select Checkout" })
    )
    await user.click(screen.getByRole("checkbox", { name: "Select Refunds" }))
    const bar = await screen.findByRole("region", {
      name: "Selected dashboards",
    })
    await user.click(within(bar).getByRole("combobox"))
    await user.click(await screen.findByRole("option", { name: "Search" }))
    await user.click(within(bar).getByRole("button", { name: /^Move/ }))
    await waitFor(() =>
      expect(
        server.calls("PATCH", /^\/api\/v1\/dashboards\/d\d$/)
      ).toHaveLength(2)
    )
    expect(server.calls("PATCH", "/dashboards/d1")[0]?.body).toEqual({
      folder_id: "f2",
    })
  })

  it("creates a blank dashboard and opens it", async () => {
    const created = envelopeFixture(
      {
        specVersion: "0",
        title: "Fresh",
        time: { from: "now-1h", to: "now" },
        panels: [],
      },
      { id: "d9", version: 1 }
    )
    const { server, user, router } = list({
      "POST /dashboards": json(created, 201),
    })
    await user.click(
      await screen.findByRole("button", { name: /Create dashboard/ })
    )
    await user.click(
      await screen.findByRole("menuitem", { name: "Blank dashboard" })
    )
    const dialog = await screen.findByRole("dialog", {
      name: "Blank dashboard",
    })
    await user.type(within(dialog).getByLabelText("Title"), "Fresh")
    await user.click(within(dialog).getByRole("button", { name: /^Create/ }))
    await waitFor(() =>
      expect(router.state.location.pathname).toMatch(/^\/d\/d9/)
    )
    expect(server.calls("POST", "/dashboards")[0]?.body).toMatchObject({
      spec: { title: "Fresh" },
    })
  })

  it("opens the Grafana import from the create menu", async () => {
    const { user, router } = list({})
    await user.click(
      await screen.findByRole("button", { name: /Create dashboard/ })
    )
    await user.click(
      await screen.findByRole("menuitem", { name: "Import from Grafana" })
    )
    await waitFor(() => expect(router.state.location.pathname).toBe("/import"))
  })

  it("moves one dashboard from its row menu and says when that fails", async () => {
    let attempts = 0
    const { server, user } = list({
      "PATCH /dashboards/{id}": (_, [id]) =>
        attempts++ === 0
          ? envelopeFixture(
              {
                specVersion: "0",
                title: "Checkout",
                time: { from: "now-1h", to: "now" },
                panels: [],
              },
              { id }
            )
          : problem(403, "forbidden"),
    })
    for (const expected of ["Moved to Search", "Could not move Checkout."]) {
      await user.click(
        await screen.findByRole("button", { name: "More for Checkout" })
      )
      await user.click(
        await screen.findByRole("menuitemradio", { name: "Search" })
      )
      expect(
        (await screen.findAllByText(new RegExp(`^${expected}`))).length
      ).toBeGreaterThan(0)
    }
    expect(server.calls("PATCH", "/dashboards/d1")[0]?.body).toEqual({
      folder_id: "f2",
    })
  })

  it.each([
    [null, "Deleted Checkout"],
    [problem(404, "not_found"), "Checkout was already deleted"],
  ])("deletes a dashboard from its row menu %#", async (answer, toast) => {
    const { server, user } = list({ "DELETE /dashboards/{id}": answer })
    await user.click(
      await screen.findByRole("button", { name: "More for Checkout" })
    )
    await user.click(
      await screen.findByRole("menuitem", { name: "Delete dashboard..." })
    )
    const dialog = await screen.findByRole("alertdialog", {
      name: "Delete Checkout?",
    })
    await user.click(
      within(dialog).getByRole("button", { name: "Delete dashboard" })
    )
    expect(await screen.findByText(toast)).toBeInTheDocument()
    expect(server.calls("DELETE", "/dashboards/d1")).toHaveLength(1)
  })

  it("keeps the delete dialog open with the reason when deleting fails", async () => {
    const { user } = list({
      "DELETE /dashboards/{id}": problem(403, "forbidden"),
    })
    await user.click(
      await screen.findByRole("button", { name: "More for Checkout" })
    )
    await user.click(
      await screen.findByRole("menuitem", { name: "Delete dashboard..." })
    )
    const dialog = await screen.findByRole("alertdialog", {
      name: "Delete Checkout?",
    })
    await user.click(
      within(dialog).getByRole("button", { name: "Delete dashboard" })
    )
    await waitFor(() =>
      expect(within(dialog).getByRole("alert")).toBeInTheDocument()
    )
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }))
    await waitFor(() => expect(screen.queryByRole("alertdialog")).toBeNull())
  })

  it("pages through a long list", async () => {
    const many = Array.from({ length: 50 }, (_, index) =>
      item(`p${index}`, `Dash ${index}`, "f1")
    )
    const { server, user } = list({
      "GET /dashboards": {
        dashboards: many,
        next_cursor: null,
        total_count: 120,
      },
    })
    await screen.findByText("Dash 0")
    await user.click(screen.getByRole("link", { name: "Next page" }))
    await waitFor(() => expect(lastList(server).get("offset")).toBe("50"))
  })

  it("asks for the page size the address names", async () => {
    const many = Array.from({ length: 3 }, (_, index) =>
      item(`p${index}`, `Dash ${index}`, "f1")
    )
    const { server } = list(
      {
        "GET /dashboards": {
          dashboards: many,
          next_cursor: null,
          total_count: 3,
        },
      },
      "/dashboards?page_size=250"
    )
    await screen.findByText("Dash 0")
    expect(lastList(server).get("limit")).toBe("250")
    expect(screen.getByText("1-3 of 3 dashboards")).toBeInTheDocument()
  })
})

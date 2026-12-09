import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { problem, renderApp, type Routes } from "@/test/web-app"
import { pageOf } from "@/test/paged"

function folder(
  id: string,
  title: string,
  options: { personal?: boolean; moveInto?: boolean } = {}
) {
  return fixture(componentSchemas.Folder, {
    id,
    title,
    personal: options.personal ?? false,
    allowed_actions: options.moveInto === false ? [] : ["move_into"],
  })
}

const payments = folder("f1", "Payments")
const platform = folder("f2", "Platform")
const mine = folder("f3", "ada@example.com", { personal: true })
const locked = folder("f4", "Locked", { moveInto: false })

function savedSearch(id: string, title: string, home = payments, edit = true) {
  return fixture(componentSchemas.SavedSearch, {
    id,
    kind: "logs",
    title,
    datasource_uid: "loki",
    query: '{app="cart"}',
    filters: {},
    from: "now-1h",
    to: "now",
    folder: { id: home.id, title: home.title, personal: home.personal },
    permissions: { edit },
    actor: { kind: "user", id: "u1", label: "Grace Hopper", client: "web" },
  })
}

const loki = fixture(componentSchemas.DatasourceStatus, {
  uid: "loki",
  name: "Loki",
  type: "loki",
})

function logsList(routes: Routes = {}) {
  return renderApp("/logs", {
    routes: {
      "GET /datasources": pageOf("datasources", [loki]),
      "GET /folders": { folders: [payments, platform, mine, locked] },
      "GET /saved-searches": {
        saved_searches: [
          savedSearch("s1", "Checkout errors"),
          savedSearch("s2", "Slow carts", platform),
          savedSearch("s3", "Read only", platform, false),
        ],
        next_cursor: null,
        total_count: 3,
      },
      ...routes,
    },
  })
}

async function savedGrid() {
  return screen.findByRole("grid", { name: "Saved searches" })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("Saved searches table", () => {
  it("lists saved searches grouped by folder with their source and author", async () => {
    logsList()
    const grid = await savedGrid()
    const link = await within(grid).findByRole("link", {
      name: "Checkout errors",
    })
    expect(link.getAttribute("href")).toContain("/logs/loki?")
    expect(link.getAttribute("href")).toContain("saved=s1")
    expect(within(grid).getByText("Payments")).toBeInTheDocument()
    expect(within(grid).getByText("1 saved search")).toBeInTheDocument()
    expect(within(grid).getByText("2 saved searches")).toBeInTheDocument()
    expect(within(grid).getAllByText("Loki")).toHaveLength(3)
    expect(within(grid).getAllByText("Grace Hopper")).toHaveLength(3)
  })

  it("shows a datasource that is gone by its uid", async () => {
    logsList({ "GET /datasources": pageOf("datasources", []) })
    const grid = await savedGrid()
    expect(await within(grid).findAllByText("loki")).toHaveLength(3)
  })

  it("folds a folder's saved searches away and back", async () => {
    const { user } = logsList()
    const grid = await savedGrid()
    await within(grid).findByRole("link", { name: "Slow carts" })
    await user.click(
      within(grid).getByRole("button", { name: "Collapse Platform" })
    )
    await waitFor(() => {
      expect(
        within(grid).queryByRole("link", { name: "Slow carts" })
      ).not.toBeInTheDocument()
    })
    await user.click(
      within(grid).getByRole("button", { name: "Expand Platform" })
    )
    expect(
      await within(grid).findByRole("link", { name: "Slow carts" })
    ).toBeInTheDocument()
  })

  it("leaves out folder counts when the list is cut short", async () => {
    logsList({
      "GET /saved-searches": {
        saved_searches: [savedSearch("s1", "Checkout errors")],
        next_cursor: "more",
        total_count: 120,
      },
    })
    const grid = await savedGrid()
    await within(grid).findByRole("link", { name: "Checkout errors" })
    expect(within(grid).queryByText("1 saved search")).not.toBeInTheDocument()
  })

  it("asks only for this kind of saved search", async () => {
    const { calls } = logsList()
    await savedGrid()
    const listed = calls("GET", "/saved-searches")
    expect(listed[0]?.search.get("kind")).toBe("logs")
    expect(listed[0]?.search.get("limit")).toBe("50")
    expect(listed[0]?.search.get("offset")).toBe("0")
  })

  it("pages the saved searches with the pager", async () => {
    const everyone = Array.from({ length: 120 }, (_, index) =>
      savedSearch(`p${index}`, `Search ${String(index).padStart(3, "0")}`)
    )
    const { user, calls } = logsList({
      "GET /saved-searches": (request: { search: URLSearchParams }) => {
        const limit = Number(request.search.get("limit"))
        const offset = Number(request.search.get("offset"))
        return {
          saved_searches: everyone.slice(offset, offset + limit),
          next_cursor: null,
          total_count: everyone.length,
        }
      },
    })
    const grid = await savedGrid()
    await within(grid).findByRole("link", { name: "Search 000" })
    expect(screen.getByText(/1-50 of 120 saved searches/)).toBeInTheDocument()
    expect(within(grid).queryByText("120 saved searches")).toBeNull()
    await user.click(screen.getByRole("button", { name: "Page 2" }))
    await within(grid).findByRole("link", { name: "Search 050" })
    expect(screen.getByText(/51-100 of 120 saved searches/)).toBeInTheDocument()
    const listed = calls("GET", "/saved-searches")
    expect(listed.at(-1)?.search.get("offset")).toBe("50")
  })

  it("explains how to save a search when there are none", async () => {
    logsList({
      "GET /saved-searches": {
        saved_searches: [],
        next_cursor: null,
        total_count: 0,
      },
    })
    expect(await screen.findByText("No saved searches yet")).toBeInTheDocument()
    expect(
      screen.getByText(/keeps its query, columns and time range/)
    ).toBeInTheDocument()
  })

  it.each([
    ["saved searches", "GET /saved-searches", "Could not load saved searches"],
    ["folders", "GET /folders", "Could not load folders"],
  ])("says when %s cannot be loaded", async (_, route, title) => {
    logsList({ [route]: problem(500, "internal", "Store down") })
    expect(await screen.findByText(title)).toBeInTheDocument()
  })

  it("offers no menu for a saved search the person cannot edit", async () => {
    logsList()
    const grid = await savedGrid()
    await within(grid).findByRole("link", { name: "Read only" })
    expect(
      within(grid).queryByRole("button", { name: "More for Read only" })
    ).not.toBeInTheDocument()
  })
})

describe("Saved search row menu", () => {
  async function openMenu(title: string, routes: Routes = {}) {
    const app = logsList(routes)
    const grid = await savedGrid()
    await app.user.click(
      await within(grid).findByRole("button", { name: `More for ${title}` })
    )
    return app
  }

  it("moves a saved search to a folder it can go into", async () => {
    const { user, calls } = await openMenu("Checkout errors", {
      "PATCH /saved-searches/s1": savedSearch(
        "s1",
        "Checkout errors",
        platform
      ),
    })
    expect(screen.getByText("Move to folder")).toBeInTheDocument()
    const options = screen.getAllByRole("menuitemradio")
    expect(options.map((option) => option.textContent)).toEqual([
      "PaymentsCurrent",
      "Platform",
      "ada@example.com",
    ])
    await user.click(screen.getByRole("menuitemradio", { name: "Platform" }))
    expect(await screen.findByText("Moved to Platform")).toBeInTheDocument()
    expect(calls("PATCH", "/saved-searches/s1")[0]?.body).toEqual({
      folder_id: "f2",
    })
  })

  it("publishes a saved search out of the personal folder", async () => {
    const { user } = await openMenu("Mine", {
      "GET /saved-searches": {
        saved_searches: [savedSearch("s9", "Mine", mine)],
        next_cursor: null,
        total_count: 1,
      },
      "PATCH /saved-searches/s9": savedSearch("s9", "Mine", payments),
    })
    expect(screen.getByText("Publish to folder")).toBeInTheDocument()
    await user.click(screen.getByRole("menuitemradio", { name: "Payments" }))
    expect(await screen.findByText("Published to Payments")).toBeInTheDocument()
  })

  it("sends nothing when the current folder is picked", async () => {
    const { user, calls } = await openMenu("Checkout errors")
    await user.click(screen.getByRole("menuitemradio", { name: /Payments/ }))
    expect(calls("PATCH", "/saved-searches/s1")).toHaveLength(0)
  })

  it("says when a move is refused", async () => {
    const { user } = await openMenu("Checkout errors", {
      "PATCH /saved-searches/s1": problem(403, "forbidden", "No access"),
    })
    await user.click(screen.getByRole("menuitemradio", { name: "Platform" }))
    expect(
      await screen.findByText(/^Could not move Checkout errors\./)
    ).toBeInTheDocument()
  })

  it("renames a saved search", async () => {
    const { user, calls } = await openMenu("Checkout errors", {
      "PATCH /saved-searches/s1": savedSearch("s1", "Cart errors"),
    })
    await user.click(screen.getByRole("menuitem", { name: "Rename..." }))
    const dialog = await screen.findByRole("dialog", {
      name: "Rename saved search",
    })
    const title = within(dialog).getByLabelText("Title")
    expect(title).toHaveValue("Checkout errors")
    await user.clear(title)
    expect(
      within(dialog).getByRole("button", { name: "Rename" })
    ).toHaveAttribute("aria-disabled", "true")
    await user.type(title, "  Cart errors ")
    await user.click(within(dialog).getByRole("button", { name: "Rename" }))
    expect(
      await screen.findByText("Renamed to Cart errors")
    ).toBeInTheDocument()
    expect(calls("PATCH", "/saved-searches/s1")[0]?.body).toEqual({
      title: "Cart errors",
    })
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument()
    })
  })

  it("closes the rename without a request when the title is unchanged", async () => {
    const { user, calls } = await openMenu("Checkout errors")
    await user.click(screen.getByRole("menuitem", { name: "Rename..." }))
    const dialog = await screen.findByRole("dialog")
    await user.click(within(dialog).getByRole("button", { name: "Rename" }))
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument()
    })
    expect(calls("PATCH", "/saved-searches/s1")).toHaveLength(0)
  })

  it("keeps the rename open with the problem when it is refused", async () => {
    const { user } = await openMenu("Checkout errors", {
      "PATCH /saved-searches/s1": problem(409, "conflict", "Title taken"),
    })
    await user.click(screen.getByRole("menuitem", { name: "Rename..." }))
    const dialog = await screen.findByRole("dialog")
    await user.type(within(dialog).getByLabelText("Title"), "!")
    await user.click(within(dialog).getByRole("button", { name: "Rename" }))
    expect(await within(dialog).findByText(/Title taken/)).toBeInTheDocument()
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }))
    await waitFor(() => {
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument()
    })
  })

  it("deletes a saved search after confirming", async () => {
    const { user, calls } = await openMenu("Checkout errors", {
      "DELETE /saved-searches/s1": null,
    })
    await user.click(screen.getByRole("menuitem", { name: "Delete..." }))
    const dialog = await screen.findByRole("alertdialog", {
      name: "Delete Checkout errors?",
    })
    expect(
      within(dialog).getByText(/Everyone who can view Payments loses/)
    ).toBeInTheDocument()
    await user.click(
      within(dialog).getByRole("button", { name: "Delete saved search" })
    )
    expect(
      await screen.findByText("Deleted Checkout errors")
    ).toBeInTheDocument()
    expect(calls("DELETE", "/saved-searches/s1")).toHaveLength(1)
  })

  it("keeps the delete open with the problem when it fails", async () => {
    const { user } = await openMenu("Checkout errors", {
      "DELETE /saved-searches/s1": problem(500, "internal", "Store down"),
    })
    await user.click(screen.getByRole("menuitem", { name: "Delete..." }))
    const dialog = await screen.findByRole("alertdialog")
    await user.click(
      within(dialog).getByRole("button", { name: "Delete saved search" })
    )
    expect(await within(dialog).findByText(/Store down/)).toBeInTheDocument()
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }))
    await waitFor(() => {
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument()
    })
  })
})

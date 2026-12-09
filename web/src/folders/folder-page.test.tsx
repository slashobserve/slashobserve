import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { must } from "@/test/must"
import { asRole, problem, renderApp, type Routes } from "@/test/web-app"

const folder = fixture(componentSchemas.Folder, {
  id: "f1",
  title: "Payments",
  kind: "restricted",
  restricted: true,
  dashboard_count: 0,
  created_by: { kind: "user", id: "u2", name: "Grace Hopper" },
  allowed_actions: ["rename", "set_permissions", "delete"],
  permissions: { manage: true, edit: true, comment: true, create: true },
  level: "admin",
})
const grace = {
  kind: "user" as const,
  user: {
    id: "u2",
    name: "Grace Hopper",
    email: "grace@example.com",
    role: "viewer" as const,
  },
  level: "edit" as const,
}
const sre = {
  kind: "group" as const,
  group: "sre",
  member_count: 1,
  level: "view" as const,
}
const saved = fixture(componentSchemas.SavedSearch, {
  id: "s1",
  kind: "logs",
  title: "Checkout errors",
  datasource_uid: "loki",
})
const observation = fixture(componentSchemas.Observation, {
  id: "o1",
  title: "Slow checkout",
  state: "open",
})

function folderPage(
  url = "/f/f1?settings=1",
  routes: Routes = {},
  role: "admin" | "editor" = "admin"
) {
  return renderApp(url, {
    principal: asRole(role),
    routes: {
      "GET /folders/f1": folder,
      "GET /folders/f1/permissions": {
        restricted: true,
        admins_only: false,
        entries: [grace, sre],
      },
      "GET /saved-searches": {
        saved_searches: [saved],
        next_cursor: null,
        total_count: 1,
      },
      "GET /observations": {
        observations: [observation],
        next_cursor: null,
        total_count: 1,
      },
      "GET /users": {
        users: [
          fixture(componentSchemas.Person, {
            id: "u3",
            email: "kay@example.com",
            name: "Kay",
          }),
        ],
        next_cursor: null,
        total_count: 1,
      },
      ...routes,
    },
  })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("Folder page", () => {
  it("shows the folder with its observations and saved searches", async () => {
    folderPage("/f/f1")
    expect(
      await screen.findByRole("heading", { name: "Payments", level: 1 })
    ).toBeInTheDocument()
    expect(screen.queryByText(/Created by/)).toBeNull()
    expect(screen.queryByText(/\d+ dashboards?\./)).toBeNull()
    expect(
      await screen.findByRole("link", { name: "Slow checkout" })
    ).toHaveAttribute("href", "/o/o1")
    expect(
      await screen.findByRole("link", { name: "Checkout errors" })
    ).toBeInTheDocument()
    expect(screen.getByText(/1 of 1 saved searches/)).toBeInTheDocument()
    expect(document.title).toBe("Payments - SlashObserve")
  })

  it("pages the folder's observations by offset", async () => {
    const calls: URLSearchParams[] = []
    const { user } = folderPage("/f/f1", {
      "GET /observations": (request: { search: URLSearchParams }) => {
        calls.push(request.search)
        const second = request.search.get("offset") === "50"
        return {
          observations: [
            second
              ? { ...observation, id: "o51", title: "Page two" }
              : observation,
          ],
          next_cursor: null,
          total_count: 120,
        }
      },
    })
    await screen.findByText("1-50 of 120 observations")
    const listing = calls.find((call) => call.get("folder_id") === "f1")
    expect(listing?.get("limit")).toBe("50")
    const enabledNext = screen
      .getAllByRole("button", { name: "Next page" })
      .find((button) => button.getAttribute("aria-disabled") !== "true")
    await user.click(must(enabledNext))
    expect(
      await screen.findByRole("link", { name: "Page two" })
    ).toBeInTheDocument()
    expect(screen.getByText("51-100 of 120 observations")).toBeInTheDocument()
    expect(
      calls.some(
        (call) => call.get("folder_id") === "f1" && call.get("offset") === "50"
      )
    ).toBe(true)
  })

  it("says when the folder does not exist", async () => {
    folderPage("/f/f1", { "GET /folders/f1": problem(404, "not_found") })
    expect(
      await screen.findByRole("heading", { name: "Folder not found" })
    ).toBeInTheDocument()
    expect(
      screen.getByRole("link", { name: "Back to dashboards" })
    ).toHaveAttribute("href", "/dashboards")
  })

  it("offers a retry when the folder cannot be loaded", async () => {
    folderPage("/f/f1", { "GET /folders/f1": problem(500, "internal") })
    expect(
      await screen.findByText("Could not load this folder")
    ).toBeInTheDocument()
  })

  it("opens and closes the settings panel", async () => {
    const { user, router } = folderPage("/f/f1")
    await user.click(
      await screen.findByRole("button", { name: "Folder settings" })
    )
    const panel = await screen.findByRole("complementary", {
      name: "Folder settings",
    })
    expect(router.state.location.search).toMatchObject({ settings: "1" })
    await user.click(within(panel).getByRole("button", { name: "Close" }))
    await waitFor(() =>
      expect(
        screen.queryByRole("complementary", { name: "Folder settings" })
      ).not.toBeInTheDocument()
    )
  })
})

describe("Folder settings", () => {
  it("renames the folder and refuses an empty or taken name", async () => {
    const { user, calls } = folderPage(undefined, {
      "PATCH /folders/f1": (request: { body: { title: string } }) =>
        request.body.title === "Billing"
          ? problem(409, "folder_exists")
          : { ...folder, title: request.body.title },
    })
    const panel = await screen.findByRole("complementary", {
      name: "Folder settings",
    })
    const name = await within(panel).findByLabelText("Folder name")
    const rename = within(panel).getByRole("button", { name: "Rename" })
    expect(rename).toBeDisabled()
    await user.clear(name)
    await user.type(name, "Billing")
    await user.click(rename)
    expect(
      await within(panel).findByText("A folder with this name already exists.")
    ).toBeInTheDocument()
    await user.clear(name)
    await user.type(name, "Payments EU")
    await user.click(rename)
    expect(await screen.findByText("Folder renamed")).toBeInTheDocument()
    expect(calls("PATCH", "/folders/f1").map((call) => call.body)).toEqual([
      { title: "Billing" },
      { title: "Payments EU" },
    ])
  })

  it("lists who can see the folder and changes a level", async () => {
    const { user, calls } = folderPage(undefined, {
      "PUT /folders/f1/permissions": {
        restricted: true,
        admins_only: false,
        entries: [grace],
      },
    })
    const list = await screen.findByRole("list", {
      name: "People and groups with access",
    })
    expect(
      within(list).getByText("grace@example.com, Viewer on this server")
    ).toBeInTheDocument()
    expect(within(list).getByText("Group, 1 person")).toBeInTheDocument()
    expect(within(list).getByText("Admin, always")).toBeInTheDocument()
    await user.click(
      within(list).getByRole("combobox", { name: "Access for sre" })
    )
    await user.click(await screen.findByRole("option", { name: "Comment" }))
    await waitFor(() =>
      expect(calls("PUT", "/folders/f1/permissions")).toHaveLength(1)
    )
    expect(calls("PUT", "/folders/f1/permissions")[0]?.body).toEqual({
      entries: [
        { user_id: "u2", level: "edit" },
        { group: "sre", level: "comment" },
      ],
    })
    expect(await screen.findByText("Access updated")).toBeInTheDocument()
  })

  it("removes an entry", async () => {
    const { user, calls } = folderPage(undefined, {
      "PUT /folders/f1/permissions": {
        restricted: true,
        admins_only: false,
        entries: [sre],
      },
    })
    await user.click(
      await screen.findByRole("button", { name: "Remove Grace Hopper" })
    )
    await waitFor(() =>
      expect(calls("PUT", "/folders/f1/permissions")[0]?.body).toEqual({
        entries: [{ group: "sre", level: "view" }],
      })
    )
  })

  it("adds a person by email and explains one who has not signed in", async () => {
    const { user, calls } = folderPage(undefined, {
      "PUT /folders/f1/permissions": problem(400, "unknown_user"),
    })
    const input = await screen.findByRole("combobox", {
      name: "Add a person or group",
    })
    await user.type(input, "@nope{Escape}")
    await user.click(screen.getByRole("button", { name: "Add" }))
    expect(
      screen.getByText("Enter a full email address, like name@example.com.")
    ).toBeInTheDocument()
    await user.clear(input)
    await user.type(input, "Kay@Example.com{Escape}")
    await user.click(screen.getByRole("button", { name: "Add" }))
    expect(
      await screen.findByText(
        "kay@example.com has not signed in yet. They need to sign in once before you can add them."
      )
    ).toBeInTheDocument()
    expect(calls("PUT", "/folders/f1/permissions")[0]?.body).toEqual({
      entries: [
        { user_id: "u2", level: "edit" },
        { group: "sre", level: "view" },
        { email: "kay@example.com", level: "view" },
      ],
    })
  })

  it("asks before removing everyone and opening the folder", async () => {
    const { user, calls } = folderPage(undefined, {
      "PUT /folders/f1/permissions": {
        restricted: false,
        admins_only: false,
        entries: [],
      },
    })
    await user.click(
      await screen.findByRole("radio", { name: /Everyone, by role/ })
    )
    const dialog = await screen.findByRole("alertdialog", {
      name: "Remove all 2 people and groups?",
    })
    await user.click(
      within(dialog).getByRole("button", { name: "Remove everyone" })
    )
    await waitFor(() =>
      expect(calls("PUT", "/folders/f1/permissions")[0]?.body).toEqual({
        entries: [],
        admins_only: false,
      })
    )
  })

  it("asks before making the folder Admins only", async () => {
    const { user, calls } = folderPage(undefined, {
      "PUT /folders/f1/permissions": problem(500, "internal", "boom"),
    })
    await user.click(await screen.findByRole("radio", { name: /Admins only/ }))
    const dialog = await screen.findByRole("alertdialog", {
      name: "Make this folder Admins only?",
    })
    await user.click(
      within(dialog).getByRole("button", { name: "Make Admins only" })
    )
    expect(await within(dialog).findByText("Boom.")).toBeInTheDocument()
    expect(calls("PUT", "/folders/f1/permissions")[0]?.body).toEqual({
      entries: [],
      admins_only: true,
    })
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }))
  })

  it("offers to open an Admins-only folder", async () => {
    const { user } = folderPage(undefined, {
      "GET /folders/f1/permissions": {
        restricted: true,
        admins_only: true,
        entries: [],
      },
    })
    const everyone = await screen.findByRole("radio", {
      name: /Everyone, by role/,
    })
    expect(screen.getByRole("radio", { name: /Admins only/ })).toBeChecked()
    await user.click(everyone)
    expect(
      await screen.findByRole("alertdialog", {
        name: "Open this folder to everyone?",
      })
    ).toBeInTheDocument()
  })

  it("lists people only after choosing to restrict an open folder", async () => {
    const { user } = folderPage(undefined, {
      "GET /folders/f1/permissions": {
        restricted: false,
        admins_only: false,
        entries: [],
      },
    })
    await user.click(
      await screen.findByRole("radio", {
        name: /Only the people and groups below/,
      })
    )
    expect(await screen.findByText(/Nobody is listed yet/)).toBeInTheDocument()
    await user.click(screen.getByRole("radio", { name: /Everyone, by role/ }))
    await waitFor(() =>
      expect(screen.queryByText(/Nobody is listed yet/)).not.toBeInTheDocument()
    )
  })

  it("shows access read-only to someone who cannot change it", async () => {
    folderPage(
      undefined,
      {
        "GET /folders/f1": { ...folder, allowed_actions: [], level: "edit" },
      },
      "editor"
    )
    expect(
      await screen.findByText(
        "Your access to this folder is Edit. Only folder Admins can change it."
      )
    ).toBeInTheDocument()
    expect(
      await screen.findByText("Only the people and groups below")
    ).toBeInTheDocument()
    expect(screen.queryByRole("radio")).not.toBeInTheDocument()
    expect(
      screen.queryByRole("button", { name: "Delete folder" })
    ).not.toBeInTheDocument()
  })

  it.each([
    ["general", "General holds dashboards that are in no other folder."],
    ["personal", "Only you can see My Dashboards, and Admins cannot."],
  ] as const)(
    "explains the %s folder instead of offering settings",
    async (kind, text) => {
      folderPage(undefined, { "GET /folders/f1": { ...folder, kind } })
      expect(await screen.findByText(new RegExp(text))).toBeInTheDocument()
    }
  )

  it("deletes an empty folder and goes back to dashboards", async () => {
    const { user, router, calls } = folderPage(undefined, {
      "DELETE /folders/f1": null,
    })
    await user.click(
      await screen.findByRole("button", { name: "Delete folder" })
    )
    const dialog = await screen.findByRole("alertdialog", {
      name: "Delete Payments?",
    })
    await user.click(
      within(dialog).getByRole("button", { name: "Delete folder" })
    )
    await waitFor(() =>
      expect(router.state.location.pathname).toBe("/dashboards")
    )
    expect(calls("DELETE", "/folders/f1")).toHaveLength(1)
  })

  it("explains why a folder cannot be deleted", async () => {
    const { user } = folderPage(undefined, {
      "DELETE /folders/f1": problem(409, "folder_not_empty"),
    })
    await user.click(
      await screen.findByRole("button", { name: "Delete folder" })
    )
    const dialog = await screen.findByRole("alertdialog")
    await user.click(
      within(dialog).getByRole("button", { name: "Delete folder" })
    )
    expect(
      await within(dialog).findByText(
        /still holds dashboards, findings or saved searches/
      )
    ).toBeInTheDocument()
  })

  it("keeps a folder with dashboards from being deleted", async () => {
    folderPage(undefined, {
      "GET /folders/f1": { ...folder, dashboard_count: 1 },
    })
    expect(
      await screen.findByText(
        "Move its 1 dashboard out first. Deleting never deletes dashboards."
      )
    ).toBeInTheDocument()
    expect(screen.getByRole("button", { name: "Delete folder" })).toBeDisabled()
  })
})

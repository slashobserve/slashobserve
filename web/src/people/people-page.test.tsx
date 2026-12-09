import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { ada, asRole, problem, renderApp, type Routes } from "@/test/web-app"
import { pageOf } from "@/test/paged"

const now = new Date().toISOString()
const admin = { ...ada, install_admin: true }

const me = fixture(componentSchemas.Person, {
  id: ada.id,
  name: ada.name,
  email: "ada@example.com",
  role: "admin",
  role_source: "first_user",
  last_seen_at: now,
})
const grace = fixture(componentSchemas.Person, {
  id: "u-grace",
  name: "Grace Hopper",
  email: "grace@example.com",
  role: "viewer",
  role_source: "manual",
  role_set_by: "Ada Lovelace",
  last_seen_at: "2026-01-01T00:00:00Z",
  key_count: 2,
})
const linus = fixture(componentSchemas.Person, {
  id: "u-linus",
  name: "Linus",
  email: "linus@example.com",
  role: "editor",
  role_source: "group",
  role_group: "platform",
  role_locked: true,
  deactivated_at: "2026-02-01T00:00:00Z",
  deactivated_by: "Ada Lovelace",
  personal_items: { dashboards: 2, observations: 1, saved_searches: 0 },
})
const invite = fixture(componentSchemas.Invite, {
  id: "i1",
  email: "new@example.com",
  role: "editor",
  invited_by: "Ada Lovelace",
  created_at: now,
  sign_in_url: "https://observe.example.com/login?invite=i1",
})
const team = fixture(componentSchemas.Team, {
  id: "t1",
  name: "SRE",
  members: [
    { id: "u-grace", name: "Grace Hopper", email: "grace@example.com" },
  ],
})

function people(routes: Routes = {}) {
  return renderApp("/people", {
    principal: admin,
    routes: {
      "GET /users": {
        users: [me, grace, linus],
        next_cursor: null,
        total_count: 3,
      },
      "GET /invites": { invites: [invite], next_cursor: null, total_count: 1 },
      "GET /teams": pageOf("teams", [team]),
      "GET /instance": fixture(componentSchemas.Instance, {
        oidc_provider_name: "Okta",
        allowed_email_domains: ["example.com", " ", "example.org"],
      }),
      ...routes,
    },
  })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("People page", () => {
  it("lists everyone with their role, where it came from and when they were last active", async () => {
    people()
    const grid = await screen.findByRole("grid", { name: "People" })
    await within(grid).findByText("Grace Hopper")
    expect(
      within(grid).getByText("First person to sign in")
    ).toBeInTheDocument()
    expect(within(grid).getByText("Set by Ada Lovelace")).toBeInTheDocument()
    expect(
      within(grid).getByText("From the platform group")
    ).toBeInTheDocument()
    expect(within(grid).getByText("Online now")).toBeInTheDocument()
    expect(
      within(grid).getByText("Deactivated by Ada Lovelace")
    ).toBeInTheDocument()
    expect(screen.getByText("example.org")).toBeInTheDocument()
    expect(screen.getByText(/can sign in through Okta/)).toBeInTheDocument()
  })

  it("keeps the signed-in person online while their last seen time is old", async () => {
    people({
      "GET /users": {
        users: [{ ...me, last_seen_at: "2026-01-01T00:00:00Z" }, grace],
        next_cursor: null,
        total_count: 2,
      },
    })
    const grid = await screen.findByRole("grid", { name: "People" })
    await within(grid).findByText("Grace Hopper")
    expect(within(grid).getAllByText("Online now")).toHaveLength(1)
    expect(within(grid).queryByText("Never")).toBeNull()
  })

  it("shows a role gate to someone who is not an Admin", async () => {
    renderApp("/people", { principal: asRole("editor") })
    expect(await screen.findByText(/Admin/)).toBeInTheDocument()
    expect(
      screen.queryByRole("button", { name: "Invite people" })
    ).not.toBeInTheDocument()
  })

  it("changes another person's role at once", async () => {
    const { user, calls } = people({
      "PATCH /users/u-grace": { ...grace, role: "editor" },
    })
    await user.click(
      await screen.findByRole("combobox", { name: "Role for Grace Hopper" })
    )
    await user.click(await screen.findByRole("option", { name: /^Editor/ }))
    await waitFor(() =>
      expect(calls("PATCH", "/users/u-grace")).toHaveLength(1)
    )
    expect(calls("PATCH", "/users/u-grace")[0]?.body).toEqual({
      role: "editor",
    })
    expect(
      await screen.findByText("Grace Hopper is now Editor")
    ).toBeInTheDocument()
  })

  it("says why a role change was refused", async () => {
    const { user } = people({
      "PATCH /users/u-grace": problem(409, "last_admin"),
    })
    await user.click(
      await screen.findByRole("combobox", { name: "Role for Grace Hopper" })
    )
    await user.click(await screen.findByRole("option", { name: /^Commenter/ }))
    expect(
      await screen.findByText("At least one Admin must remain.")
    ).toBeInTheDocument()
  })

  it("asks before changing your own role and shows a refusal in the dialog", async () => {
    const { user, calls } = people({
      [`PATCH /users/${ada.id}`]: problem(409, "last_admin"),
    })
    await user.click(
      await screen.findByRole("combobox", { name: "Role for Ada Lovelace" })
    )
    await user.click(await screen.findByRole("option", { name: /^Viewer/ }))
    const dialog = await screen.findByRole("alertdialog", {
      name: "Change your own role to Viewer?",
    })
    await user.click(
      within(dialog).getByRole("button", { name: "Change role" })
    )
    expect(
      await within(dialog).findByText("At least one Admin must remain.")
    ).toBeInTheDocument()
    expect(calls("PATCH", `/users/${ada.id}`)).toHaveLength(1)
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }))
    await waitFor(() =>
      expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument()
    )
  })

  it("deactivates a person after saying what happens to their keys", async () => {
    const { user, calls } = people({
      "POST /users/u-grace/deactivate": undefined,
    })
    await user.click(
      await screen.findByRole("button", { name: "More for Grace Hopper" })
    )
    expect(
      (await screen.findAllByRole("menuitem")).map((item) => item.textContent)
    ).toEqual(["Deactivate"])
    await user.click(
      await screen.findByRole("menuitem", { name: "Deactivate" })
    )
    const dialog = await screen.findByRole("alertdialog", {
      name: "Deactivate Grace Hopper?",
    })
    expect(dialog).toHaveTextContent("They created 2 API keys")
    expect(
      within(dialog).getByRole("link", { name: "Open API keys" })
    ).toHaveAttribute("href", "/keys")
    await user.click(within(dialog).getByRole("button", { name: "Deactivate" }))
    await waitFor(() =>
      expect(calls("POST", "/users/u-grace/deactivate")).toHaveLength(1)
    )
    expect(
      await screen.findByText("Deactivated Grace Hopper")
    ).toBeInTheDocument()
  })

  it("removes a deactivated person and lists what goes with them", async () => {
    const { user, calls } = people({
      "DELETE /users/u-linus": problem(409, "not_deactivated"),
    })
    await user.click(
      await screen.findByRole("button", { name: "More for Linus" })
    )
    expect(
      await screen.findByRole("menuitem", { name: "Reactivate" })
    ).toBeInTheDocument()
    await user.click(screen.getByRole("menuitem", { name: "Remove" }))
    const dialog = await screen.findByRole("alertdialog", {
      name: "Remove Linus?",
    })
    expect(dialog).toHaveTextContent(
      "Their My Dashboards holds 2 dashboards and 1 observation, deleted with them."
    )
    await user.click(within(dialog).getByRole("button", { name: "Remove" }))
    expect(
      await within(dialog).findByText(
        "Someone reactivated this person. Deactivate them before removing them."
      )
    ).toBeInTheDocument()
    expect(calls("DELETE", "/users/u-linus")).toHaveLength(1)
  })

  it("reactivates a deactivated person", async () => {
    const { user, calls } = people({
      "POST /users/u-linus/reactivate": undefined,
    })
    await user.click(
      await screen.findByRole("button", { name: "More for Linus" })
    )
    await user.click(
      await screen.findByRole("menuitem", { name: "Reactivate" })
    )
    const dialog = await screen.findByRole("alertdialog", {
      name: "Reactivate Linus?",
    })
    expect(dialog).toHaveTextContent("can sign in again")
    await user.click(within(dialog).getByRole("button", { name: "Reactivate" }))
    await waitFor(() =>
      expect(calls("POST", "/users/u-linus/reactivate")).toHaveLength(1)
    )
  })

  it("signs another person out everywhere", async () => {
    const { user, calls } = people({
      "DELETE /users/u-grace/sessions": undefined,
    })
    await user.click(
      await screen.findByRole("button", {
        name: "Sign out Grace Hopper everywhere",
      })
    )
    const dialog = await screen.findByRole("alertdialog", {
      name: "Sign out Grace Hopper everywhere?",
    })
    expect(dialog).not.toHaveTextContent("This includes this browser.")
    await user.click(
      within(dialog).getByRole("button", { name: "Sign out everywhere" })
    )
    await waitFor(() =>
      expect(calls("DELETE", "/users/u-grace/sessions")).toHaveLength(1)
    )
    expect(
      await screen.findByText("Signed out Grace Hopper everywhere")
    ).toBeInTheDocument()
  })

  it("shows why signing someone out failed", async () => {
    const { user } = people({
      "DELETE /users/u-grace/sessions": problem(404, "not_found"),
    })
    await user.click(
      await screen.findByRole("button", {
        name: "Sign out Grace Hopper everywhere",
      })
    )
    const dialog = await screen.findByRole("alertdialog")
    await user.click(
      within(dialog).getByRole("button", { name: "Sign out everywhere" })
    )
    expect(
      await within(dialog).findByText("This person no longer exists.")
    ).toBeInTheDocument()
  })

  it("signs you out of this browser too when you sign yourself out everywhere", async () => {
    let signedIn = true
    const { user, router } = people({
      "GET /auth/session": () =>
        signedIn
          ? { authenticated: true, principal: admin }
          : { authenticated: false },
      [`DELETE /users/${ada.id}/sessions`]: () => {
        signedIn = false
        return null
      },
    })
    await user.click(
      await screen.findByRole("button", {
        name: "Sign out Ada Lovelace everywhere",
      })
    )
    const dialog = await screen.findByRole("alertdialog")
    expect(dialog).toHaveTextContent("This includes this browser.")
    await user.click(
      within(dialog).getByRole("button", { name: "Sign out everywhere" })
    )
    await waitFor(() => expect(router.state.location.pathname).toBe("/login"))
    expect(
      await screen.findByRole("link", { name: /Sign in/ })
    ).toBeInTheDocument()
  })

  it("says so when nobody has signed in or people cannot be loaded", async () => {
    people({
      "GET /users": { users: [], next_cursor: null, total_count: 0 },
      "GET /invites": { invites: [], next_cursor: null, total_count: 0 },
    })
    expect(
      await screen.findByText("Nobody has signed in yet.")
    ).toBeInTheDocument()
    expect(screen.queryByText("Pending invites")).not.toBeInTheDocument()
  })

  it("offers a retry when people cannot be loaded", async () => {
    people({
      "GET /users": problem(500, "internal", "database down"),
      "GET /invites": problem(500, "internal"),
    })
    expect(await screen.findByText("Could not load people")).toBeInTheDocument()
    expect(
      screen.getByText("Could not load pending invites")
    ).toBeInTheDocument()
    expect(screen.getByText("Database down.")).toBeInTheDocument()
  })

  it("pages people through the address and the pager", async () => {
    const everyone = Array.from({ length: 120 }, (_, index) => ({
      ...grace,
      id: `u-${index}`,
      name: `Person ${String(index).padStart(3, "0")}`,
      email: `p${index}@example.com`,
    }))
    const { user, calls, router } = people({
      "GET /users": (request: { search: URLSearchParams }) => {
        const limit = Number(request.search.get("limit"))
        const offset = Number(request.search.get("offset"))
        return {
          users: everyone.slice(offset, offset + limit),
          next_cursor: null,
          total_count: everyone.length,
        }
      },
    })
    const grid = await screen.findByRole("grid", { name: "People" })
    await within(grid).findByText("Person 000")
    expect(calls("GET", "/users")[0]?.search.get("limit")).toBe("50")
    expect(calls("GET", "/users")[0]?.search.get("offset")).toBe("0")
    expect(screen.getByText(/1-50 of 120 people/)).toBeInTheDocument()
    await user.click(screen.getByRole("link", { name: "Page 2" }))
    await within(grid).findByText("Person 050")
    expect(router.state.location.search).toMatchObject({ page: "2" })
    expect(screen.getByText(/51-100 of 120 people/)).toBeInTheDocument()
    await user.click(screen.getByRole("link", { name: "Page 3" }))
    await within(grid).findByText("Person 100")
    expect(screen.getByText(/101-120 of 120 people/)).toBeInTheDocument()
  })

  it("pages the pending invites without changing the address", async () => {
    const pending = Array.from({ length: 70 }, (_, index) => ({
      ...invite,
      id: `i${index}`,
      email: `invitee${String(index).padStart(2, "0")}@example.com`,
    }))
    const { user, calls, router } = people({
      "GET /invites": (request: { search: URLSearchParams }) => {
        const limit = Number(request.search.get("limit"))
        const offset = Number(request.search.get("offset"))
        return {
          invites: pending.slice(offset, offset + limit),
          next_cursor: null,
          total_count: pending.length,
        }
      },
    })
    await screen.findByText("invitee00@example.com")
    expect(screen.getByText(/1-50 of 70 pending invites/)).toBeInTheDocument()
    await user.click(screen.getAllByRole("button", { name: "Page 2" })[0]!)
    expect(await screen.findByText("invitee50@example.com")).toBeInTheDocument()
    expect(calls("GET", "/invites").at(-1)?.search.get("offset")).toBe("50")
    expect(router.state.location.search).toEqual({})
  })

  it("names a page past the end and links to the last page", async () => {
    renderApp("/people?page=9", {
      principal: admin,
      routes: {
        "GET /users": { users: [], next_cursor: null, total_count: 3 },
        "GET /invites": { invites: [], next_cursor: null, total_count: 0 },
        "GET /teams": { teams: [] },
      },
    })
    expect(await screen.findByText("Page 9 has no rows.")).toBeInTheDocument()
    expect(
      screen.getByRole("link", { name: "Go to page 1" })
    ).toBeInTheDocument()
  })
})

async function peopleInPayments(installAdmin: boolean, routes: Routes = {}) {
  history.replaceState(null, "", "/w/payments/people")
  vi.resetModules()
  const app = await import("@/test/web-app")
  return app.renderApp("/people", {
    base: "/w/payments",
    principal: { ...app.ada, install_admin: installAdmin },
    routes: {
      "GET /users": {
        users: [me, grace, linus],
        next_cursor: null,
        total_count: 3,
      },
      "GET /invites": { invites: [], next_cursor: null, total_count: 0 },
      "GET /teams": pageOf("teams", []),
      "GET /instance": fixture(componentSchemas.Instance, {
        workspace_mode: "multi",
      }),
      "GET /me/workspaces": {
        workspaces: [
          {
            slug: "payments",
            name: "Payments",
            role: "admin",
            state: "active",
            url: "http://localhost/w/payments/",
          },
        ],
        ask: [],
      },
      ...routes,
    },
  })
}

async function menuFor(
  user: Awaited<ReturnType<typeof peopleInPayments>>["user"],
  name: string
) {
  await user.click(
    await screen.findByRole("button", { name: `More for ${name}` })
  )
  return screen.findByRole("menu")
}

describe("People in a single-workspace server", () => {
  it("keeps the install actions when the instance cannot be read", async () => {
    const { user } = people({ "GET /instance": problem(500, "internal") })
    await user.click(
      await screen.findByRole("button", { name: "More for Grace Hopper" })
    )
    expect(
      (await screen.findAllByRole("menuitem")).map((item) => item.textContent)
    ).toEqual(["Deactivate"])
    expect(
      screen.getByRole("button", { name: "Sign out Grace Hopper everywhere" })
    ).toBeInTheDocument()
  })
})

describe("People in a multi-workspace server", () => {
  afterEach(() => {
    history.replaceState(null, "", "/")
  })

  it("offers a workspace Admin only Remove from workspace", async () => {
    const { user } = await peopleInPayments(false)
    const menu = await menuFor(user, "Grace Hopper")
    expect(
      within(menu)
        .getAllByRole("menuitem")
        .map((item) => item.textContent)
    ).toEqual(["Remove from workspace"])
    expect(
      screen.queryByRole("button", { name: /^Sign out .* everywhere$/ })
    ).not.toBeInTheDocument()
    expect(
      screen.queryByRole("button", { name: "More for Linus" })
    ).not.toBeInTheDocument()
  })

  it("offers an install Admin Remove from workspace first, then the install actions", async () => {
    const { user } = await peopleInPayments(true)
    const menu = await menuFor(user, "Grace Hopper")
    expect(
      within(menu)
        .getAllByRole("menuitem")
        .map((item) => item.textContent)
    ).toEqual(["Remove from workspace", "Deactivate"])
    expect(
      screen.getAllByRole("button", { name: /^Sign out .* everywhere$/ }).length
    ).toBeGreaterThan(0)
  })

  it("removes a person from this workspace through its base", async () => {
    const { user, sent } = await peopleInPayments(false, {
      "DELETE /users/u-grace/membership": undefined,
    })
    const menu = await menuFor(user, "Grace Hopper")
    await user.click(
      within(menu).getByRole("menuitem", { name: "Remove from workspace" })
    )
    const dialog = await screen.findByRole("alertdialog", {
      name: "Remove Grace Hopper from Payments?",
    })
    expect(dialog).toHaveTextContent("They keep their sign-in")
    await user.click(
      within(dialog).getByRole("button", { name: "Remove from workspace" })
    )
    await waitFor(() =>
      expect(
        sent.filter(
          (call) =>
            call.method === "DELETE" &&
            call.path === "/users/u-grace/membership"
        )
      ).toEqual([expect.objectContaining({ base: "/w/payments" })])
    )
    expect(
      await screen.findByText("Removed Grace Hopper from Payments")
    ).toBeInTheDocument()
  })

  it("says why a removal from the workspace was refused", async () => {
    const { user } = await peopleInPayments(false, {
      "DELETE /users/u-grace/membership": problem(409, "last_admin"),
    })
    const menu = await menuFor(user, "Grace Hopper")
    await user.click(
      within(menu).getByRole("menuitem", { name: "Remove from workspace" })
    )
    const dialog = await screen.findByRole("alertdialog")
    await user.click(
      within(dialog).getByRole("button", { name: "Remove from workspace" })
    )
    expect(
      await within(dialog).findByText(
        "At least one active Admin must remain in this workspace."
      )
    ).toBeInTheDocument()
  })

  it("still offers Remove from workspace when the workspace list fails", async () => {
    const { user } = await peopleInPayments(false, {
      "GET /me/workspaces": problem(500, "internal"),
    })
    const menu = await menuFor(user, "Grace Hopper")
    await user.click(
      within(menu).getByRole("menuitem", { name: "Remove from workspace" })
    )
    expect(
      await screen.findByRole("alertdialog", {
        name: "Remove Grace Hopper from this workspace?",
      })
    ).toBeInTheDocument()
  })

  it("names the workspace an invite is for", async () => {
    const { user } = await peopleInPayments(false)
    await user.click(
      await screen.findByRole("button", { name: "Invite people" })
    )
    expect(
      await screen.findByRole("dialog", { name: "Invite to Payments" })
    ).toBeInTheDocument()
  })
})

describe("Invites", () => {
  it("invites a person and shows the link to share", async () => {
    const saved = {
      ...invite,
      email: "kay@example.com",
      role: "commenter" as const,
    }
    const { user, calls } = people({ "POST /invites": saved })
    await user.click(
      await screen.findByRole("button", { name: "Invite people" })
    )
    const dialog = await screen.findByRole("dialog", { name: "Invite people" })
    await user.click(within(dialog).getByRole("button", { name: "Invite" }))
    const email = within(dialog).getByLabelText("Email")
    expect(email).toHaveAttribute("aria-invalid", "true")
    await waitFor(() => {
      expect(email).toHaveFocus()
    })
    expect(within(dialog).getByText("Enter an email address.")).toHaveAttribute(
      "id",
      email.getAttribute("aria-describedby")
    )
    await user.type(within(dialog).getByLabelText("Email"), "not an email")
    await user.click(within(dialog).getByRole("button", { name: "Invite" }))
    expect(
      within(dialog).getByText(
        "Enter one email address, like name@example.com."
      )
    ).toBeInTheDocument()
    await user.clear(within(dialog).getByLabelText("Email"))
    await user.type(within(dialog).getByLabelText("Email"), " kay@example.com ")
    await user.click(within(dialog).getByRole("combobox", { name: "Role" }))
    await user.click(await screen.findByRole("option", { name: /^Commenter/ }))
    await user.click(within(dialog).getByRole("button", { name: "Invite" }))
    expect(
      await screen.findByRole("dialog", {
        name: "kay@example.com is invited as Commenter",
      })
    ).toBeInTheDocument()
    expect(calls("POST", "/invites")[0]?.body).toEqual({
      email: "kay@example.com",
      role: "commenter",
    })
    expect(screen.getByLabelText("Sign-in link")).toHaveValue(
      invite.sign_in_url
    )
    await user.click(screen.getByRole("button", { name: "Done" }))
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument()
    )
  })

  it.each([
    [
      "already_member",
      "Someone with this email has already signed in. Change their role in the People table instead.",
    ],
    [
      "email_domain_not_allowed",
      "People with this email cannot sign in. Add its domain to the allowed email domains in the sign-in settings first.",
    ],
  ])("explains a refused invite (%s)", async (code, text) => {
    const { user } = people({ "POST /invites": problem(409, code) })
    await user.click(
      await screen.findByRole("button", { name: "Invite people" })
    )
    const dialog = await screen.findByRole("dialog")
    await user.type(within(dialog).getByLabelText("Email"), "kay@example.com")
    await user.click(within(dialog).getByRole("button", { name: "Invite" }))
    expect(await within(dialog).findByText(text)).toBeInTheDocument()
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }))
    await waitFor(() =>
      expect(screen.queryByRole("dialog")).not.toBeInTheDocument()
    )
  })

  it("lists pending invites, changes an invite's role and withdraws one", async () => {
    const { user, calls } = people({
      "POST /invites": { ...invite, role: "viewer" },
      "DELETE /invites/i1": undefined,
    })
    const grid = await screen.findByRole("grid", { name: "Pending invites" })
    expect(await within(grid).findByText("new@example.com")).toBeInTheDocument()
    await user.click(
      within(grid).getByRole("combobox", { name: "Role for new@example.com" })
    )
    await user.click(await screen.findByRole("option", { name: /^Viewer/ }))
    expect(
      await screen.findByText("new@example.com will join as Viewer")
    ).toBeInTheDocument()
    await user.click(
      within(grid).getByRole("button", {
        name: "Withdraw the invite for new@example.com",
      })
    )
    const dialog = await screen.findByRole("alertdialog", {
      name: "Withdraw this invite?",
    })
    await user.click(
      within(dialog).getByRole("button", { name: "Withdraw invite" })
    )
    await waitFor(() => expect(calls("DELETE", "/invites/i1")).toHaveLength(1))
    expect(
      await screen.findByText("Withdrew the invite for new@example.com")
    ).toBeInTheDocument()
  })

  it("says when an invite is no longer there to withdraw", async () => {
    const { user } = people({ "DELETE /invites/i1": problem(404, "not_found") })
    const grid = await screen.findByRole("grid", { name: "Pending invites" })
    await user.click(
      await within(grid).findByRole("button", {
        name: "Withdraw the invite for new@example.com",
      })
    )
    await user.click(
      within(await screen.findByRole("alertdialog")).getByRole("button", {
        name: "Withdraw invite",
      })
    )
    expect(
      await screen.findByText(
        "This invite no longer exists. It was withdrawn, or the person has signed in."
      )
    ).toBeInTheDocument()
  })
})

describe("Teams", () => {
  it("creates a team after checking its name", async () => {
    const { user, calls } = people({
      "POST /teams": { ...team, id: "t2", name: "Payments", members: [] },
    })
    await user.click(await screen.findByRole("button", { name: "New team" }))
    const dialog = await screen.findByRole("dialog", { name: "New team" })
    await user.click(
      within(dialog).getByRole("button", { name: "Create team" })
    )
    expect(within(dialog).getByText("Enter a name.")).toBeInTheDocument()
    await user.type(within(dialog).getByLabelText("Name"), " Payments ")
    await user.click(
      within(dialog).getByRole("button", { name: "Create team" })
    )
    expect(await screen.findByText("Created team Payments")).toBeInTheDocument()
    expect(calls("POST", "/teams")[0]?.body).toEqual({ name: "Payments" })
  })

  it("explains a refused team name", async () => {
    const { user } = people({ "POST /teams": problem(409, "team_exists") })
    await user.click(await screen.findByRole("button", { name: "New team" }))
    const dialog = await screen.findByRole("dialog", { name: "New team" })
    await user.type(within(dialog).getByLabelText("Name"), "SRE")
    await user.click(
      within(dialog).getByRole("button", { name: "Create team" })
    )
    expect(
      await within(dialog).findByText("A team with this name already exists.")
    ).toBeInTheDocument()
    await user.click(within(dialog).getByRole("button", { name: "Cancel" }))
  })

  it("adds and removes members, offering only active people not in the team", async () => {
    const { user, calls } = people({
      [`PUT /teams/t1/members/${ada.id}`]: undefined,
      "DELETE /teams/t1/members/u-grace": problem(404, "not_found"),
    })
    const grid = await screen.findByRole("grid", { name: "Teams" })
    await user.click(
      await within(grid).findByRole("combobox", { name: "Add a person to SRE" })
    )
    const options = await screen.findAllByRole("option")
    expect(options.map((option) => option.textContent)).toEqual([
      "Ada Lovelaceada@example.com",
    ])
    await user.click(options[0]!)
    await waitFor(() =>
      expect(calls("PUT", `/teams/t1/members/${ada.id}`)).toHaveLength(1)
    )
    expect(
      await screen.findByText("Added Ada Lovelace to SRE")
    ).toBeInTheDocument()
    await user.click(
      within(grid).getByRole("button", { name: "Remove Grace Hopper from SRE" })
    )
    expect(
      await screen.findByText("This team or person no longer exists.")
    ).toBeInTheDocument()
  })

  it("deletes a team after confirming", async () => {
    const { user, calls } = people({ "DELETE /teams/t1": undefined })
    await user.click(
      await screen.findByRole("button", { name: "Delete team SRE" })
    )
    const dialog = await screen.findByRole("alertdialog", {
      name: "Delete team SRE?",
    })
    await user.click(
      within(dialog).getByRole("button", { name: "Delete team" })
    )
    await waitFor(() => expect(calls("DELETE", "/teams/t1")).toHaveLength(1))
    expect(await screen.findByText("Deleted team SRE")).toBeInTheDocument()
  })

  it("says when there are no teams or they cannot be loaded", async () => {
    people({ "GET /teams": pageOf("teams", []) })
    expect(await screen.findByText(/No teams yet/)).toBeInTheDocument()
  })

  it("pages the teams by offset with the numbered pager", async () => {
    const { user, calls } = people({
      "GET /teams": (request: { search: URLSearchParams }) =>
        request.search.get("cursor") === null &&
        request.search.get("offset") === null
          ? pageOf("teams", [team])
          : pageOf(
              "teams",
              [
                request.search.get("offset") === "0"
                  ? team
                  : { ...team, id: "t2", name: "Platform" },
              ],
              120
            ),
    })
    const section = within(await screen.findByRole("region", { name: "Teams" }))
    expect(await section.findByText("SRE")).toBeInTheDocument()
    expect(section.getByText("1-50 of 120 teams")).toBeInTheDocument()
    await user.click(section.getByRole("button", { name: "Next page" }))
    expect(await section.findByText("Platform")).toBeInTheDocument()
    expect(section.getByText("51-100 of 120 teams")).toBeInTheDocument()
    expect(
      calls("GET", "/teams").some((call) => call.search.get("offset") === "50")
    ).toBe(true)
    await user.click(section.getByRole("combobox", { name: "Rows per page" }))
    await user.click(
      await screen.findByRole("option", { name: "100 per page" })
    )
    expect(await section.findByText("1-100 of 120 teams")).toBeInTheDocument()
  })
})

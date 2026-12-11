import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { asRole, problem, renderApp, type Routes } from "@/test/web-app"
import { pageOf } from "@/test/paged"

const ci = fixture(componentSchemas.ServiceAccount, {
  id: "a-ci",
  name: "ci-bot",
  description: "Runs in CI",
  role: "editor",
  created_by: "u-grace",
})
const file = fixture(componentSchemas.ServiceAccount, {
  id: "a-file",
  name: "deployer",
  role: "viewer",
  provisioned: true,
})
const laptop = fixture(componentSchemas.ServiceAccountKey, {
  id: "k1",
  service_account_id: "a-ci",
  name: "laptop",
  display_prefix: "so_ab12",
  created_by: "u-grace",
  created_at: "2026-01-01T00:00:00Z",
  state: "active",
})
const gone = fixture(componentSchemas.ServiceAccountKey, {
  id: "k2",
  service_account_id: "a-file",
  name: "old",
  display_prefix: "so_cd34",
  state: "revoked",
})
const grace = fixture(componentSchemas.Person, {
  id: "u-grace",
  name: "Grace Hopper",
})
const issued = fixture(componentSchemas.IssuedServiceAccountKey, {
  key: { ...laptop, id: "k9", name: "desktop" },
  token: "so_secret_token",
})

function keysPage(routes: Routes = {}) {
  return renderApp("/keys", {
    routes: {
      "GET /service-accounts": pageOf("items", [ci, file]),
      "GET /service-accounts/a-ci/keys": { items: [laptop] },
      "GET /service-accounts/a-file/keys": { items: [gone] },
      "GET /users": { users: [grace], next_cursor: null },
      "GET /instance": fixture(componentSchemas.Instance, {
        public_url: "https://observe.example.com",
        mcp_url: "https://observe.example.com/mcp",
      }),
      ...routes,
    },
  })
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("API keys page", () => {
  it("lists keys with their account, creator and expiry, and the accounts with their working keys", async () => {
    keysPage()
    const keys = await screen.findByRole("grid", { name: "API keys" })
    expect(await within(keys).findByText("laptop")).toBeInTheDocument()
    expect(within(keys).getByText("so_ab12…")).toBeInTheDocument()
    expect(within(keys).getByText("deployer - from file")).toBeInTheDocument()
    expect(within(keys).getByText("Revoked")).toBeInTheDocument()
    expect(await within(keys).findByText("Grace Hopper")).toBeInTheDocument()
    expect(
      within(keys).getAllByRole("button", { name: /^Revoke key/ })
    ).toHaveLength(1)
    const accounts = screen.getByRole("grid", { name: "Service accounts" })
    expect(within(accounts).getByText("Runs in CI")).toBeInTheDocument()
    expect(
      within(accounts).getByText("From the service-accounts file")
    ).toBeInTheDocument()
  })

  it("pages the service accounts by offset and the keys in the browser", async () => {
    const accounts = [ci, file]
    const manyKeys = Array.from({ length: 120 }, (_, index) => ({
      ...laptop,
      id: `k${index}`,
      name: `key-${String(index).padStart(3, "0")}`,
    }))
    const { user, calls } = keysPage({
      "GET /service-accounts": (request: { search: URLSearchParams }) => {
        const offset = Number(request.search.get("offset") ?? 0)
        const limit = Number(request.search.get("limit"))
        return pageOf("items", accounts.slice(offset, offset + limit), 120)
      },
      "GET /service-accounts/a-ci/keys": pageOf("items", manyKeys),
    })
    const keys = await screen.findByRole("grid", { name: "API keys" })
    expect(await within(keys).findByText("key-000")).toBeInTheDocument()
    expect(screen.getByText("1-50 of 121 keys")).toBeInTheDocument()
    await user.click(screen.getAllByRole("button", { name: "Next page" })[0]!)
    expect(await screen.findByText("51-100 of 121 keys")).toBeInTheDocument()
    expect(within(keys).getByText("key-050")).toBeInTheDocument()
    await waitFor(() =>
      expect(within(keys).queryByText("key-000")).not.toBeInTheDocument()
    )

    const section = within(
      screen.getByRole("region", { name: "Service accounts" })
    )
    expect(
      section.getByText("1-50 of 120 service accounts")
    ).toBeInTheDocument()
    await user.click(section.getByRole("button", { name: "Next page" }))
    expect(
      await section.findByText("51-100 of 120 service accounts")
    ).toBeInTheDocument()
    expect(
      calls("GET", "/service-accounts").some(
        (call) => call.search.get("offset") === "50"
      )
    ).toBe(true)
  })

  it("keeps the page to Admins", async () => {
    renderApp("/keys", { principal: asRole("viewer") })
    expect(await screen.findByText(/Admin/)).toBeInTheDocument()
    expect(
      screen.queryByRole("button", { name: "Create key" })
    ).not.toBeInTheDocument()
  })

  it("opens the client setup when there are no keys yet", async () => {
    const { user } = keysPage({ "GET /service-accounts": pageOf("items", []) })
    expect(await screen.findByText("No keys yet")).toBeInTheDocument()
    const setup = await screen.findByRole("region", {
      name: "Claude Code setup",
    })
    expect(setup).toHaveTextContent("https://observe.example.com/mcp")
    await user.click(screen.getByRole("tab", { name: "observe CLI" }))
    expect(
      await screen.findByRole("region", { name: "observe CLI commands" })
    ).toHaveTextContent("export OBSERVE_SERVER=https://observe.example.com")
  })

  it("says when keys cannot be loaded", async () => {
    keysPage({
      "GET /service-accounts": problem(500, "internal", "database down"),
    })
    expect(
      await screen.findByText("Could not load API keys")
    ).toBeInTheDocument()
  })

  it("lists what it could when some accounts' keys cannot be loaded", async () => {
    keysPage({ "GET /service-accounts/a-file/keys": problem(500, "internal") })
    expect(
      await screen.findByText("Could not load some API keys")
    ).toBeInTheDocument()
    expect(await screen.findByText("laptop")).toBeInTheDocument()
  })

  it("revokes a key after confirming", async () => {
    const { user, calls } = keysPage({
      "DELETE /service-accounts/a-ci/keys/k1": null,
    })
    await user.click(
      await screen.findByRole("button", {
        name: "Revoke key laptop for ci-bot",
      })
    )
    const dialog = await screen.findByRole("alertdialog", {
      name: "Revoke key laptop?",
    })
    expect(dialog).toHaveTextContent("so_ab12")
    await user.click(within(dialog).getByRole("button", { name: "Revoke key" }))
    await waitFor(() =>
      expect(calls("DELETE", "/service-accounts/a-ci/keys/k1")).toHaveLength(1)
    )
    expect(await screen.findByText("Revoked key laptop")).toBeInTheDocument()
  })

  it("says when the key to revoke is gone", async () => {
    const { user } = keysPage({
      "DELETE /service-accounts/a-ci/keys/k1": problem(404, "not_found"),
    })
    await user.click(
      await screen.findByRole("button", {
        name: "Revoke key laptop for ci-bot",
      })
    )
    const dialog = await screen.findByRole("alertdialog")
    await user.click(within(dialog).getByRole("button", { name: "Revoke key" }))
    expect(
      await within(dialog).findByText("This key no longer exists.")
    ).toBeInTheDocument()
  })

  it("deletes a service account after saying which keys stop", async () => {
    const { user, calls } = keysPage({
      "DELETE /service-accounts/a-ci": problem(409, "provisioned"),
    })
    await user.click(
      await screen.findByRole("button", {
        name: "Delete service account ci-bot",
      })
    )
    const dialog = await screen.findByRole("alertdialog", {
      name: "Delete service account ci-bot?",
    })
    expect(dialog).toHaveTextContent("Its 1 working key stops at once.")
    await user.click(
      within(dialog).getByRole("button", { name: "Delete account" })
    )
    expect(
      await within(dialog).findByText(
        "This account comes from the service-accounts file. Remove it there and restart the server."
      )
    ).toBeInTheDocument()
    expect(calls("DELETE", "/service-accounts/a-ci")).toHaveLength(1)
  })

  it("deletes a service account", async () => {
    const { user } = keysPage({ "DELETE /service-accounts/a-ci": null })
    await user.click(
      await screen.findByRole("button", {
        name: "Delete service account ci-bot",
      })
    )
    await user.click(
      within(await screen.findByRole("alertdialog")).getByRole("button", {
        name: "Delete account",
      })
    )
    expect(
      await screen.findByText("Deleted service account ci-bot")
    ).toBeInTheDocument()
  })
})

describe("Create key panel", () => {
  it("creates a key for an existing account, changing its role, and shows the key once", async () => {
    const { user, calls } = keysPage({
      "PATCH /service-accounts/a-ci": { ...ci, role: "viewer" },
      "POST /service-accounts/a-ci/keys": issued,
    })
    await user.click(await screen.findByRole("button", { name: "Create key" }))
    const panel = await screen.findByRole("complementary", {
      name: "Create key",
    })
    await user.click(within(panel).getByRole("button", { name: "Create key" }))
    expect(within(panel).getByText("Enter a key name.")).toBeInTheDocument()
    await user.type(within(panel).getByLabelText("Name"), "desktop")
    await user.click(
      within(panel).getByRole("combobox", { name: "Service account" })
    )
    await user.click(await screen.findByRole("option", { name: "ci-bot" }))
    expect(
      within(panel).getAllByText(/Applies to every key of this service account/)
    ).toHaveLength(3)
    await user.click(within(panel).getByRole("combobox", { name: "Role" }))
    await user.click(await screen.findByRole("option", { name: /^Viewer/ }))
    await user.click(within(panel).getByRole("combobox", { name: "Expires" }))
    await user.click(await screen.findByRole("option", { name: "Never" }))
    await user.click(within(panel).getByRole("button", { name: "Create key" }))
    expect(await within(panel).findByText("Your new key")).toBeInTheDocument()
    expect(
      within(panel).getByText("export OBSERVE_TOKEN=so_secret_token")
    ).toBeInTheDocument()
    expect(
      within(panel).getByText("Your new key").previousElementSibling
    ).toHaveTextContent("ci-bot - Role: Viewer")
    expect(calls("PATCH", "/service-accounts/a-ci")[0]?.body).toEqual({
      role: "viewer",
    })
    expect(calls("POST", "/service-accounts/a-ci/keys")[0]?.body).toEqual({
      name: "desktop",
      expires_at: null,
    })
    await user.click(within(panel).getByRole("button", { name: "Done" }))
    await waitFor(() =>
      expect(
        screen.queryByRole("complementary", { name: "Create key" })
      ).not.toBeInTheDocument()
    )
  })

  it("creates a new account that takes runs and A2A tasks, then its key", async () => {
    const created = { ...ci, id: "a-new", name: "agent-1" }
    const { user, calls } = keysPage({
      "POST /service-accounts": created,
      "PATCH /service-accounts/a-new": {
        ...created,
        takes_runs: true,
        takes_a2a_tasks: true,
      },
      "POST /service-accounts/a-new/keys": issued,
    })
    await user.click(await screen.findByRole("button", { name: "Create key" }))
    const panel = await screen.findByRole("complementary", {
      name: "Create key",
    })
    await user.type(within(panel).getByLabelText("Name"), "runner")
    await user.type(
      within(panel).getByLabelText("Service account name"),
      "Agent"
    )
    expect(
      within(panel).getByText(/Use up to 63 lowercase letters/)
    ).toBeInTheDocument()
    await user.clear(within(panel).getByLabelText("Service account name"))
    await user.type(
      within(panel).getByLabelText("Service account name"),
      "agent-1"
    )
    await user.click(
      within(panel).getByRole("switch", { name: "Takes agent runs" })
    )
    await user.click(
      within(panel).getByRole("switch", { name: "Takes A2A tasks" })
    )
    await user.click(within(panel).getByRole("button", { name: "Create key" }))
    expect(await within(panel).findByText("Your new key")).toBeInTheDocument()
    expect(calls("POST", "/service-accounts")[0]?.body).toEqual({
      name: "agent-1",
      role: "editor",
    })
    expect(calls("PATCH", "/service-accounts/a-new")[0]?.body).toEqual({
      takes_runs: true,
      takes_a2a_tasks: true,
    })
  })

  it("says when a new account's name is taken", async () => {
    const { user } = keysPage({
      "POST /service-accounts": problem(409, "conflict"),
    })
    await user.click(await screen.findByRole("button", { name: "Create key" }))
    const panel = await screen.findByRole("complementary", {
      name: "Create key",
    })
    await user.type(within(panel).getByLabelText("Name"), "runner")
    await user.type(
      within(panel).getByLabelText("Service account name"),
      "ci-bot"
    )
    await user.click(within(panel).getByRole("button", { name: "Create key" }))
    expect(
      await within(panel).findByText(
        "A service account named ci-bot already exists."
      )
    ).toBeInTheDocument()
  })

  it("offers to issue the key again when the account was created but the key was refused", async () => {
    const created = { ...ci, id: "a-new", name: "agent-1" }
    const { user, calls } = keysPage({
      "POST /service-accounts": created,
      "POST /service-accounts/a-new/keys": problem(403, "forbidden"),
    })
    await user.click(await screen.findByRole("button", { name: "Create key" }))
    const panel = await screen.findByRole("complementary", {
      name: "Create key",
    })
    await user.type(within(panel).getByLabelText("Name"), "runner")
    await user.type(
      within(panel).getByLabelText("Service account name"),
      "agent-1"
    )
    await user.click(within(panel).getByRole("button", { name: "Create key" }))
    expect(
      await within(panel).findByText(
        "Your account cannot manage service accounts. The service account agent-1 was created, but it has no key yet."
      )
    ).toBeInTheDocument()
    await user.click(
      within(panel).getByRole("button", { name: "Issue the key again" })
    )
    await waitFor(() =>
      expect(calls("POST", "/service-accounts/a-new/keys")).toHaveLength(2)
    )
    expect(calls("POST", "/service-accounts")).toHaveLength(1)
  })
})

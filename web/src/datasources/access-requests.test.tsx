import { screen, waitFor, within } from "@testing-library/react"
import { afterEach, describe, expect, it, vi } from "vitest"

import { completing } from "@/test/api-fixtures"
import { renderWithProviders } from "@/test/render"

import { AccessRequestsSection, decidable } from "./access-requests"
import type { DatasourceStatus } from "./queries"

function json(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { "Content-Type": "application/json" },
  })
}

const requestId = "0b4d1e6a-5c3f-4a2b-9e8d-7f6a5b4c3d2e"

function row(
  uid: string,
  source: DatasourceStatus["source"],
  audience: DatasourceStatus["audience"]
) {
  return { uid, name: uid, type: "prometheus", source, audience }
}

function stubServer() {
  const posts: string[] = []
  let decided = false
  vi.stubGlobal(
    "fetch",
    completing(
      vi.fn((request: Request) => {
        const { pathname } = new URL(request.url)
        if (request.method === "POST") {
          posts.push(pathname)
          decided = true
          return Promise.resolve(
            json({ id: requestId, datasource_uid: "secret", state: "granted" })
          )
        }
        if (pathname === "/api/v1/datasources") {
          return Promise.resolve(
            json({
              datasources: [
                row("open", "app", "everyone"),
                row("secret", "app", decided ? "everyone" : "admins"),
                row("filed", "file", "admins"),
              ],
            })
          )
        }
        if (pathname === "/api/v1/datasources/secret/access-requests") {
          return Promise.resolve(
            json({
              items: decided
                ? []
                : [
                    {
                      id: requestId,
                      datasource_uid: "secret",
                      requested_by: { id: requestId, name: "Riya" },
                      reason: "On call this week",
                      created_at: new Date().toISOString(),
                      state: "open",
                    },
                  ],
            })
          )
        }
        return Promise.resolve(json({ message: "unexpected" }, 500))
      })
    )
  )
  return posts
}

afterEach(() => {
  vi.unstubAllGlobals()
})

describe("decidable", () => {
  it("keeps only app datasources that only Admins can read", () => {
    expect(
      decidable([
        row("open", "app", "everyone"),
        row("secret", "app", "admins"),
        row("filed", "file", "admins"),
      ] as DatasourceStatus[]).map((datasource) => datasource.uid)
    ).toEqual(["secret"])
  })
})

describe("AccessRequestsSection", () => {
  it("lists open requests and grants one after the confirmation", async () => {
    const posts = stubServer()
    const onGranted = vi.fn<(uid: string) => void>()
    const { user } = renderWithProviders(
      <AccessRequestsSection onGranted={onGranted} />,
      { route: { path: "/", url: "/" } }
    )
    const item = await screen.findByRole("listitem")
    expect(item).toHaveTextContent("Riya asks to read secret")
    expect(item).toHaveTextContent("On call this week")
    await user.click(within(item).getByRole("button", { name: "Grant" }))
    expect(
      within(item).getByText(
        "Granting makes secret readable by everyone, not only this person."
      )
    ).toBeVisible()
    await user.click(
      within(item).getByRole("button", { name: "Open to everyone" })
    )
    await waitFor(() =>
      expect(posts).toEqual([
        `/api/v1/datasource-access-requests/${requestId}/grant`,
      ])
    )
    expect(onGranted).toHaveBeenCalledWith("secret")
    expect(await screen.findByRole("status")).toHaveTextContent(
      "Everyone can read secret now."
    )
    await waitFor(() => expect(screen.queryByRole("listitem")).toBeNull())
  })

  it("shows nothing when no one is asking", async () => {
    vi.stubGlobal(
      "fetch",
      completing(
        vi.fn(() =>
          Promise.resolve(
            json({ datasources: [row("open", "app", "everyone")] })
          )
        )
      )
    )
    const { container } = renderWithProviders(
      <AccessRequestsSection onGranted={vi.fn()} />,
      { route: { path: "/", url: "/" } }
    )
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(container).toBeEmptyDOMElement()
  })
})

import { QueryClientProvider, useQuery } from "@tanstack/react-query"
import { renderHook, waitFor } from "@testing-library/react"
import type { ReactNode } from "react"
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest"

import { completing } from "@/test/api-fixtures"
import { testQueryClient } from "@/test/render"

let paths: string[]

beforeEach(() => {
  paths = []
  history.replaceState(null, "", "/w/payments/agents")
  vi.resetModules()
  vi.stubGlobal(
    "fetch",
    completing((request: Request) => {
      paths.push(`${request.method} ${new URL(request.url).pathname}`)
      return Response.json({})
    })
  )
})

afterEach(() => {
  vi.unstubAllGlobals()
  history.replaceState(null, "", "/")
})

function wrapper({ children }: { children: ReactNode }) {
  return (
    <QueryClientProvider client={testQueryClient()}>
      {children}
    </QueryClientProvider>
  )
}

describe("the workspace list in a workspace", () => {
  it("is read at the root", async () => {
    const { myWorkspacesQuery } = await import("./queries")
    const list = renderHook(() => useQuery(myWorkspacesQuery()), {
      wrapper,
    }).result
    await waitFor(() => expect(list.current.isSuccess).toBe(true))
    expect(paths).toEqual(["GET /api/v1/me/workspaces"])
  })
})

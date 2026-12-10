import { screen, waitFor } from "@testing-library/react"
import { describe, expect, it } from "vitest"

import { componentSchemas } from "@/api/schema.zod.gen"
import { fixture } from "@/test/api-fixtures"
import { editor, fakeApi, renderSignedIn } from "@/test/signed-in"

import { useMentionableAgents } from "./use-mentionable-agents"

function Names() {
  const agents = useMentionableAgents()
  return <p aria-label="Mentionable">{agents.map((a) => a.name).join(",")}</p>
}

function server(builtinAgent: boolean) {
  return fakeApi({
    "GET /me": fixture(componentSchemas.Me, {
      ...editor,
      builtin_agent: builtinAgent,
      studio: builtinAgent,
    }),
    "GET /agent": fixture(componentSchemas.AgentInfo, { available: true }),
    "GET /grants": { grants: [], next_cursor: null },
  })
}

describe("the agents a person may mention", () => {
  it("offers Observer when the built-in agent is on", async () => {
    server(true)
    await renderSignedIn(<Names />)
    await waitFor(() =>
      expect(screen.getByLabelText("Mentionable")).toHaveTextContent("Observer")
    )
  })

  it("leaves Observer out when the built-in agent is off", async () => {
    const api = server(false)
    await renderSignedIn(<Names />)
    await waitFor(() => expect(api.sent("GET", "/agent")).toHaveLength(1))
    await waitFor(() => expect(api.sent("GET", "/me")).toHaveLength(1))
    await new Promise((resolve) => setTimeout(resolve, 50))
    expect(screen.getByLabelText("Mentionable")).not.toHaveTextContent(
      "Observer"
    )
  })
})

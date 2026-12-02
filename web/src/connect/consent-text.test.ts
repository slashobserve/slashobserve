import { describe, expect, it } from "vitest"

import {
  clientText,
  clientTextAtStart,
  labelText,
  remoteWarning,
  returnUrl,
} from "./consent-text"

describe("clientText", () => {
  it("shows the registered name unchanged", () => {
    expect(clientText("Claude Code")).toBe("Claude Code")
    expect(clientTextAtStart("claude code")).toBe("claude code")
  })

  it("names an unnamed client", () => {
    expect(clientText(null)).toBe("an unnamed MCP client")
    expect(clientTextAtStart(null)).toBe("An unnamed MCP client")
  })
})

describe("labelText", () => {
  it("matches the label the server writes", () => {
    expect(labelText("Ada Lovelace", "Claude Code")).toBe(
      "Ada Lovelace (via Claude Code)"
    )
    expect(labelText("Ada Lovelace", null)).toBe("Ada Lovelace (via MCP)")
  })
})

describe("remoteWarning", () => {
  it("calls the client unverified and names where the access goes", () => {
    expect(remoteWarning("Claude Code", "cc-auth.example.net")).toBe(
      'Unverified client. "Claude Code" is only the name it gave, and approving sends your access to cc-auth.example.net, not to this computer. Approve only if you started this connection yourself, from a service you trust at that address.'
    )
  })

  it("says when the client gave no name", () => {
    expect(remoteWarning(null, "claude.ai")).toMatch(
      /^Unverified client\. It gave no name, and approving sends your access to claude\.ai,/
    )
  })
})

describe("returnUrl", () => {
  it("accepts https and http addresses as given", () => {
    const loopback = "http://localhost:3118/callback?code=c&state=s"
    expect(returnUrl(loopback)).toBe(loopback)
    expect(returnUrl("https://claude.ai/api/mcp/auth_callback?code=c")).toBe(
      "https://claude.ai/api/mcp/auth_callback?code=c"
    )
  })

  it("refuses every other scheme and anything that is not an address", () => {
    expect(returnUrl("javascript:alert(1)")).toBeNull()
    expect(returnUrl("cursor://x/cb?code=c")).toBeNull()
    expect(returnUrl("data:text/html,x")).toBeNull()
    expect(returnUrl("/relative")).toBeNull()
    expect(returnUrl("")).toBeNull()
  })
})

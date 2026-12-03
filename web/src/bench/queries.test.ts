import { describe, expect, it } from "vitest"

import { signalChangesQuery, signalQuery, suggestionsQuery } from "./queries"

describe("signal reads", () => {
  const live = { window: "1h", services: [], datasources: ["prom"] }
  const replay = { ...live, asOf: "1763110800000" }

  it("sends the replay time only when the scope replays", () => {
    expect(signalQuery(live)).toEqual({ window: "1h", datasource: ["prom"] })
    expect(signalQuery(replay)).toEqual({
      window: "1h",
      datasource: ["prom"],
      as_of: "1763110800000",
    })
  })

  it("keeps live and replayed reads apart in the cache", () => {
    expect(suggestionsQuery(live).queryKey).not.toEqual(
      suggestionsQuery(replay).queryKey
    )
    expect(signalChangesQuery(live).queryKey).not.toEqual(
      signalChangesQuery(replay).queryKey
    )
  })
})

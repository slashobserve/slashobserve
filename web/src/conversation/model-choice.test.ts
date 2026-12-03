import { describe, expect, it } from "vitest"

import {
  allowedModels,
  effectiveModel,
  sentModel,
  withModel,
} from "./model-choice"

describe("allowedModels", () => {
  it("is empty without an agent model", () => {
    expect(allowedModels(undefined)).toEqual([])
    expect(allowedModels({ model: null, models: ["a"] })).toEqual([])
  })

  it("is the default alone when the server lists none", () => {
    expect(allowedModels({ model: "default-m" })).toEqual(["default-m"])
    expect(allowedModels({ model: "default-m", models: [] })).toEqual([
      "default-m",
    ])
  })

  it("keeps the server's order, default first", () => {
    expect(
      allowedModels({ model: "default-m", models: ["default-m", "other-m"] })
    ).toEqual(["default-m", "other-m"])
  })
})

describe("the chosen model", () => {
  const models = ["default-m", "other-m"]

  it("is the stored one while it is still allowed", () => {
    expect(effectiveModel("other-m", models)).toBe("other-m")
    expect(sentModel("other-m", models)).toBe("other-m")
  })

  it("falls back to the default when nothing or a removed model is stored", () => {
    expect(effectiveModel(null, models)).toBe("default-m")
    expect(effectiveModel("gone-m", models)).toBe("default-m")
    expect(sentModel("gone-m", models)).toBeUndefined()
  })

  it("sends nothing for the default, so the server picks it", () => {
    expect(sentModel("default-m", models)).toBeUndefined()
    expect(sentModel(null, [])).toBeUndefined()
    expect(effectiveModel("other-m", [])).toBeNull()
  })

  it("adds a model to a turn only when one is sent", () => {
    expect(withModel({ prompt: "p" }, undefined)).toEqual({ prompt: "p" })
    expect(withModel({ prompt: "p" }, "other-m")).toEqual({
      prompt: "p",
      model: "other-m",
    })
  })
})

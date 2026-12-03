import { describe, expect, test } from "bun:test"
import { readFileSync } from "node:fs"
import { resolve } from "node:path"
import {
  classify,
  full,
  type Question,
  taskName,
  type Task,
} from "../src/route/route"

const fixtures = resolve(import.meta.dir, "fixtures", "route")
function fixture(name: string): unknown {
  return JSON.parse(readFileSync(resolve(fixtures, name), "utf8"))
}

type RouteCases = {
  types: string[]
  classify: { text: string; want: Task }[]
  shape: { name: string; question: Question; want: Task }[]
}

describe("classify", () => {
  const cases = fixture("cases.json") as RouteCases

  test("picks the task type Go picks for each question", () => {
    expect(cases.classify.length).toBeGreaterThan(0)
    for (const c of cases.classify) {
      expect({
        text: c.text,
        task: classify({ types: cases.types, text: c.text }),
      }).toEqual({ text: c.text, task: c.want })
    }
  })

  test("reads the run's shape as Go does", () => {
    expect(cases.shape.length).toBeGreaterThan(0)
    for (const c of cases.shape) {
      expect({ name: c.name, task: classify(c.question) }).toEqual({
        name: c.name,
        task: c.want,
      })
    }
  })
})

describe("taskName", () => {
  test("names the full task and keeps the others", () => {
    expect(taskName(full)).toBe("full")
    expect(taskName("measure")).toBe("measure")
  })
})

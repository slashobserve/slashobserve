import { describe, expect, it } from "vitest"

const sources = import.meta.glob<string>(
  ["./**/*.{ts,tsx}", "!./**/*.test.{ts,tsx}", "!./**/*.gen.ts", "!./test/**"],
  { eager: true, query: "?raw", import: "default" }
)

const files = Object.entries(sources)

function offenders(pick: (file: string) => boolean, pattern: RegExp): string[] {
  return files
    .filter(([file, text]) => pick(file) && pattern.test(text))
    .map(([file]) => file)
}

describe("the Spec boundary", () => {
  it("is imported by the app only through src/spec/index.ts", () => {
    expect(
      offenders(
        (file) => !file.startsWith("./spec/"),
        /from "@\/spec\/|import\("@\/spec\//
      )
    ).toEqual([])
  })

  it("keeps src/spec free of app imports", () => {
    expect(
      offenders((file) => file.startsWith("./spec/"), /from "(@\/|\.\.\/)/)
    ).toEqual([])
  })
})

describe("module names", () => {
  it("never share a component's name with a .ts file", () => {
    const names = new Set(files.map(([file]) => file))
    const shared = files
      .map(([file]) => file)
      .filter((file) => file.endsWith(".tsx") && names.has(file.slice(0, -1)))
    expect(shared).toEqual([])
  })
})

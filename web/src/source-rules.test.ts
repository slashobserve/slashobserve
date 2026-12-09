import { describe, expect, it } from "vitest"

const sources = import.meta.glob<string>(
  ["./**/*.{ts,tsx}", "!./**/*.test.{ts,tsx}", "!./**/*.gen.ts", "!./test/**"],
  { eager: true, query: "?raw", import: "default" }
)

const files = Object.entries(sources)

function resolved(file: string, target: string): string {
  const parts = file.split("/").slice(1, -1)
  for (const part of target.split("/")) {
    if (part !== "..") {
      if (part !== ".") parts.push(part)
    } else if (parts.length > 0 && parts.at(-1) !== "..") parts.pop()
    else parts.push("..")
  }
  return parts.join("/")
}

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

  it("is not reached by a relative import from outside src/spec", () => {
    const relative = /(?:from|import\()\s*"(\.{1,2}\/[^"]*)"/g
    const reaching = files
      .filter(([file]) => !file.startsWith("./spec/"))
      .filter(([file, text]) =>
        [...text.matchAll(relative)].some(([, target]) => {
          const path = resolved(file, target ?? "")
          return path === "spec" || path.startsWith("spec/")
        })
      )
      .map(([file]) => file)
    expect(reaching).toEqual([])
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

describe("text sizes", () => {
  it("come from the theme sizes, whose line heights centre the text", () => {
    expect(offenders(() => true, /text-\[1[0-3]px\]/)).toEqual([])
  })
})

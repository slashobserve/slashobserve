import { describe, expect, it } from "vitest"
import type * as z from "zod/mini"

import type { components, paths } from "./schema.gen"
import { componentSchemas, responseSchemas } from "./schema.zod.gen"

type Same<A, B> = [A] extends [B] ? ([B] extends [A] ? true : false) : false

type Output<S> = S extends z.ZodMiniType ? z.output<S> : null

type Json<R> = R extends { content: { "application/json": infer T } } ? T : null

type Methods = "get" | "put" | "post" | "delete" | "patch"

type Operations<Item> = {
  [
    M in keyof Item as M extends Methods
      ? [NonNullable<Item[M]>] extends [never]
        ? never
        : M
      : never
  ]-?: Item[M] extends { responses: infer R } ? R : never
}

type Schemas = components["schemas"]
type Generated = typeof componentSchemas
type Responses = typeof responseSchemas

type ComponentMismatch = {
  [K in keyof Schemas]: K extends keyof Generated
    ? Same<Output<Generated[K]>, Schemas[K]> extends true
      ? never
      : K
    : K
}[keyof Schemas]

type ResponseMismatch = {
  [P in keyof paths]: P extends keyof Responses
    ? {
        [M in keyof Operations<paths[P]>]: M extends keyof Responses[P]
          ? {
              [
                S in keyof Operations<paths[P]>[M]
              ]: S extends keyof Responses[P][M]
                ? Same<
                    Output<Responses[P][M][S]>,
                    Json<Operations<paths[P]>[M][S]>
                  > extends true
                  ? never
                  : `${M & string} ${P} ${S & number}`
                : `${M & string} ${P} ${S & number}`
            }[keyof Operations<paths[P]>[M]]
          : `${M & string} ${P}`
      }[keyof Operations<paths[P]>]
    : P
}[keyof paths]

type ExtraComponents = Exclude<keyof Generated, keyof Schemas>
type ExtraRoutes = Exclude<keyof Responses, keyof paths>

const componentsAgree: [ComponentMismatch] extends [never]
  ? true
  : ComponentMismatch = true
const responsesAgree: [ResponseMismatch] extends [never]
  ? true
  : ResponseMismatch = true
const nothingExtra: [ExtraComponents, ExtraRoutes] extends [never, never]
  ? true
  : [ExtraComponents, ExtraRoutes] = true

describe("generated zod schemas", () => {
  it("describe exactly the generated TypeScript types", () => {
    expect([componentsAgree, responsesAgree, nothingExtra]).toEqual([
      true,
      true,
      true,
    ])
  })

  it("give every operation a schema for every documented status", () => {
    for (const [route, operations] of Object.entries(responseSchemas)) {
      const entries = Object.entries(operations)
      expect(entries.length, route).toBeGreaterThan(0)
      for (const [method, statuses] of entries) {
        expect(
          Object.keys(statuses as Record<string, unknown>).length,
          `${method} ${route}`
        ).toBeGreaterThan(0)
      }
    }
    expect(responseSchemas["/me"].get[200]).toBe(componentSchemas.Principal)
  })
})

// @vitest-environment node
import { describe, expect, it } from "vitest"
import * as z from "zod/mini"

import { must } from "@/test/must"

import { zodModule } from "../../scripts/gen-api-zod.mjs"

const document = {
  openapi: "3.0.3",
  paths: {
    "/things/{id}": {
      get: {
        responses: {
          "200": {
            content: {
              "application/json": {
                schema: { $ref: "#/components/schemas/Thing" },
              },
            },
          },
          "204": { description: "Nothing" },
          "404": { $ref: "#/components/responses/NotFound" },
        },
      },
      put: {
        responses: {
          "200": {
            content: {
              "application/json": {
                schema: {
                  type: "array",
                  items: { $ref: "#/components/schemas/Node" },
                },
              },
            },
          },
          "302": { description: "Redirect" },
        },
      },
    },
    "/images": {
      get: {
        responses: {
          "200": {
            content: {
              "image/png": { schema: { type: "string", format: "binary" } },
            },
          },
        },
      },
    },
  },
  components: {
    schemas: {
      Thing: {
        type: "object",
        additionalProperties: false,
        required: ["id", "kind", "when", "parent", "tags", "labels"],
        properties: {
          id: { type: "string", format: "uuid" },
          kind: { type: "string", enum: ["a", "b"] },
          state: { type: "string", enum: ["on", "off"], nullable: true },
          when: { type: "string", format: "date-time" },
          parent: {
            allOf: [{ $ref: "#/components/schemas/Node" }],
            nullable: true,
          },
          tags: { type: "array", items: { type: "string" } },
          labels: { type: "object", additionalProperties: { type: "integer" } },
          extra: { type: "object", additionalProperties: true },
          data: { type: "object" },
          value: {},
          only: { type: "boolean", enum: [true] },
          from: { type: "string", default: "now" },
          shape: {
            oneOf: [
              { $ref: "#/components/schemas/Circle" },
              { $ref: "#/components/schemas/Square" },
            ],
            discriminator: { propertyName: "kind" },
          },
          either: { anyOf: [{ type: "string" }, { type: "number" }] },
          "odd-name": { type: "string" },
        },
      },
      Node: {
        type: "object",
        additionalProperties: false,
        required: ["name", "children"],
        properties: {
          name: { type: "string" },
          children: {
            type: "array",
            items: { $ref: "#/components/schemas/Node" },
          },
        },
      },
      Circle: {
        type: "object",
        additionalProperties: false,
        required: ["kind", "radius"],
        properties: {
          kind: { type: "string", enum: ["circle"] },
          radius: { type: "number" },
        },
      },
      Square: {
        type: "object",
        additionalProperties: false,
        required: ["kind", "side"],
        properties: {
          kind: { type: "string", enum: ["square"] },
          side: { type: "number" },
        },
      },
      Error: {
        type: "object",
        additionalProperties: false,
        required: ["error", "code"],
        properties: { error: { type: "string" }, code: { type: "string" } },
      },
    },
    responses: {
      NotFound: {
        description: "Not found",
        content: {
          "application/json": {
            schema: { $ref: "#/components/schemas/Error" },
          },
        },
      },
    },
  },
}

type Schema = z.ZodMiniType
type Generated = {
  componentSchemas: Record<string, Schema>
  responseSchemas: Record<string, Record<string, Record<number, Schema | null>>>
}

function load(source: string): Generated {
  const body = source
    .replace(/^import .*$/gm, "")
    .replace(/: z\.ZodMiniType<[^\n=]*> =/g, " =")
    .replace(/^export const /gm, "const ")
  // eslint-disable-next-line @typescript-eslint/no-implied-eval -- runs the generated module's source in memory, so the generator's output is tested without writing a file
  const run = new Function(
    "z",
    `${body}\nreturn { componentSchemas, responseSchemas }`
  ) as (zod: typeof z) => Generated
  return run(z)
}

const source = zodModule(document, { header: "/* header */" })
const generated = load(source)
const { Thing, Node } = generated.componentSchemas
const thing = {
  id: "8c1f",
  kind: "a",
  when: "not a date",
  parent: null,
  tags: ["x"],
  labels: { a: 1 },
  from: "now",
}

function accepts(schema: Schema | undefined | null, value: unknown) {
  if (!schema) throw new Error("no schema")
  return schema["~standard"].validate(value) as { issues?: unknown }
}

describe("zodModule", () => {
  it("starts with the header and imports zod/mini", () => {
    expect(
      source.startsWith('/* header */\nimport * as z from "zod/mini"')
    ).toBe(true)
  })

  it("accepts a value with only the required properties, any string format", () => {
    expect(accepts(Thing, thing).issues).toBeUndefined()
  })

  it("rejects an unknown property where additional properties are refused", () => {
    expect(accepts(Thing, { ...thing, surprise: 1 }).issues).toBeDefined()
  })

  it("rejects a missing required property and a wrong type", () => {
    const withoutKind: Record<string, unknown> = { ...thing }
    delete withoutKind.kind
    expect(accepts(Thing, withoutKind).issues).toBeDefined()
    expect(accepts(Thing, { ...thing, tags: [1] }).issues).toBeDefined()
    expect(
      accepts(Thing, { ...thing, labels: { a: "1" } }).issues
    ).toBeDefined()
  })

  it("keeps enums and nullability", () => {
    expect(accepts(Thing, { ...thing, kind: "c" }).issues).toBeDefined()
    expect(accepts(Thing, { ...thing, state: null }).issues).toBeUndefined()
    expect(accepts(Thing, { ...thing, state: "on" }).issues).toBeUndefined()
    expect(accepts(Thing, { ...thing, kind: null }).issues).toBeDefined()
    expect(accepts(Thing, { ...thing, only: true }).issues).toBeUndefined()
    expect(accepts(Thing, { ...thing, only: false }).issues).toBeDefined()
  })

  it("treats a property with a default as required, as openapi-typescript does", () => {
    const withoutFrom: Record<string, unknown> = { ...thing }
    delete withoutFrom.from
    expect(accepts(Thing, withoutFrom).issues).toBeDefined()
  })

  it("rejects an explicit undefined for an optional property", () => {
    expect(accepts(Thing, { ...thing, state: undefined }).issues).toBeDefined()
  })

  it("accepts any members in open objects and any value in an untyped schema", () => {
    const open = {
      ...thing,
      extra: { a: [1] },
      data: { b: null },
      value: [{ c: 1 }],
    }
    expect(accepts(Thing, open).issues).toBeUndefined()
    expect(accepts(Thing, { ...thing, data: [] }).issues).toBeDefined()
  })

  it("accepts each union member and nothing else", () => {
    const circle = { kind: "circle", radius: 1 }
    expect(accepts(Thing, { ...thing, shape: circle }).issues).toBeUndefined()
    expect(
      accepts(Thing, { ...thing, shape: { kind: "square", side: 2 } }).issues
    ).toBeUndefined()
    expect(
      accepts(Thing, { ...thing, shape: { kind: "circle", side: 2 } }).issues
    ).toBeDefined()
    expect(accepts(Thing, { ...thing, either: 3 }).issues).toBeUndefined()
    expect(accepts(Thing, { ...thing, either: false }).issues).toBeDefined()
  })

  it("quotes property names that are not identifiers", () => {
    expect(accepts(Thing, { ...thing, "odd-name": "x" }).issues).toBeUndefined()
    expect(accepts(Thing, { ...thing, "odd-name": 1 }).issues).toBeDefined()
  })

  it("follows recursive references to any depth", () => {
    const tree = {
      name: "a",
      children: [{ name: "b", children: [{ name: "c", children: [] }] }],
    }
    expect(accepts(Node, tree).issues).toBeUndefined()
    const bad = {
      name: "a",
      children: [{ name: "b", children: [{ name: 3, children: [] }] }],
    }
    expect(accepts(Node, bad).issues).toBeDefined()
    expect(accepts(Thing, { ...thing, parent: tree }).issues).toBeUndefined()
  })

  it("maps each operation's statuses to its JSON schema, null without JSON content", () => {
    const thingRoute = must(generated.responseSchemas["/things/{id}"])
    const get = must(thingRoute.get)
    const put = must(thingRoute.put)
    expect(get[200]).toBe(Thing)
    expect(get[204]).toBeNull()
    expect(get[404]).toBe(generated.componentSchemas.Error)
    expect(put[302]).toBeNull()
    expect(
      accepts(put[200], [{ name: "a", children: [] }]).issues
    ).toBeUndefined()
    expect(must(generated.responseSchemas["/images"]?.get)[200]).toBeNull()
  })

  it("refuses references it cannot resolve", () => {
    const broken = {
      paths: {},
      components: { schemas: { A: { $ref: "#/components/schemas/Missing" } } },
    }
    expect(() => zodModule(broken)).toThrow(/Missing/)
    const external = {
      paths: {},
      components: { schemas: { A: { $ref: "other.yaml#/A" } } },
    }
    expect(() => zodModule(external)).toThrow(/unsupported \$ref/)
  })

  it("writes the same module for the same document", () => {
    expect(zodModule(document, { header: "/* header */" })).toBe(source)
  })
})

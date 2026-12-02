import type { Middleware } from "openapi-fetch"
import * as z from "zod/mini"

import { ApiError } from "./errors"
import { loadApiSchemas } from "./schemas"

type Statuses = Readonly<Record<number, z.ZodMiniType | null>>
type Routes = Readonly<Record<string, Readonly<Record<string, Statuses>>>>

async function schemas(): Promise<{ routes: Routes; error: z.ZodMiniType }> {
  const { responseSchemas, componentSchemas } = await loadApiSchemas()
  return { routes: responseSchemas, error: componentSchemas.Error }
}

function report(route: string, status: number, problems: string[]) {
  if (!import.meta.env.DEV) return
  console.warn(`Unexpected response from ${route} (${status})`, problems)
}

function issuePaths(error: z.core.$ZodError): string[] {
  return error.issues.map((issue) => {
    const at = issue.path.map(String).join(".") || "(body)"
    const keys =
      issue.code === "unrecognized_keys" ? ` ${issue.keys.join(",")}` : ""
    return `${at}: ${issue.code}${keys}`
  })
}

export function onlyUnknownMembers(
  issues: readonly z.core.$ZodIssue[]
): boolean {
  return issues.every(
    (issue) =>
      issue.code === "unrecognized_keys" ||
      (issue.code === "invalid_union" && issue.errors.some(onlyUnknownMembers))
  )
}

async function readJson(
  response: Response
): Promise<{ value: unknown } | null> {
  try {
    const text = await response.clone().text()
    return text === "" ? null : { value: JSON.parse(text) }
  } catch {
    return null
  }
}

export const validateResponses: Middleware = {
  async onResponse({ request, response, schemaPath, options }) {
    if (options.parseAs !== "json" || request.method === "HEAD") return
    if (response.status === 204) return
    const { routes, error } = await schemas()
    const route = `${request.method} ${schemaPath}`
    const statuses = routes[schemaPath]?.[request.method.toLowerCase()]
    const schema =
      statuses !== undefined && Object.hasOwn(statuses, response.status)
        ? statuses[response.status]
        : undefined
    if (schema === null) return
    const body = await readJson(response)
    if (!response.ok) {
      if (body === null) return
      const result = z.safeParse(schema ?? error, body.value)
      if (!result.success)
        report(route, response.status, issuePaths(result.error))
      return
    }
    let problems: string[] = []
    if (schema === undefined) problems = ["status not documented"]
    else if (body === null) problems = ["body is not JSON"]
    else {
      const result = z.safeParse(schema, body.value)
      if (!result.success) {
        problems = issuePaths(result.error)
        if (onlyUnknownMembers(result.error.issues)) {
          report(route, response.status, problems)
          problems = []
        }
      }
    }
    if (problems.length === 0) return
    report(route, response.status, problems)
    throw new ApiError(
      response.status,
      "unexpected_response",
      `Unexpected response from ${route}`
    )
  },
}

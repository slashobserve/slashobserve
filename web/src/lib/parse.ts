import * as z from "zod/mini"

export function parseJson<T, F>(
  schema: z.ZodMiniType<T>,
  text: string | null | undefined,
  fallback: F
): T | F {
  if (text === null || text === undefined) return fallback
  let value: unknown
  try {
    value = JSON.parse(text)
  } catch {
    return fallback
  }
  const result = z.safeParse(schema, value)
  return result.success ? result.data : fallback
}

export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null
}

export function validItems<T>(item: z.ZodMiniType<T>) {
  return z.pipe(
    z.array(z.unknown()),
    z.transform((items) =>
      items.flatMap((value) => {
        const result = z.safeParse(item, value)
        return result.success ? [result.data] : []
      })
    )
  )
}

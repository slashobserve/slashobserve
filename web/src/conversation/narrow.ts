export function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value)
}

export function isOneOf<T extends string>(
  options: readonly T[],
  value: unknown
): value is T {
  return options.some((option) => option === value)
}

export function keysOf<K extends string>(record: Record<K, unknown>): K[] {
  return Object.keys(record).filter((key): key is K => key in record)
}

export function noCursor(): string | undefined {
  return undefined
}

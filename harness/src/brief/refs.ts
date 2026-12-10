export type ContextRef = {
  kind: string
  id?: string | null | undefined
  parent_id?: string | null | undefined
  name?: string | null | undefined
  from?: string | null | undefined
  to?: string | null | undefined
}

const contextKinds: Record<string, string> = {
  dashboard: "dashboard",
  panel: "panel",
  observation: "observation",
  saved_search: "saved search",
  datasource: "datasource",
  service: "service",
  time_range: "time range",
  person: "person",
  agent: "agent",
}

export function contextLine(ref: ContextRef): string {
  const kind = contextKinds[ref.kind] ?? ref.kind
  if (ref.kind === "time_range") {
    return `- ${kind} ${ref.from ?? ""} to ${ref.to ?? ""}`
  }
  const name = ref.name ?? ""
  const id = ref.id ?? ""
  const label = name !== "" && name !== id ? `${JSON.stringify(name)} ` : ""
  const parent = ref.parent_id ? ` of ${ref.parent_id}` : ""
  return `- ${kind} ${label}(id ${id}${parent})`
}

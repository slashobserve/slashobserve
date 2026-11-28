export type DiffChange = {
  op: "add" | "remove" | "replace" | "reorder"
  path: string
  from?: unknown
  to?: unknown
}

export type GroupedChange = {
  op: DiffChange["op"]
  field: string
  from?: unknown
  to?: unknown
}

export type DiffGroup = {
  key: string
  kind: "dashboard" | "panel" | "variable"
  label: string
  changes: GroupedChange[]
}

export type TitleMaps = {
  from: Map<string, string>
  to: Map<string, string>
}

function unescapePointer(token: string): string {
  return token.replaceAll("~1", "/").replaceAll("~0", "~")
}

function pointerTokens(path: string): string[] {
  return path.split("/").slice(1).map(unescapePointer)
}

function innermostPanel(
  tokens: string[]
): { id: string; rest: string[] } | undefined {
  let i = 0
  let id: string | undefined
  while (tokens[i] === "panels" && tokens[i + 1] !== undefined) {
    id = tokens[i + 1]
    i += 2
  }
  return id === undefined ? undefined : { id, rest: tokens.slice(i) }
}

const reorderLabels: Record<string, string> = {
  panels: "panel order",
  queries: "query order",
  overrides: "override order",
}

function overrideField(rest: string[]): string | undefined {
  const [area, override] = rest
  const separator = override?.indexOf(":") ?? -1
  if (area !== "overrides" || override === undefined || separator < 0)
    return undefined
  const kind = override.slice(0, separator)
  const value = JSON.stringify(override.slice(separator + 1))
  const field = rest.slice(2).join(".")
  return `override ${kind} ${value}${field === "" ? "" : ` > ${field}`}`
}

function panelField(op: DiffChange["op"], rest: string[]): string {
  const [only] = rest
  const reorder =
    op === "reorder" &&
    rest.length === 1 &&
    only !== undefined &&
    Object.hasOwn(reorderLabels, only)
      ? reorderLabels[only]
      : undefined
  if (reorder !== undefined) return reorder
  return overrideField(rest) ?? rest.join(".")
}

function collectTitles(panels: unknown, titles: Map<string, string>) {
  if (!Array.isArray(panels)) return
  const list: unknown[] = panels
  for (const panel of list) {
    if (typeof panel !== "object" || panel === null) continue
    const id = "id" in panel ? panel.id : undefined
    const title = "title" in panel ? panel.title : undefined
    if (typeof id === "string") {
      titles.set(id, typeof title === "string" ? title : id)
    }
    collectTitles("panels" in panel ? panel.panels : undefined, titles)
  }
}

export function panelTitles(spec: unknown): Map<string, string> {
  const titles = new Map<string, string>()
  if (typeof spec !== "object" || spec === null) return titles
  collectTitles("panels" in spec ? spec.panels : undefined, titles)
  return titles
}

export function groupChanges(
  changes: DiffChange[],
  titles: TitleMaps
): DiffGroup[] {
  const dashboard: DiffGroup = {
    key: "dashboard",
    kind: "dashboard",
    label: "Dashboard settings",
    changes: [],
  }
  const panels = new Map<string, DiffGroup>()
  const variables = new Map<string, DiffGroup>()

  for (const change of changes) {
    const { op, path } = change
    const payload = { from: change.from, to: change.to }
    const tokens = pointerTokens(path)
    const [head, name, ...rest] = tokens
    const panel = innermostPanel(tokens)

    if (path === "") {
      dashboard.changes.push({ op, field: "whole dashboard", ...payload })
    } else if (op === "reorder" && tokens.length === 1 && head === "panels") {
      dashboard.changes.push({ op, field: "panel order", ...payload })
    } else if (
      op === "reorder" &&
      tokens.length === 1 &&
      head === "variables"
    ) {
      dashboard.changes.push({ op, field: "variable order", ...payload })
    } else if (panel !== undefined) {
      let group = panels.get(panel.id)
      if (!group) {
        const title =
          titles.to.get(panel.id) ?? titles.from.get(panel.id) ?? panel.id
        group = {
          key: `panel:${panel.id}`,
          kind: "panel",
          label: `Panel "${title}"`,
          changes: [],
        }
        panels.set(panel.id, group)
      }
      group.changes.push({
        op,
        field: panelField(op, panel.rest),
        ...payload,
      })
    } else if (head === "variables" && name !== undefined) {
      let group = variables.get(name)
      if (!group) {
        group = {
          key: `variable:${name}`,
          kind: "variable",
          label: `Variable "${name}"`,
          changes: [],
        }
        variables.set(name, group)
      }
      group.changes.push({ op, field: rest.join("."), ...payload })
    } else {
      dashboard.changes.push({ op, field: tokens.join("."), ...payload })
    }
  }

  const inToOrder = [...titles.to.keys()].flatMap((id) => panels.get(id) ?? [])
  const removed = [...panels.entries()]
    .filter(([id]) => !titles.to.has(id))
    .map(([, group]) => group)

  return [
    ...(dashboard.changes.length > 0 ? [dashboard] : []),
    ...inToOrder,
    ...removed,
    ...variables.values(),
  ]
}

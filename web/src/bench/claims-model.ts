import type { components } from "@/api/schema.gen"

type Finding = components["schemas"]["Finding"]
type NotChecked = components["schemas"]["FindingNotChecked"]
type CheckedDatasource = components["schemas"]["FindingCheckedDatasource"]

export type EvidenceItem = {
  id: string
  label: string
  title: string
  from: string
  to: string
  own: boolean
}

function evidenceNumber(id: string): number | null {
  const match = /^evidence-([0-9]+)$/.exec(id)
  return match === null ? null : Number(match[1])
}

export function evidenceItems(
  finding: Pick<Finding, "evidence" | "evidence_windows" | "from" | "to">
): EvidenceItem[] {
  return finding.evidence.map((panel, index) => {
    const id = typeof panel.id === "string" ? panel.id : `evidence-${index + 1}`
    const title = typeof panel.title === "string" ? panel.title : ""
    const window = finding.evidence_windows?.find(
      (item) => item.panel_id === id
    )
    return {
      id,
      label: `E${evidenceNumber(id) ?? index + 1}`,
      title: title === "" ? `Evidence ${index + 1}` : title,
      from: window?.from ?? finding.from,
      to: window?.to ?? finding.to,
      own: window?.own ?? false,
    }
  })
}

const reasonWords: Record<NotChecked["reason"], string> = {
  unreachable: "unreachable",
  no_access: "no access",
  no_match: "nothing matched",
  timed_out: "timed out",
  out_of_scope: "outside the question",
  not_a_source: "holds nothing about this",
}

export function notCheckedText(
  item: NotChecked,
  names: ReadonlyMap<string, string>
): string {
  const name =
    item.datasource !== null && item.name === item.datasource
      ? (names.get(item.datasource) ?? item.name)
      : item.name
  const reason = reasonWords[item.reason]
  return item.note === null
    ? `${name} (${reason})`
    : `${name} (${reason}: ${item.note})`
}

export function datasourceNames(
  finding: {
    checked_datasources?: readonly CheckedDatasource[] | undefined
    not_checked?: readonly NotChecked[] | undefined
  },
  fallback: ReadonlyMap<string, string> = new Map()
): ReadonlyMap<string, string> {
  const names = new Map(fallback)
  for (const item of finding.checked_datasources ?? []) {
    if (item.name !== null) names.set(item.uid, item.name)
  }
  for (const item of finding.not_checked ?? []) {
    if (item.datasource !== null && typeof item.datasource_name === "string")
      names.set(item.datasource, item.datasource_name)
  }
  return names
}

export function checkedText(
  uids: readonly string[],
  names: ReadonlyMap<string, string>
): string {
  return uids.map((uid) => names.get(uid) ?? uid).join(", ")
}

export function refusedText(count: number): string | null {
  if (count <= 0) return null
  return `${count} ${count === 1 ? "read was" : "reads were"} refused at the call limit, so counts may be partial.`
}

export function strengthText(
  finding: Pick<Finding, "strength" | "confidence">
): string | null {
  const reads = finding.strength
  if (reads === null || reads === undefined) return null
  if (reads === 0) return "Not confirmed by any read"
  return `Confirmed by ${reads} ${reads === 1 ? "read" : "reads"}`
}

export function claimEvidenceLabel(
  id: string,
  items: readonly EvidenceItem[]
): string {
  return items.find((item) => item.id === id)?.label ?? id
}

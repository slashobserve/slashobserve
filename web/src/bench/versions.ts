import type { components } from "@/api/schema.gen"
import { describeRange } from "@/lib/time"

type RunVersion = components["schemas"]["RunVersion"]
type Claim = components["schemas"]["FindingClaim"]

function dayKey(at: Date, zone: string | undefined): string {
  return new Intl.DateTimeFormat("en-CA", {
    timeZone: zone,
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
  }).format(at)
}

export function dayWord(iso: string, now: Date, zone?: string): string {
  const at = new Date(iso)
  const day = dayKey(at, zone)
  if (day === dayKey(now, zone)) return "Today"
  const yesterday = new Date(now.getTime() - 86_400_000)
  if (day === dayKey(yesterday, zone)) return "Yesterday"
  return new Intl.DateTimeFormat("en-GB", {
    timeZone: zone,
    day: "numeric",
    month: "short",
  }).format(at)
}

export function versionText(
  version: Pick<RunVersion, "from" | "to" | "as_of" | "created_at">,
  now: Date,
  zone?: string
): string {
  const day = dayWord(version.created_at, now, zone)
  const window =
    version.from === null || version.to === null
      ? "no window"
      : describeRange(version.from, version.to, [], zone)
  return version.as_of === null
    ? `${day} · ${window}`
    : `${day} · ${window}, replayed`
}

export type ClaimRow = {
  before: Claim | null
  after: Claim | null
  moved: boolean
}

function figureValues(claim: Claim | null): string {
  if (claim === null) return ""
  return claim.figures
    .map(
      (figure) => `${figure.quantity ?? ""}=${figure.value}${figure.unit ?? ""}`
    )
    .join("|")
}

export function compareClaims(
  before: readonly Claim[],
  after: readonly Claim[]
): ClaimRow[] {
  const rows: ClaimRow[] = []
  const length = Math.max(before.length, after.length)
  for (let index = 0; index < length; index += 1) {
    const left = before[index] ?? null
    const right = after[index] ?? null
    rows.push({
      before: left,
      after: right,
      moved:
        left === null ||
        right === null ||
        figureValues(left) !== figureValues(right),
    })
  }
  return rows
}

export function movedCountText(rows: readonly ClaimRow[]): string {
  const moved = rows.filter((row) => row.moved).length
  if (moved === 0) return "No claim's numbers moved."
  return moved === 1
    ? "1 claim's numbers moved."
    : `${moved} claims' numbers moved.`
}

const dayMs = 86_400_000

export function sameWindowDayBefore(
  version: Pick<RunVersion, "from" | "to">
): { from: string; to: string } | null {
  if (version.from === null || version.to === null) return null
  const from = new Date(version.from).getTime()
  const to = new Date(version.to).getTime()
  if (Number.isNaN(from) || Number.isNaN(to)) return null
  return { from: String(from - dayMs), to: String(to - dayMs) }
}

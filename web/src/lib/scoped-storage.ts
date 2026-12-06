import { signedInPrincipalId } from "@/lib/auth"
import { slug } from "@/lib/workspace-base"

const unscopedKeys = [
  "slashobserve-recent-dashboards",
  "slashobserve-recent-observations",
  "slashobserve-prompt-history",
  "slashobserve-ask-history-logs",
  "slashobserve-ask-history-traces",
  "slashobserve-ask-history-metrics",
]

let cleared = false

export function clearUnscopedHistory() {
  try {
    for (const key of unscopedKeys) localStorage.removeItem(key)
  } catch {
    return
  }
}

export function scopedKey(name: string): string | null {
  const id = signedInPrincipalId()
  if (id === undefined) return null
  if (!cleared) {
    cleared = true
    clearUnscopedHistory()
  }
  return slug === "" ? `${name}:${id}` : `${name}:${slug}:${id}`
}

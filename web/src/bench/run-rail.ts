import { useRailStore } from "./rail-store"

export type RunRailTab = "evidence" | "ledger"

export function openRailTab(tab: RunRailTab, runId?: string): void {
  if (runId !== undefined) useRailStore.getState().pick(runId, null)
  // The rail store on main has no tabs; the tabbed rail reads `tab`, so this
  // asks for one through setState without naming a field the store lacks.
  const opened = { closed: false, tab }
  useRailStore.setState(opened)
}

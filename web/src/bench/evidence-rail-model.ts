import { panelWidth } from "@/components/dock/card-width"
import { sidebarCollapsedWidth } from "@/shell/sidebar-width"
import { isDataPanel, isPanelQuery, type DataPanel, type Panel } from "@/spec"

import { evidenceElementId } from "./run-record"

const chatColumnWidth = 760
const pageGutters = 48

export const railContentWidth =
  chatColumnWidth + pageGutters + panelWidth.initial

export function shownSidebarWidth(sidebar: {
  width: number
  collapsed: boolean
  folded: boolean
}): number {
  return sidebar.collapsed || sidebar.folded
    ? sidebarCollapsedWidth
    : sidebar.width
}

export function railDocks(viewport: number, sidebar: number): boolean {
  return viewport - sidebar >= railContentWidth
}

export type RailRun = { id: string; evidence: number }

export function railRun<T extends RailRun>(
  runs: readonly T[],
  picked: string | null
): T | null {
  const withEvidence = runs.filter((run) => run.evidence > 0)
  return (
    withEvidence.find((run) => run.id === picked) ?? withEvidence.at(-1) ?? null
  )
}

export function railFigureId(requestId: string, evidenceId: string): string {
  return `rail-${evidenceElementId(requestId, evidenceId)}`
}

export function firstQueryText(panel: Panel): string | null {
  if (!isDataPanel(panel)) return null
  const query = panel.queries.find(
    (entry) => isPanelQuery(entry) && entry.hide !== true
  )
  if (query === undefined || !isPanelQuery(query)) return null
  return query.query.trim() === "" ? null : query.query
}

export function evidenceDataPanel(
  panels: readonly Panel[],
  evidenceId: string
): DataPanel | null {
  const panel = panels.find((entry) => entry.id === evidenceId)
  return panel !== undefined && isDataPanel(panel) ? panel : null
}

export function slotPanel(
  panel: DataPanel,
  slot: { id: string; y: number; title: string }
): DataPanel {
  return {
    ...panel,
    id: slot.id,
    title: slot.title,
    gridPos: { x: 0, y: slot.y, w: 24, h: panel.gridPos.h },
  }
}

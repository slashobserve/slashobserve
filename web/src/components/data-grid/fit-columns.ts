import type { GridApi } from "ag-grid-community"

type FitApi = Pick<
  GridApi,
  "autoSizeAllColumns" | "getColumns" | "sizeColumnsToFit" | "isDestroyed"
>

export function fitColumnsToContent(api: FitApi, available: number) {
  if (api.isDestroyed() || available <= 0) return
  api.autoSizeAllColumns()
  const total = (api.getColumns() ?? []).reduce(
    (sum, column) => sum + column.getActualWidth(),
    0
  )
  if (total < available) api.sizeColumnsToFit(available)
}

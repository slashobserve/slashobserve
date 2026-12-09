# Tables

- Workspace tables use `DataGrid`, and panel tables, nested tables and legends use `PanelGrid`; only this folder imports AG Grid Community, and ESLint rejects every other table.
- A table that pages passes the `Pager` (`src/components/pager.tsx`) as `pager`, which `DataGrid` draws in one footer below the rows and leaves out of the height it fills.
- Below 899 px each row is a full-width card with the headers kept at zero height for screen readers, so nothing scrolls sideways on a phone.
- A grid is one Tab stop: Tab and Shift+Tab leave it (`handleCellKey`, `tabToNextCell`), arrows move inside, Enter enters a cell's controls and Escape returns, and focus comes back to the last cell (`focusEntryCell`).
- A plain-text cell or column header truncates through `TruncatedText`, which shows a `title` only while cut.
- Column sizing lives in `columnSizing` (`layout.ts`): an `action` column pins to the right at a fixed width, and a `status` column never goes under `statusMinWidth`.
- `useOverflowCue` marks the grid `data-overflowing` while it scrolls sideways, which draws the pinned column's border.
- `useRowsMeasured` keeps an `autoHeight` grid hidden until no cell's content (its height or scroll height) is taller than its row.
- `useRemeasureRows` resets the row heights after the first data, after each data update and when the width or the fonts change, so an `autoHeight` row never stays at the 40px estimate.
- `PanelGrid` fits columns to their content through `fitColumnsToContent`, which does nothing while the width is unknown.

# Tables

- Workspace tables use `DataGrid`, and panel tables, nested tables and legends use `PanelGrid`; only this folder imports AG Grid Community, and ESLint rejects every other table.
- Below 899 px each row is a full-width card with the headers kept at zero height for screen readers, so nothing scrolls sideways on a phone.
- A grid is one Tab stop: Tab and Shift+Tab leave it (`handleCellKey`, `tabToNextCell`), arrows move inside, Enter enters a cell's controls and Escape returns, and focus comes back to the last cell (`focusEntryCell`).
- A plain-text cell truncates through `TruncatedText`, which shows a `title` only while cut.

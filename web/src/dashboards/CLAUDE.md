# Dashboards

- Dashboard address keys are parsed only by `search.ts`, including the viewing keys (`kiosk`, `cycle`, `interval`, `viewPanel`, `inspect`, `inspectTab`).
- Panel data and variable values go through a `PanelSource` (`panel-source.ts`): a saved version, an agent build, a proposal's head revision or a public link; finding evidence uses `EvidencePanel` with its own query instead.
- Panel data requests go through `panelRequestLimiter` (`limiter.ts`, 4 concurrent, one fewer for each `reserve()` held, as the live tail does), so a write always finds a free connection under the proxy's 8 in-flight requests per principal.
- Every panel data request sends an explicit `var-` value for each declared variable, resolved by `variables.ts`.
- Panels refresh only within 200 px of the viewport (`useInView`), and a dashboard's changes arrive on its own event stream (`useDashboardEvents`), which only invalidates query keys.
- A link resolved from a Spec renders through `anchorProps` (`dashboard-links.tsx`), which puts a root-relative address under the workspace base; the text panel's Markdown links do the same through `MarkdownLink`.
- `fitLayout` (`fit-layout.ts`) reflows the view from each renderer's `minWidth` and never writes `gridPos`; the web never decides a freeze.
- The layout session (`edit/layout-store.ts`, `ensure`) shows the saved layout and `UnsavedBar` saves it; `PanelToolbar` and the panel menu call the same helpers in `panel-actions.ts`.
- A shortcut's panel comes only from the hovered panel store (`src/shortcuts/hovered-panel.ts`), then the focused panel.
- A shared hook that writes the address takes a writer (`useVariables`' `setUrlVars`), because `useSetDashboardSearch` navigates from the dashboard route and the public page has its own.
- Arranging the grid is the one motion exception: the dragged panel, its placeholder and its neighbours slide with `transform` over `--duration-panel`, under `motion-safe:`.
- A new panel fades in once through `DashboardGrid`'s `newPanelIds`, on the frame's opacity only, never on a chart.

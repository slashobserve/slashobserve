# Frontend conventions

Area rules load with their files: `src/panels/CLAUDE.md` (renderers, transforms, colors, canvas, actions), `src/dashboards/CLAUDE.md` (panel data, variables, layout, address keys) and `src/components/data-grid/CLAUDE.md` (tables).
UI work follows `web/DESIGN.md`, and Playwright specs in `web/e2e` follow `e2e/CLAUDE.md`.

## Tooling

- tsconfig (`strict`, `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`) and ESLint `strictTypeChecked` reject `as` and `!` outside tests.
  Narrow with `isRecord`, `isOneOf` and `keysOf` (`@/lib/parse`) or zod; tests take a value that must exist through `must()` (`@/test/must`); an unavoidable cast is one `eslint-disable-next-line` that states the constraint.
- ESLint (`eslint.config.js`) also rejects raw HTML sinks, a native `<select>` or `<table>`, AG Grid imports outside `src/components/data-grid/`, any `ag-grid-enterprise`, a `/api/v1` string outside `src/lib/workspace-base.ts` and `src/lib/auth.ts`, and `@/lib/time` formatters in panels; knip rejects unused files, exports and dependencies.
- `src/source-rules.test.ts` holds five rules: the app imports the Spec only from `@/spec`, never by a deep alias or a relative path, so the 1.3 MB ajv validator loads only through `useSpecValidator()` or `loadSpecValidator()` (test files are not scanned, so the Spec and editor tests import `@/spec/validate` directly); `src/spec` imports nothing from the app, because it becomes `@slashobserve/spec`; no component shares its module name with a `.ts` file, because TypeScript then checks only the `.ts` one; text from 10 to 13 px uses the theme sizes `text-10`, `text-11`, `text-13` and `text-xs`, never an arbitrary `text-[13px]`, because their line heights keep the text centred in a control.
- Generated files are committed, never edited: `src/routeTree.gen.ts` (Vite plugin), `src/spec/*.gen.ts` and `src/api/schema*.gen.ts` (`make generate`), and the favicons (`bun run icons:generate`).
- Components in `src/components/ui` are our own, built on `@base-ui/react` or plain HTML where Base UI has none.
  Keep only the variants, sizes and props in use.
  Style them by the same rules: controls `rounded-control h-8`, popups `border border-border` with no shadow, ring or blur, no pill badges, focus a solid 2px `ring-ring`, and `cn` only from `@/lib/utils`.
- A route's `pendingComponent` is its own small module, because the router keeps it in the entry chunk.
- Vendor code goes to the named-package `vendor` group in `vite.config.ts`, never a catch-all group; the `grid` group keeps a lower priority than `vendor`, or every chunk loads AG Grid.
- The logo is only `Wordmark` and `Mark` (`src/components/brand/`); never type a styled "/observe" elsewhere.

## Data and trust

- Server data goes through TanStack Query with keys only from `src/api/keys.ts`, the client `api` (`src/api/client.ts`) and `unwrap`.
- `validateResponses` checks responses against the generated zod schemas: a mismatch throws `ApiError` `unexpected_response`, naming the route and never the data.
  A member the document does not declare is only reported in development and passed through, so a tab left open across a server upgrade keeps working; fixtures stay strict.
- Every other boundary (storage, `postMessage`, address parameters, streams) parses with zod through `parseJson`, `validItems` or `parsePayload` (`src/lib/parse.ts`) and falls back to the reader's default; `parsePayload` also drops undeclared members.
- Test fakes match the API document: build them with `fixture` or `completing` (`src/test/api-fixtures.ts`), never loosen a schema.
- Zustand holds UI-only state; never copy server data into a store, and events only invalidate query keys.
- The browser never calls a datasource: query lint comes only from `POST /api/v1/datasources/{uid}/lint`, and codemirror-promql never gets a `remote`.
- The browser never computes version diffs; it groups the server's `Diff` with `groupChanges`.
- A new API key or public link address lives only in its create form's state (mutation `gcTime: 0`), never in the query cache or storage; key snippets reference `OBSERVE_TOKEN`.
- Import JSON never enters a query key, the address, history state or storage; it lives only in the import page's state.
- HTML reaches the page only through the one sanitizing schema in `src/panels/text/html.tsx`; no LLM-written HTML or JS is ever rendered.
- A person's comment renders Markdown through `commentRehypePlugins` (no raw HTML); an agent's comment renders only backtick code spans, and an agent's finding (`AnswerMarkdown`) turns every image into a link, so no image an agent chose loads.
- Who made a change is the server's `actor.label` and `actor.client`; `src/lib/origin.ts` adds only the words Web, CLI and API.
- `Composer` (`src/conversation/composer.tsx`) is the one place a person writes to an agent or a thread; chat, Home and Ask, dashboard chat, comments and the activity feed mount it with a `Place`.
  `deliveryGate` (`delivery.ts`) is the one rule for when it may send to an agent and `planSend` (`send-plan.ts`) the one for what a send does; Agent Studio's `DescribeComposer` shares only its frame (`composer-parts.tsx`) and `deliveryGate`, because a draft starts no run.
- The model picker is the composer's `ModelControl`; its choice (`useModelChoice`, stored under `scopedKey`) is a catalogue model id and an effort that model takes, sent as `model` and `effort` through `sentChoice` and never a provider, address or key (`conversation/models.test.ts`).
  Settings > Agents and models (`src/settings/models/`) is where an Admin adds providers, and a stored key shows only as `key_set`, never read back.
- A saved agent's actions come from the server's `allowed_actions` (`mayDo` in `src/studio/state.tsx`), never from its state; a draft from Describe writes nothing until Save.
- `src/observe/request-actions.tsx` is the only place Cancel, Stop and Continue render, from `allowed_actions`, `can_cancel`, `state` and `result_kind`; the browser never derives them from other fields.
- Every build read goes through `readBuild` (`src/observe/build.ts`), which treats a 404 `not_found` as a finished run when `buildBecameVersion` says the build is becoming a version or a proposal.
- `runPage` (`src/observe/run-page.ts`) is the one place that decides where a run's page goes as the run moves, from `state`, `result_kind` and where the viewer is; every automatic navigation tied to a run goes through `useRunPageMove`, never an effect of its own.
  A run that ends in a proposal stays on, or goes to, its chat, where the requester applies it; nothing opens the dashboard until it is applied.
- Shell pages read activity only through `useActivitySubscription` on the shell's one stream (`src/live/activity-stream.tsx`), never an EventSource of their own.
- Keep long-lived streams per page few, because HTTP/1.1 allows 6 connections per origin.
  A shell page has the shell's activity stream and at most one stream of its own (the logs live tail or the audit log's follow); a dashboard has only its own event stream.
  The live tail holds `panelRequestLimiter.reserve()` while its stream is open, so a write still finds a connection.
  The shell stream closes while the tab is hidden, the dashboard stream and the live tail after 15 seconds hidden, and the audit follow stays open until it is switched off.
- Pins change only through `usePinMutation`.
- `src/shortcuts/chords.ts` is the one list of key bindings (`chords.test.ts` keeps their sequences unique).

## Workspaces and routes

- `src/lib/workspace-base.ts` reads the workspace base (`/w/<slug>`, empty at the root) once from the address and is the one source of it: the router's `basepath`, `api` and every raw API path (`apiBase`), a copied address (`appUrl`), a router path in a plain `href` or `window.open` (`appPath`), a server address turned into a router path (`routerPath`), a root-relative link from stored text or a Spec (`inWorkspace`), and the `localStorage` key of a remembered value that belongs to a workspace (`workspaceKey`).
  `scopedKey` (`src/lib/scoped-storage.ts`) adds the person; only layout and theme preferences stay shared, except right panel widths, which are per person, and recents and prompt history never reach the server.
  At the root they add nothing, so single mode keeps today's paths and keys.
- Install-scope operations answer 404 under a base, so they use `installApi` (the root client), and sign-in and sign-out use `lib/auth.ts`: the workspace list, Manage workspaces and its members page, the People page's deactivate, reactivate, remove and sign out everywhere, the CLI sign-in page, the consent page's reads and deny, and the Admins the not-a-member page names.
  `people/install-calls.test.tsx` and `workspaces/install-calls.test.tsx` hold the split.
- In multi mode the People page offers a workspace Admin only **Remove from workspace** (`DELETE /users/{id}/membership` through `api`); install actions show only for a principal with `install_admin`, which `usePeopleScope` (`src/people/person-lifecycle.ts`) reads with `workspace_mode` and the base.
- The workspace switcher (`src/shell/workspace-switcher.tsx`) lists `/me/workspaces` through `installApi` and opens each workspace with a real link, a document navigation, because the base is read once per page load and the router cannot move between bases; in single mode it is only the name.
- Manage workspaces (`_signedIn/workspaces/`) shows only for an install Admin and reads everything through `installApi`; a 403 or 404 from `GET /workspaces` shows "Only install Admins manage workspaces", so the server alone decides, and its back link opens the workspace in `?from=`, which the switcher sets.
- `_authed` only checks the session: at the root through `/api/v1/auth/session`, under a base through the workspace's `/me`; a 404 there, or no role at the root, throws `OutsideWorkspace`, which the root error component renders as "<name> is suspended" when `/me/workspaces` lists the base's slug as suspended, else as "Workspace not found" or "You are not a member of any workspace".
  Its sign-in redirect keeps the base in `return_to`, and `/login` reloads the document only for a `return_to` under another base (`leavesBase`).
- `_signedIn` holds the pages that need a session but no workspace role (consent, CLI sign-in, Manage workspaces): it only sends a signed-out visitor to `/login` with `return_to`.
  The consent page reads at the root under any base, because a connection request belongs to the install until its workspace is chosen; it shows the workspace the request names, or in multi mode a picker of the person's active workspaces, reads the role and `replaces_grant` through that workspace's base (`apiFor`), approves there and denies at the root.
- Every page renders inside `_authed/_shell` except the dashboard (`_authed/d/$dashboardId`), the build (`_authed/b/$requestId`) and the `_signedIn` pages; a shell route declares `staticData.crumbs`, sets its title with `useDocumentTitle` and never renders `<main>`.
- Every dashboard link comes from `src/lib/links.ts`, whose `slugOf` matches Go's `links.Slug`; the old `/dashboards`, `/folders`, `/observe` and `/builds` routes only redirect.
- `/connect/$requestId` navigates to the server's `redirect_to` and never stores it; `/cli-login/$requestId` navigates only to an `http` loopback `redirect_to` (`loopbackUrl`) and never stores it.
- `/p/$token` sits outside `_authed`, requests only `/api/v1/public/`, renders `PublicPanel` (never `PanelContainer`, whose menu calls the signed-in API) and keeps only `from`, `to`, `refresh` and `var-` search keys.
- A chat with `read_only` or `redacted` shows no composer, loads no dashboard history and offers no build action.
- Every right panel is a `DockPanel` (`SidePanel` wraps one) whose `size` names its kind: its width comes only from `usePanelWidth` (`src/components/dock/panel-width.ts`), from 360 px to 60% of the area beside the sidebar unless the kind passes its own bounds, remembered per kind and person.
- The observation page (`src/observations/observation-page.tsx`) is the discussion in the centre (`DiscussionFeed` with `layout="page"`, its composer in `ComposerDock`) and the observation document in the right panel (`ObservationPanel`); the toggle in the top row and a block named in the discussion show the panel, and the block editor, Inspect, Move and the RCA panel hide it while they are open.
- Side panels are `SidePanel` columns, never dialogs or sheets; there are two sheets, the dashboard's narrow-screen "Controls" and the chat page's evidence sheet (`src/bench/evidence-sheet.tsx`), only under the 900 px phone breakpoint.
  The chat page's evidence rail (`src/bench/evidence-rail.tsx`) docks only while `railDocks` says the 760 px chat column still fits beside it; History, the prompt panel, the share panel and the rail's own add panels hide it while open, without unmounting it, because the add panels live in its tree.
  Where it cannot dock and the window is wider than the phone breakpoint, the top bar's Evidence button summons the same panel as a side panel; under that breakpoint the phone sheet opens from the card's buttons.
  Where it does not dock, evidence stays inline under each answer, and on a phone the rail's tabs open in the evidence sheet from a citation chip, the "Evidence N" buttons and `useRailStore.getState().openTab`.
  Home and the Ask page render one start page, `ChatHome` (`src/chat/chat-home.tsx`); Home adds only its crumb, **New observation** and its lists below the recent chats.
  Its signals rail (`src/bench/start-rail.tsx`) docks by the same `railDocks` rule and hides while History, the prompt panel or Home's New observation panel is open.
- A thread (`src/chat/thread/`) is one `ThreadView` in three placements: the 520 px `ThreadPane` beside a plain chat at `/chats/$chatId/t/$threadId` (Thread and Evidence tabs, expand to `?view=page`), the centre page (back button in `TopRowLead`, then status line, title, Thread, Steps and Evidence tabs) for `?view=page` and `/agents/saved/$savedAgentId/runs/$threadId`, and on a phone its own page.
  Stop, Resolve and Re-run come from `threadActions` over the run's `allowed_actions` and `can_cancel`; a follow-up sent while the run works goes to `PUT /chats/{id}/queued-turn` with `thread_id` and shows "Queued: starts when this step ends" from the PUT answer held in the query cache (`chatKeys.threadQueued`), because no read returns a thread's queued turn; in a shared chat a reply's own `run.status` drives that line.
  `chats/$chatId` is a layout route that owns `ChatPage`, so the pane opens and closes without remounting the chat.
- Inspect (`src/inspect/`) sends no request of its own; it reads what `PanelContainer` publishes.
- Panel PNGs use `html-to-image`, loaded only by the dynamic import in `src/inspect/png.ts`.
- A lazy module that fails to load offers "Reload page", never "Retry", because the browser caches the failed fetch.

## Design

- Tokens live only in `src/index.css`, in light and dark; `--chrome` is for the sidebar and app edge only.
- Radii are `rounded-chip` (chips, tags), `rounded-control` (controls) and `rounded-card` (cards, panels), squircles through the one `corner-shape` rule in `src/index.css`; `rounded-full` stays round.
- `narrow` and the phone `matchMedia` queries use the one 900 px breakpoint.
- The theme is `localStorage` `slashobserve-theme`, applied before first paint by `public/theme-init.js`.
- Dropdowns are the Base UI `Select` (`src/components/ui/select.tsx`), or `Combobox` for long lists; a browser spec clicks the `combobox` then the `option`, never `selectOption`.
- Pages use `PageHeader`, `FilterToolbar`, `StatusLabel`, `RelativeTime`, `EmptyState` and `LoadProblem`; a filtered empty is one "No <things> match these filters." line with "Clear filters".
- Motion follows `web/DESIGN.md`: name the property (never `transition-all` or a bare `duration-*`), animate only `transform`, `opacity` and a fold's height, keep it under `motion-safe:`, and never animate charts or data.

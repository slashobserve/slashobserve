# Frontend conventions

Rules for `web/`.
Area rules load with their files: `src/panels/CLAUDE.md` (renderers, transforms, colors, canvas, actions), `src/dashboards/CLAUDE.md` (panel data, variables, layout, address keys) and `src/components/data-grid/CLAUDE.md` (tables).
UI work follows `web/DESIGN.md`, the design system.
Playwright specs in `web/e2e` follow `e2e/CLAUDE.md`.

## Tooling

- Bun is the only package manager and runtime (`web/bunfig.toml` forces it); Node and pnpm are not used.
- tsconfig (`strict`, `noUncheckedIndexedAccess`, `exactOptionalPropertyTypes`) and ESLint `strictTypeChecked` reject `as` and `!` outside tests.
  Narrow with `isRecord`, `isOneOf` and `keysOf` (`@/lib/parse`) or zod; tests take a value that must exist through `must()` (`src/panels/must.ts`); an unavoidable cast is one `eslint-disable-next-line` that states the constraint.
- ESLint (`web/eslint.config.js`) also rejects raw HTML sinks, a native `<select>` or `<table>`, AG Grid imports outside `src/components/data-grid/`, any `ag-grid-enterprise`, `buttonVariants()` outside `cn()`, and `@/lib/time` formatters in panels; knip rejects unused files, exports and dependencies.
- A component never shares its module name with a `.ts` file, because TypeScript then checks only the `.ts` one.
- Generated files are committed, never edited: `src/routeTree.gen.ts` (Vite plugin), `src/spec/*.gen.ts` and `src/api/schema*.gen.ts` (`make generate`), and the favicons (`bun run icons:generate`).
- Add shadcn components with `bun x shadcn add <name>` into `src/components/ui`, then restyle before commit: controls `rounded-control h-8`, popups `border border-border` with no shadow, ring or blur, no pill badges, focus a solid 2px `ring-ring`, and `cn` only from `@/lib/utils`.
- A route's `pendingComponent` is its own small module, because the router keeps it in the entry chunk.
- Vendor code goes to the named-package `vendor` group in `vite.config.ts`, never a catch-all group; the `grid` group keeps a lower priority than `vendor`, or every chunk loads AG Grid.
- Import the Spec only from `src/spec/index.ts`, and keep `src/spec` free of app imports (it becomes `@slashobserve/spec`).
- The server's `spec.Parse` is the validator on read; editors load the 1.3 MB ajv validator through `useSpecValidator()` or `loadSpecValidator()`, and only spec and editor tests and `scripts/check-spec-fixtures.mjs` import `src/spec/validate.ts` statically.
- Vitest: `*.test.ts` for pure helpers, `*.test.tsx` under happy-dom for components, and `// @vitest-environment node` for a test that reads disk.
- The logo is only `Wordmark` and `Mark` (`src/components/brand/`); never type a styled "/observe" elsewhere.

## Data and trust

- Server data goes through TanStack Query with keys only from `src/api/keys.ts`, the client `api` (`src/api/client.ts`) and `unwrap`.
- Responses are checked against the generated zod schemas in `validateResponses`; a mismatch throws `ApiError` `unexpected_response`, which names the route and never the data.
  A member the document does not declare is only reported in development and passed through, so a tab left open across a server upgrade that adds a field keeps working; fixtures stay strict.
  The middleware parses a success body once and hands openapi-fetch that value.
- Every other boundary (storage, `postMessage`, address parameters) parses with zod through `parseJson` or `validItems` (`src/lib/parse.ts`) and falls back to the reader's default.
  Stream payloads parse through `parsePayload`, which drops the members the document does not declare, as `validateResponses` passes them, and falls back the same way on any other problem.
- Test fakes match the API document: build them with `fixture` or `completing` (`src/test/api-fixtures.ts`), never loosen a schema.
- Zustand holds UI-only state; never copy server data into a store, and events only invalidate query keys.
- The browser never calls a datasource: query lint comes only from `POST /api/v1/datasources/{uid}/lint`, and codemirror-promql never gets a `remote`.
- The browser never computes version diffs; it groups the server's `Diff` with `groupChanges`.
- A new API key or public link address lives only in its create form's state (mutation `gcTime: 0`), never in the query cache or storage; key snippets reference `OBSERVE_TOKEN`.
- A remembered value that belongs to a workspace takes its `localStorage` key from `workspaceKey` (`src/lib/workspace-base.ts`), which adds the slug under a base, or from `scopedKey` (`src/lib/scoped-storage.ts`) when it also belongs to one person; only layout and theme preferences stay shared; recents and prompt history never reach the server.
- Import JSON never enters a query key, the address, history state or storage; it lives only in the import page's state.
- HTML reaches the page only through the one sanitizing schema in `src/panels/text/html.tsx`; no LLM-written HTML or JS is ever rendered.
- A person's comment renders Markdown through `commentRehypePlugins` (no raw HTML); an agent's comment text renders backtick code spans as code and everything else literally, so links, images and headings never render.
- A finding's Markdown renders through `FindingMarkdown`; an agent's uses `commentRehypePlugins` and turns every image into a link to its source, so no image an agent chose ever loads.
- Who made a change is the server's `actor.label` and `actor.client`; `src/lib/origin.ts` adds only the words Web, CLI and API.
- `src/observe/request-actions.tsx` is the only place Cancel, Stop and Continue render, from `allowed_actions`, `can_cancel`, `state` and `result_kind`; the browser never derives them from other fields.
- Every build read goes through `readBuild` (`src/observe/build.ts`), which treats a 404 `not_found` as a finished run when `buildBecameVersion` says the build is becoming a version or a proposal.
- `runPage` (`src/observe/run-page.ts`) is the one place that decides where a run's page goes as the run moves (its chat, its build page or the saved dashboard with the chat open), from `state`, `result_kind` and where the viewer is; every automatic navigation tied to a run goes through `useRunPageMove`, never an effect of its own.
  A run that ends in a proposal stays on, or goes to, its chat, where the requester applies it; nothing opens the dashboard until it is applied.
- `deliveryGate` (`src/conversation/delivery.ts`) is the one rule for when a composer may send to an agent, and `planSend` (`send-plan.ts`) the one rule for what a send does.
- Shell pages read activity only through `useActivitySubscription` on the shell's one stream (`src/live/activity-stream.tsx`), never an EventSource of their own.
- Keep long-lived streams per page few, because HTTP/1.1 allows 6 connections per origin.
  A shell page has the shell's activity stream and at most one stream of its own (the logs live tail or the audit log's follow); a dashboard has only its own event stream.
  The live tail holds `panelRequestLimiter.reserve()` while its stream is open, so the logs page runs three panel requests at once beside the two streams and a write still finds a connection.
  The shell stream closes while the tab is hidden, the dashboard stream and the live tail after 15 seconds hidden, and the audit follow stays open until it is switched off.
- Pins change only through `usePinMutation`.
- `src/shortcuts/chords.ts` is the one list of key bindings, and `docs/use/keyboard-shortcuts.md` mirrors it.

## Routes and shell

- `src/lib/workspace-base.ts` reads the workspace base (`/w/<slug>`, or empty at the root) once from the address, and is the one source of it: the router's `basepath`, `api` and every raw API path (`apiBase`; ESLint refuses an `/api/v1` string elsewhere, except the root `auth` calls in `lib/auth.ts`), a copied address (`appUrl`), a router path in a plain `href` or `window.open` (`appPath`), a server address turned into a router path (`routerPath`), and a root-relative link from stored text or a Spec (`inWorkspace`, in `MarkdownLink`, `linkParts` and `anchorProps`).
  Install-scope operations answer 404 under a base, so they stay at the root: `installApi` for the People page's deactivate, reactivate, remove and sign out everywhere, for the CLI sign-in page, for the consent page's reads and deny and for the Admins the not-a-member page names, and `lib/auth.ts` for sign-in and sign-out.
  At the root nothing changes, so single mode keeps today's paths and keys.
- In multi mode the People page offers a workspace Admin only **Remove from workspace** (`DELETE /users/{id}/membership` through `api`); the install actions and Sign out everywhere show only for a principal with `install_admin`, which the server sets for every Admin in single mode; `usePeopleScope` (`src/people/person-lifecycle.ts`) decides this from `workspace_mode` and the base, and the workspace's name only words the dialog.
- The workspace switcher (`src/shell/workspace-switcher.tsx`) lists `/me/workspaces` through `installApi` and opens each workspace with a real `<a href="/w/<slug>/">`, a document navigation, because the base is read once per page load and the router cannot move between bases; in single mode it is only the name.
- `_authed` only checks the session: at the root through `/api/v1/auth/session`, under a base through the workspace's `/me`; a 404 there, or no role at the root, throws `OutsideWorkspace`, which the root error component renders as "<name> is suspended" when `/me/workspaces` lists the base's slug as suspended (`src/shell/suspended-workspace.tsx`), else as "Workspace not found" or "You are not a member of any workspace".
  Its sign-in redirect keeps the base in `return_to`, and `/login` reloads the document only for a `return_to` under another base.
- Every page renders inside `_authed/_shell` except the dashboard (`_authed/d/$dashboardId`), the build (`_authed/b/$requestId`), and the consent, CLI sign-in and Manage workspaces pages (`_signedIn/connect/$requestId`, `_signedIn/cli-login/$requestId`, `_signedIn/workspaces/`).
- `_signedIn` holds the pages that need a session but no workspace role: it only sends a signed-out visitor to `/login` with `return_to` and marks the home dashboard checked, as `_authed` does.
  The CLI sign-in page is root-only, so in multi mode a root session without a workspace role still opens it; the consent page reads at the root under any base, because a connection request belongs to the install until its workspace is chosen.
  It shows the workspace the request names, or in multi mode a picker of the person's active workspaces from `/me/workspaces`, reads the role and `replaces_grant` again through that workspace's base, approves through `apiFor` that base and denies at the root.
- Manage workspaces (`_signedIn/workspaces/`) is root-only and reads everything through `installApi`; a 403 or 404 from `GET /workspaces` shows "Only install Admins manage workspaces", so the server alone decides who sees it, and its back link opens the workspace named in `?from=`, which the switcher sets.
- Every dashboard link comes from `src/lib/links.ts`, whose `slugOf` matches Go's `links.Slug`; the old `/dashboards`, `/folders`, `/observe` and `/builds` routes only redirect.
- `/connect/$requestId` navigates to the server's `redirect_to` and never stores it.
- `/cli-login/$requestId` navigates only to an `http` loopback `redirect_to` (`loopbackUrl`) and never stores it.
- `/p/$token` sits outside `_authed`, requests only `/api/v1/public/`, renders `PublicPanel` (never `PanelContainer`, whose menu calls the signed-in API) and keeps only `from`, `to`, `refresh` and `var-` search keys.
- A chat with `read_only` or `redacted` shows no composer, loads no dashboard history and offers no build action.
- A shell route declares `staticData.crumbs`, sets its title with `useDocumentTitle` and never renders `<main>`.
- Side panels are `SidePanel` columns, never dialogs or sheets; there are two sheets, the dashboard's narrow-screen "Controls", mounted once, and the chat page's evidence sheet (`src/bench/evidence-sheet.tsx`), only under the 900 px phone breakpoint, so always below the docking width.
  The chat page's evidence rail (`src/bench/evidence-rail.tsx`) is one of them, docked only while `railDocks` says the 760 px chat column still fits beside it; History, the prompt panel, the share panel and the rail's own add panels hide it while open, so the page shows one column, and below that width, down to a phone, evidence stays inline under each answer.
  On a phone the rail's tabs open in the evidence sheet instead, from a citation chip (the rail's route), the "Evidence N" buttons and `useRailStore.getState().openTab`; the panels that hide the rail hide it without unmounting it, because the add panels live in its tree.
  Home and the Ask page render one start page, `ChatHome` (`src/chat/chat-home.tsx`); Home adds only its crumb, **New observation** and its lists below the recent chats.
  Its signals rail (`src/bench/start-rail.tsx`) docks by the same `railDocks` rule and hides while History, the prompt panel or Home's New observation panel is open; when it does not dock, its moves are listed under the suggestions.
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

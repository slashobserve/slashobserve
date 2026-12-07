# Server assembly

`Run(ctx, extension.Set)` assembles and serves the server; `cmd/slashobserve-server` only dispatches the subcommands and hands over the build version.

- An edition's jobs register before the scheduler starts and its loops stop together with the server; a failing `Configure` or `Start` is logged by code only, never its text.
- A job, mount path or readiness name the server already uses, or a route it already serves, stops startup as `extension_invalid` (`newHandler`).
- A fatal startup error keeps its text only through `described` in `app.go`; never echo a URL setting.
- `app.go` adapts the `ObserveOptions` funcs and interfaces `revisions` takes for the packages it must not import.

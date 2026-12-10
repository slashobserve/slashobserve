# Model providers

The one writer of `model_providers`: an Admin's extra model providers per workspace, and the model list fetched for each, kept in the row's `listed_models`, `listed_at`, `list_failure` and `hidden_models`.
The environment provider has no row, so its list lives in the `workspace_settings` row `model_list.environment`, read and written only through `modellists.LoadEnvironment` and `SaveEnvironment` under `LockEnvironment`; that key is internal (`config.InternalSettingPrefix`), so the settings list and API never show or change it and a new workspace does not copy it.
The `SLASHOBSERVE_LLM_*` provider is never stored and stays every workspace's default.

- Lists are fetched only through the `modellists` queue and the harness, never by the server.
- A key is sealed with `sealed.PurposeModelProviderKey` and opened only by `ProviderSettings` at claim and by `requestOf` in `lists.go` for a list request; no response, log line or audit entry carries it, and `TestAProviderKeyNeverLeavesTheServer` greps for it.
- A base URL is checked at save and again at claim; there is no dial-time or DNS-rebinding guard, because the harness dials the provider itself.
- `Provision` keeps the rows with `provisioned` true in step with the model providers file at each start, in the workspace's own transaction.
  It never touches a row added in the app, refuses a uid or label such a row holds or two entries share, checks each base URL as `Create` does, parks the label of a row it renames so labels may swap or chain, reseals a key only at start, and applies a dropped model even while something names it (one warning at start counts the saved agents and triggers).
  `Update` and `Delete` answer 409 `provisioned` for its rows (`TestAProvisionedKeyNeverLeavesTheServer`).

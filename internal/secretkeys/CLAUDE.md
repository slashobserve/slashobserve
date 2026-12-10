# Workspace secret keys

`Keyring` is the `Sealer` every caller gets: each workspace's data key, sealed by the install key in `workspace_secret_keys`, found from the context's workspace.
Callers hold a `sealed.Sealer`, never a key.

- `Ensure` makes and caches a workspace's active key and must run for every served workspace before anything seals, because `Seal` reads only the cache and never touches the database (callers seal inside their own transactions).
- `Reseal` and `Rotate` re-seal stored secrets, reading the active key inside each table's locked transaction.
- A datasources row is resealed under `sealed.DatasourcePurpose(kind)`: a `query` row under the datasource purpose, an `import` row under the Grafana token purpose and a `tools` row under the MCP source purpose.
- A lookup failure is `sealed.ErrKeyLookup`, never `ErrUnreadable`: callers retry or skip and never record it as lost credentials.
- A new sealed purpose needs an entry in `columns` in `reseal.go`, which `TestEverySealedPurposeIsResealed` holds; a second table or column sealed under an existing purpose needs its own entry by hand, since the test cannot see it.

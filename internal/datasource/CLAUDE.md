# Datasources

- An HTTP datasource builds its client on `datasource.NewHTTPTransport`, never a clone of `http.DefaultTransport`, whose 2 idle connections per host exhaust ephemeral ports under bursts (`TestNewHTTPTransportKeepsConnectionsOfConcurrentCalls`).
- Variable values reach queries only through `internal/datasource/macros`.
- `spec.DatasourceVariableName` is the only parser of a `${name}` datasource reference; the query proxy, not `spec.Parse`, rejects a macro the type lacks (`unknown_macro`).
- `GET /api/v1/datasources` never returns a URL, address, user or secret (`TestTheDatasourceListNamesNoAddressOrCredentialField`); only the Admin-only `GET /datasources/{uid}/config` returns address and login, and no route returns a stored credential.
- App datasources are sealed with `sealed.Key` and managed through `datasourceadmin`, HTTP and CLI only.
- `Registry` holds app datasources, their health cache, generation and retired clients per workspace of the context; file and built-in instances belong to the server, are shared by every workspace and refuse a `Put` of their uid (`ErrServerOwned`), and `AddBuiltIn` refuses a uid any workspace holds (`TestAServerOwnedDatasourceIsOneInstanceInEveryWorkspaceAndNoWorkspaceReplacesIt`).

## Health

- The health `message` is a fixed string chosen by error kind, never the error's text.
- `healthTexts` (`registry.go`) gives each error kind its `message` and `failure_kind`; add a row for a new kind, or it reads as `unknown`.
- A cancelled check (`notTheDatasource`) is `unchecked`, never cached and never logged as unhealthy (`TestACancelledOrPanickingCheck`).
- Datasources never gate `/readyz`: its checks are the database and migrations in `internal/app/app.go`.
- A health probe is a cheap read that proves queries work (Loki asks `vector(1)+vector(1)`, never `/ready`).
- `Registry.Answered` clears only a cached transient failure, never a configuration failure, and only the runner's `upstream` and `RunPage` call it.

## ClickHouse

- Query ClickHouse only as a `readonly = 2` user; the server refuses a user that is not read-only.
- The compose user comes from `clickhouse/testdata/readonly_user.sql`, the same definition the integration tests use.

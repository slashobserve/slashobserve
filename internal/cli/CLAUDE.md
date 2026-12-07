# observe CLI

- The CLI sends its saved key only to the server and workspace it was saved for, and its person token only to the server it was saved for; `observe login` saving another server drops the other one.
- It calls a workspace's operations under its base (`client.base`) and the `x-scope: install` ones at the root (`client.install()`), and a person token only ever at the root.
- `observe skill install` writes only the skill embedded in the CLI, never one fetched from a server.

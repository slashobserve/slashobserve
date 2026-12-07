# Grafana importer

`pkg/grafana` is pure: no network, no database (`TestPackagesKeepTheirImportBoundaries`).

- A Grafana option is converted if the Spec has the field, else silent only if it equals `grafanaDefaults` or is in `cosmeticOptions` with the renderer behaviour that hides it, else reported as a path; nothing is dropped silently.
- A conversion must change what the renderer draws, or the option stays reported.
- When Grafana's default differs from the Spec's, write Grafana's value whenever Grafana has one (stat `wideLayout`).
- Only `decisions` and `excludedOptions` (`exclusions.go`) exclude options, only `propGates` (`fieldprops.go`) gates field props by panel type, and only `actions.go` builds canvas and field actions, validated through a probe Spec dashboard.
- Conformance catalogs hold Grafana option names and values only (Grafana is AGPL-3.0); a file under `<area>/gaps/` fails `TestOptionConformance`, and the frozen `seed.txt` files are never edited.
- After a conversion change run `make golden`, read every changed golden, and name the converter rule in the commit message.

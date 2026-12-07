---
title: Datasources and variables
description: How a dashboard names its datasources, the eight variable types, and how multi-value, All, datasource and ad hoc variables work, with the formats and limits.
---

A datasource is a configured connection to a backend such as Prometheus or Loki, and a dashboard names each one by `uid`.
A variable lets a viewer change what a dashboard's queries use, so one dashboard serves many services or environments without anyone editing the document.
Use a datasource `uid` in every panel, and add variables when viewers need to filter, switch service, or switch environment.
Both are fields of the [ObserveSpec](observespec.md) document.
This page explains how a dashboard names its datasources, the eight variable types, and how multi-value, All, datasource, and ad hoc variables work, with the formats and limits.

For example, a dashboard can offer a `job` dropdown, and the viewer's choice replaces `$job` in every query:

```json
"variables": [
  {
    "name": "job",
    "type": "query",
    "datasource": "prom",
    "query": "label_values(up, job)",
    "multi": true,
    "includeAll": true
  }
],
"panels": [
  {
    "id": "p_up",
    "type": "timeseries",
    "title": "Up by job",
    "gridPos": { "x": 0, "y": 0, "w": 12, "h": 8 },
    "datasource": "prom",
    "queries": [{ "query": "sum by (job) (up{job=~\"$job\"})" }]
  }
]
```

In the example, `prom` is the `uid` of a datasource, and the viewer can select one job, several jobs, or All.

## Datasources

The `uid` of an entry in the [datasources file](../reference/datasources-file.md), or of a datasource that an Admin [added in the app](../connect/datasources-in-the-app.md), is the name a dashboard uses.
A `uid` is up to 40 letters, digits, `_`, or `-`, starting with a letter or digit.
The entry's `type` decides the query language and which macros a query can use.
The `type` is `prometheus`, `clickhouse`, `loki`, `tempo`, `jaeger`, `elasticsearch`, or `opensearch`.

A data panel sets `datasource`, and any of its queries can set its own `datasource` to use a different one.
A `query`, `adhoc`, or `groupby` variable sets `datasource` too.
The server rejects a save with `unknown_datasource` when a `uid` names no configured datasource.
Renaming or removing a `uid` therefore breaks the next save of every dashboard that uses it.

### Check that a datasource is healthy

To check that a datasource is healthy:

1. As an Admin, open the Datasources page.
   Each row shows the datasource's health and, when the datasource is unhealthy, the cause the server knows, such as the HTTP status the datasource answered.
   A line under the cause says what to do: try again in a moment, check the credentials, change a setting, or connect a supported version.
   When the server couldn't classify the failure, the line says only that.
2. Optional: Select **Recheck** on a row to run a fresh check.
3. Optional: In the API, call `GET /api/v1/datasources`.
   The call returns each `uid` with its type, health, and `source`.
   An unhealthy datasource carries `message` and `detail`.
   Each datasource also carries `health_state`: `unchecked`, `healthy`, `failing`, or `rechecking`, as the [States reference](../reference/states.md#datasource-health) lists them.
   A failing or rechecking datasource carries `failure_kind`, so a script or an agent can decide without reading `message`.
   The following table lists the values of `failure_kind`:

   | `failure_kind` | What it means | What to do |
   | --- | --- | --- |
   | `transient` | The datasource didn't answer, timed out, or hit a limit. | Try again later; the server keeps checking. |
   | `credentials` | The datasource refused the saved credentials, or the server can't read them. | Set the credentials again. |
   | `configuration` | The datasource's settings, its user's grants, or the server's settings don't fit. | Change what `message` names, then recheck. |
   | `unsupported` | The datasource runs a version the server doesn't support. | Connect a supported version. |
   | `unknown` | The check failed for a reason the server couldn't classify. | Try again a few times, then report it; nothing says a retry will help. |

   A check that someone canceled, or a caller that left before the check answered, reads `unchecked` with `healthy: false` and no `failure_kind`, and the server doesn't keep that result.
   Each checked datasource carries `latency_ms`, how long its last check took.
   A healthy datasource whose check took 2 seconds or more also carries `slow: true`, so the chat's scope bar can show it as slow before a question waits on it.
   A health check gives up after 5 seconds, so a datasource is either slow or failing, never both.
   `POST /api/v1/datasources/{uid}/recheck` runs a fresh check.

`list_datasources` does the same in MCP and in the built-in agent, `recheck_datasource` does it in MCP, and `observe datasources recheck` does it from the CLI.
The server also tells the agent which datasources are healthy before it starts.
A recheck skips the 10-second cache of health results, and checks of one datasource are at least 2 seconds apart, so a retry loop can't hammer the datasource.

## Variables

A variable gives the viewer a control, and the viewer's selection fills `$name` in the queries.
To add a variable, declare it in `variables` and write `$name`, `${name}`, or `${name:format}` in a query:

1. Pick the type that gives the control you want; the [types table](#variable-types) lists them.
2. Give the variable a `name` that starts with a letter and continues with letters, digits, or `_`, up to 40 characters.
3. Set the fields of its type.
   A `query` variable needs `datasource` and `query`, a `custom` variable needs `options`, and a `constant` variable needs `value`.
4. Use the variable in a query.
   Without a selection, the variable starts at its `default`.

Variable names are unique, and a document has at most 20 variables.
The value in the URL is `var-NAME`, where `NAME` is the variable name, so a link keeps a viewer's selection.
`skipUrlSync: true` keeps the variable out of the address: the dashboard doesn't read the selection from `var-NAME` or write it there, so a shared link doesn't carry it.
The optional `label`, `description`, and `hide` change how the control looks.
`hide: label` drops the name and `hide: variable` drops the control, and neither drops the selection.

### Variables that depend on each other

The server resolves variables in the order you declare them.
A `query` variable's query can use only variables declared before it, so a `service` variable can feed a `route` variable but not the reverse.
A `query` variable's query can't use an `adhoc` variable.
Panel queries can use any variable.
When a viewer changes a variable, the variables whose queries use it reload their values.

### Pick what a variable starts at

With no `default`, a variable starts at a value that depends on its type:

- A `query` or `custom` variable starts at All if it sets `includeAll` and at its first value if not.
- An `interval` variable starts at `$__auto` if it sets `auto` and at its first option if not.
- A `textbox` variable starts at its text, or empty.
- A `datasource` variable starts at the first matching datasource.

## Let viewers pick several values

Set `multi: true` on a `query` or `custom` variable to let the viewer pick several values, and `includeAll: true` to add All.
A `default` can be one value, an array of values for a `multi` variable, or `"$__all"` for All.
The `"$__all"` value needs `includeAll` and is given alone.
A `custom` or `interval` default must be one of its options.

How a selection reaches the query depends on its format.
Write the format in the query, as in `${job:pipe}`, or leave it out, and the server picks a format from where the variable sits.
The following queries work for one value, several values, and All:

- `pod=~"$pod"` in PromQL.
- `{app=~"$app"}` in LogQL.
- `{ resource.service.name =~ "$service" }` in TraceQL.

In SQL, `ServiceName IN ($service)` works for several values.
In a search query string, `service.name:$service` matches any of the selected values.

All becomes the full list of values, formatted the same way, except in the `regex` format, where All becomes `.*`.
Set `allValue` to send your own text for All instead, such as `.*`.
The server uses `allValue` without a format.
[Formats and All](#formats-and-all) has the rest.

## Let viewers allow their own values

Set `allowCustomValue: true` on a `query` or `custom` variable to let the viewer enter a value that isn't in its list.
A `custom` variable refuses a value outside its `options` unless the variable sets `allowCustomValue`.
A `query` variable accepts any value either way.

## Switch a whole dashboard between datasources

A `datasource` variable lets a viewer switch a whole dashboard between datasources of one type, such as a production and a staging Prometheus.
To add one:

1. Declare the variable with `type: "datasource"` and a `datasourceType`: `prometheus`, `clickhouse`, `loki`, `tempo`, `elasticsearch`, or `opensearch`.
   Add `regex` to keep only the `uid` values it matches, and add `default` with a `uid`, never a `${name}`.
2. Write `${name}` as the `datasource` of a panel, of a query, of a `query` variable, of an `adhoc` variable, or of a `groupby` variable.
   The query then runs on the selected datasource, and its macros follow the variable's `datasourceType`.

The form is exactly `${name}`, so `$name` and `${name:format}` aren't datasource references.
A viewer picks exactly one datasource, so the variable has no `multi` or `includeAll`.
The variable lists only datasources of its `datasourceType`, so the same query text runs on whichever datasource the viewer picks.

The following example is `spec/examples/datasource-variable.json` without its title and time range:

```json
"variables": [
  {
    "name": "ds",
    "type": "datasource",
    "datasourceType": "prometheus",
    "default": "prom"
  },
  {
    "name": "job",
    "type": "query",
    "datasource": "${ds}",
    "query": "label_values(up, job)"
  }
],
"panels": [
  {
    "id": "p_up",
    "type": "timeseries",
    "title": "Up by job",
    "gridPos": {
      "x": 0,
      "y": 0,
      "w": 12,
      "h": 8
    },
    "datasource": "${ds}",
    "queries": [
      {
        "query": "sum by (job) (up{job=~\"$job\"})"
      }
    ]
  }
]
```

A `query`, `adhoc`, or `groupby` variable can use `${name}` only when the `datasource` variable is declared before it.
A panel or panel query can use any `datasource` variable.
The save refuses a bad reference with one of these codes:

| Code | Cause |
| --- | --- |
| `unknown_variable` | `${name}` names no variable. |
| `invalid_reference` | `${name}` names another type of variable. |
| `variable_order` | The `datasource` variable is declared later. |

The Datasources page and the datasource filter on the Dashboards page count a dashboard under a datasource variable's `default`.
A datasource variable with no `default` adds nothing to those counts.

`datasourceType` has no `jaeger` value, because the ObserveSpec schema doesn't list Jaeger there yet.
A panel names a [Jaeger](../connect/jaeger.md) datasource by its `uid`.

## Set a minimum step with an interval variable

An `interval` variable can also set how fine a panel's queries are.
To set a minimum step:

1. Declare an `interval` variable with `options` such as `1m` and `5m`.
   Set `auto: true` to add `$__auto`, which chooses a step from the time range.
2. Write `${name}` as the `interval` of a panel or of a query.
   The query's step is then at least the step selected in that variable.

The form is exactly `${name}`, and the variable must be an `interval` variable.
The server rejects an undeclared name as `unknown_variable` and another variable type as `invalid_reference`.
A query's own `interval` wins over the panel's.
`$__interval` in the query follows the step, so a coarser step also widens it.
`$__auto` uses the variable's `autoSteps` and `autoMin`.

A query can also set `intervalFactor`, a whole number from 2 to 10, to multiply its step after the server applies the minimum.
An instant query passes the selected step on as its minimum interval, and the factor doesn't apply to it.

## Ad hoc filters

An `adhoc` variable lets a viewer add key, operator, and value filters to every query on one datasource.
To add ad hoc filters:

1. Declare the variable with `type: "adhoc"` and a `datasource`.
2. Add filters in the control, such as `service = checkout`.
   The filters apply to queries on Prometheus, ClickHouse, Elasticsearch, and OpenSearch datasources.
   They filter Prometheus, Elasticsearch, and OpenSearch queries automatically, and ClickHouse queries only through `$name` or with `applyToAll`.
   A Loki, Tempo, or Jaeger query takes no ad hoc filters.

The operators are `=`, `!=`, `=~`, and `!~`, plus `<` and `>` on ClickHouse, Elasticsearch, and OpenSearch.
The filter picker offers `<` and `>` on ClickHouse only, though a Spec can set them on the others.

How the filters reach the query depends on the datasource:

- On Prometheus, the server adds the filters as label matchers to every selector in every query on that datasource, and a query can't refer to the variable.
  Prometheus can only AND label matchers, so a variable that uses `<`, `>`, or `or` makes its queries fail with an error that names the operator or condition.
- On ClickHouse, a query uses the variable explicitly, as `$name` in a `WHERE` clause such as `AND $name`.
  The variable becomes the filters joined by `AND`, or `1 = 1` when there are none.
  A filter that starts an `or` group opens a new group, so `a, b, or c` is `(a AND b) OR c`.
  `<` and `>` compare as numbers when both sides are plain numbers and as text otherwise.
- On Elasticsearch and OpenSearch, every ad hoc variable filters every query on its datasource, and filters joined with `or` become a `should` group.
  The [Elasticsearch](../connect/elasticsearch.md#ad-hoc-filters) page describes the clauses.

A ClickHouse variable with `applyToAll` also filters every query on its datasource that leaves out `$name`.
The variable does this through `additional_table_filters` on the tables the query reads, and each table gets only the filters whose key is one of its columns.
The server doesn't apply a filter that reaches none of the tables, because the query reads no table the server recognizes, such as a CTE or a table function, or no table with that column.
The panel then says so in a row under its body, such as "Filter not applied: service", and the panel data names the keys in `meta.unapplied_filters`.
Without `applyToAll`, a query that leaves out `$name` ignores the filters.
The Grafana importer sets `applyToAll` on every ClickHouse, Elasticsearch, and OpenSearch ad hoc variable.

### Start with filters in place

`default` is up to 20 filters that the dashboard uses until a viewer changes them.
Each filter has these fields:

- `key`, 1 to 200 characters.
- `operator`.
- `value`, up to 500 characters, possibly empty.
- `condition`, optional, `and` or `or`.
- `keyLabel` and `valueLabel`, optional chip texts of up to 200 and 500 characters, which change only what the chip shows.

Without a `var-NAME` parameter, the dashboard uses these filters, and a link that sets the parameter replaces them.
`var-NAME=` with nothing after the equals sign means no filters, which is how a viewer clears the saved ones.
The URL writes a filter with `condition: "or"` with a leading `|`, as `var-NAME=|KEY|OPERATOR|VALUE`.
In these URLs, `NAME` is the variable name, and `KEY`, `OPERATOR`, and `VALUE` are the parts of the filter.

### Always apply some filters

`baseFilters` take the same objects, up to 20, and the server always applies them.
The control never shows them, and the URL never carries them.
They are one more group that the selected filters can't loosen.

### Limit what the picker offers

`keys` (up to 100) are the keys the filter picker offers instead of asking the datasource.
`listedValuesOnly: true` makes the picker accept a filter only when its key and value come from the lists it shows, and the value list comes from Prometheus label values.
An operator outside the six is a schema error when you save the Spec.
A key that isn't a label name (Prometheus, Elasticsearch, and OpenSearch) or a column name (ClickHouse) fails the save checks.

### Let viewers group by labels

A `groupby` variable lets a viewer pick up to 20 labels, and adds them to the grouping of every aggregation in every query on its datasource, as Grafana does, so the queries need no change.
The variable works on Prometheus datasources only.
Its `default` lists the labels selected from the start, and `keys` (up to 100 label names) are the labels its picker offers.
A query that writes `$name` gets the labels there and no automatic grouping.
An aggregation written with `without` keeps a picked label by dropping it from its `without` list.

## Reference

### Variable types

Each type has its own fields.
A query refers to a variable as `$name`, `${name}`, or `${name:format}`.
The following table lists the fields and values of each type:

| Type | Fields | Values |
| --- | --- | --- |
| `query` | `datasource`, `query`, `regex`, `sort`, `refresh`, `staticOptions`, `staticOrder`, `multi`, `includeAll`, `allValue`, `allowCustomValue`, `default` | The result of the query on its datasource. |
| `custom` | `options`, `multi`, `includeAll`, `allValue`, `allowCustomValue`, `default` | The listed options, up to 200. |
| `constant` | `value` | The one value, up to 2000 characters. The variable has no control. |
| `interval` | `options`, `auto`, `autoSteps`, `autoMin`, `default` | Durations such as `1m` or `1h`, plus `$__auto` when `auto` is set. |
| `textbox` | `default` | Free text up to 200 characters. |
| `datasource` | `datasourceType`, `regex`, `default` | The uids of the configured datasources of that type. |
| `adhoc` | `datasource`, `applyToAll`, `default`, `baseFilters`, `keys`, `listedValuesOnly` | Key, operator, and value filters that the viewer adds. |
| `groupby` | `datasource`, `default`, `keys` | Labels the viewer picks to group by. |

Every variable also takes `name`, `label`, `description`, `hide`, and `skipUrlSync`.

A `custom` variable follows these rules:

- Its `options` are strings, or `{ "text": "Production", "value": "prod" }` objects.
- An object shows `text` in the picker, while the selection, the URL, and the queries use `value`.

An `interval` variable follows these rules:

- `options` takes up to 50 unique durations, each a number from 1 to 99999 and a unit of `ms`, `s`, `m`, `h`, `d`, `w`, or `y`.
- `autoSteps` is a whole number from 1 to 1000, and `autoMin` is a duration.

### Query variables

A `query` variable's `query` depends on the datasource:

| Datasource | Query |
| --- | --- |
| Prometheus | `label_values(label)` or `label_values(selector, label)`. |
| ClickHouse | One `SELECT`, whose first column gives the values. |
| Loki | `label_values(label)` or `label_values({selector}, label)`. |
| Elasticsearch, OpenSearch | `label_values(field)` or `label_values(query, field)`. |
| Tempo, Jaeger | No query variables. |

The [Loki](../connect/loki.md#variables-and-discovery) and [Elasticsearch](../connect/elasticsearch.md#variables-and-discovery) pages describe the Loki and search forms.
A `query` variable lists at most 1000 values.

The `regex` field follows these rules:

- It keeps only the values it matches, or the part of each value it captures.
- Named groups `text` and `value` set what the picker shows and what the viewer selects.
- A `text` group alone keeps the whole value.

The `sort` field orders by the shown text, and its values work as follows:

- `alpha` and `alphaDesc` compare by character, so every capital letter sorts before every lowercase letter.
- `alphaCaseInsensitive` and `alphaCaseInsensitiveDesc` compare by character after lowercasing, so `a` comes before `B`.
  Values that differ only in case keep a fixed order, capitals first.
- `num` and `numDesc` compare by the first number in each value, and values with no number come first in `num`.
- `natural` and `naturalDesc` compare digit runs as numbers and other text by character, so `a9` comes before `a10`.
  With equal numbers, the longer run comes first, so `007` comes before `7`.

The `refresh` field has three values:

- `"never"` runs no query and offers only the `staticOptions`.
- `"load"`, the default, runs the query when the dashboard opens, and again when a variable it depends on changes.
  It doesn't run when the time range changes, so the values keep the time range the dashboard opened with.
- `"timeRange"` also runs the query again whenever the time range changes.

The `staticOptions` field follows these rules:

- It holds up to 50 `text` and `value` pairs.
- The picker offers them next to the query results, before the results by default.
- `staticOrder` set to `after` puts them after the results, and `sorted` merges them with the results and sorts with `sort`.
- A value that the query also returns appears once.
- The values list of a `query` variable carries the same texts when its regex captures them.

### Formats and All

A selection reaches the query in one of these formats.
The table shows the result for the values `a` and `b`:

| Format | Result for `a` and `b` |
| --- | --- |
| `regex` | `(a\|b)`, with regular expression characters escaped. |
| `pipe` | `a\|b` |
| `csv` | `a,b` |
| `singlequote` | `'a','b'` |
| `doublequote` | `"a","b"` |
| `sqlstring` | `'a','b'`, with SQL escaping. |
| `raw` | The value itself. It allows one value and refuses several. |

On Elasticsearch and OpenSearch, the server refuses `singlequote` and `sqlstring` outside quotes and in the `query` string of a `query_string`, because KQL and Lucene have no single-quoted strings.

When a reference gives no format, the server picks a format from where the variable sits and which datasource runs the query:

| Datasource | Where the variable sits | Default format |
| --- | --- | --- |
| Prometheus, Loki, Tempo | In a `=~` or `!~` matcher | `regex` |
| Prometheus, Loki, Tempo | Anywhere else | `raw` |
| Jaeger | Anywhere | `raw` |
| ClickHouse | Inside a quoted string | `raw` |
| ClickHouse | Next to a `.` outside quotes, as in `${database}.otel_traces` | `raw`, and the value must be a plain identifier; an explicit `${var:raw}` there follows the same rule |
| ClickHouse | Elsewhere outside quotes | `sqlstring` |
| Elasticsearch, OpenSearch | The `query` string of a `query_string` in a Query DSL body | As outside quotes, escaped for JSON; inside a Lucene phrase there, the one value escaped for the phrase and for JSON |
| Elasticsearch, OpenSearch | Inside any other quoted string | The one value, JSON-escaped; several values need a format such as `${var:pipe}` |
| Elasticsearch, OpenSearch | Outside quotes | `"a"` for one value, `("a" OR "b")` for several |

All in the `regex` format works as follows:

- It becomes `.*`, or `.+` inside the stream selector of a Loki query, because Loki refuses a selector whose every matcher can match an empty value.
- After the selector, in a label or line filter, it stays `.*` so lines without the label stay.

The `allValue` field works as follows:

- It sends your own text for All, and the server uses the text without a format.
- On Loki, use `.+` there too, because Loki refuses `.*` when it is the only matcher in the selector.

The full list of values works as follows:

- The server uses the list only when it has at most 1000 values and 64 KiB of text and the server can substitute every value safely.
- Otherwise, a query that uses the list fails.
  To fix it, use the `regex` format, set `allValue`, or narrow the variable query.

### Limits

The following table lists the limits for datasources and variables:

| Limit | Value |
| --- | --- |
| Variables in a document | 20 |
| Variable name | 40 characters |
| Values a viewer can select | 100, each at most 1024 bytes |
| Values a `query` variable lists | 1000 |
| `custom` options | 200 |
| `staticOptions` | 50 |
| `interval` options | 50 |
| Ad hoc filters in `default` or `baseFilters` | 20 each |
| Ad hoc or group by `keys` | 100 |
| Group by labels | 20 |
| Datasource `uid` | 40 characters |

## Related resources

How-to guides:

- [Add datasources in the app](../connect/datasources-in-the-app.md) to add a datasource without a file.
- [Datasources file](../reference/datasources-file.md) to keep datasources in version control.
- [Edit a panel](../use/edit-panel.md) to change a panel's queries and variables.

Concepts:

- [ObserveSpec](observespec.md), where variables and datasources are fields.

Datasource types:

- [Prometheus](../connect/prometheus.md), [Loki](../connect/loki.md), [Tempo](../connect/tempo.md), [Jaeger](../connect/jaeger.md), [ClickHouse](../connect/clickhouse.md), [Elasticsearch](../connect/elasticsearch.md), and [OpenSearch](../connect/opensearch.md).

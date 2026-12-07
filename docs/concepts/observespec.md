---
title: ObserveSpec
description: The JSON document SlashObserve stores for each dashboard version, and what it contains.
---

ObserveSpec is the JSON format of a SlashObserve dashboard.
Every saved version of a dashboard is one ObserveSpec document, and the web app, the agent, MCP clients, the API and the Grafana importer all read and write the same one.
The current format is version `0`, and each document says so in `specVersion`.
You work with it when you export a dashboard as JSON to keep it in Git, edit it by hand, apply it from the CLI, or read and write it through the API and MCP.
This page explains what a document contains: the dashboard, its panels and layout, queries and datasources, expressions, field options, transforms, rows and repeats, and how it is validated.

For example, the following document is a whole dashboard with one panel:

```json
{
  "specVersion": "0",
  "title": "Checkout traffic",
  "time": { "from": "now-6h", "to": "now" },
  "panels": [
    {
      "id": "p_rps",
      "type": "timeseries",
      "title": "Requests per second",
      "gridPos": { "x": 0, "y": 0, "w": 24, "h": 8 },
      "datasource": "prom",
      "queries": [
        { "query": "sum(rate(http_requests_total{service=\"checkout\"}[$__rate_interval]))" }
      ]
    }
  ]
}
```

The panel names its datasource by the `uid` `prom` and holds no address or credential.
The panel's query runs when someone opens the dashboard, over the range at the top.
Adding a panel adds an object to `panels`, and saving the change makes the next [version](versions.md).

## Why a spec

Before the server stores anything, it checks a document against one closed JSON Schema (the server refuses unknown fields) and against a set of rules that the schema can't express.
Because every writer produces the same document, there is one validator and one stored shape, whether a person, the agent or an MCP client wrote the dashboard.

Three choices in the format follow from how people use dashboards here:

- Datasources are named by the `uid` you give them in the [datasources file](../reference/datasources-file.md).
  A document holds no URL, address, or credential for a datasource.
- Every panel has a string `id` that stays the same across versions.
  [Comments](versions.md#comments) anchor to it, and the diff between two versions names the panels that changed.
- The agent and MCP clients write a whole document with `update_dashboard`, or only the panels that changed with `update_panels`.
  The agent starts with an authoring guide and reads the JSON Schema with `get_spec_guide`, and an MCP client gets both from the same tool.
  The agent sees a dashboard over 16 KiB as an outline, and the server refuses any document over 1 MiB.

The server doesn't store a Grafana dashboard as is.
The importer converts it into this format and keeps a `placeholder` panel for each panel it can't convert yet (see [Import Grafana dashboards](../use/import-grafana.md)).

## Export and edit the JSON

Open the **More** menu of a dashboard.
The menu has these items for working with the document:

- **Export spec JSON** downloads the document of the version you are viewing.
  **Dashboards as code** next to it opens the guide to keeping these files in Git and applying them from the CLI; see [Dashboards as code](../use/dashboards-as-code.md).
- **Edit details** changes the title, description, and tags and saves them as a new version.
  It needs Edit on the dashboard and works on the latest version.
- **Edit Spec JSON** opens "Dashboard JSON" beside the dashboard with the whole document of the latest version, so you can edit variables, dashboard links, and time settings there.

To edit the JSON:

1. Select **Edit Spec JSON** and change the document.
   The pane checks the document as you enter text and lists one line per problem, such as `/panels/0/type: "timeseriesx" is not a panel type.`
2. Select **Save as version N**.
   The pane saves the edit with the note you give, or "Edit the dashboard JSON", and runs every panel query as any whole-document save does.

The server merges a version that someone else saved meanwhile when that version changed other things.
When that version changed the same things, the pane lists them with **Reload version N**.
Closing the pane with unsaved edits asks "Discard your JSON edits?".

## An example

A larger example is `spec/examples/checkout-service-health.json` from the repository.
It has one variable, two Prometheus panels, and a ClickHouse table:

```json
{
  "specVersion": "0",
  "title": "Checkout service health",
  "description": "RED metrics and error logs for checkout",
  "tags": ["checkout", "red"],
  "time": { "from": "now-6h", "to": "now" },
  "refresh": "30s",
  "variables": [
    {
      "name": "pod",
      "type": "query",
      "datasource": "prom",
      "multi": true,
      "includeAll": true,
      "query": "label_values(http_requests_total{service=\"checkout\"}, pod)"
    }
  ],
  "panels": [
    {
      "id": "p_rps",
      "type": "timeseries",
      "title": "Requests per second by pod",
      "gridPos": { "x": 0, "y": 0, "w": 12, "h": 8 },
      "datasource": "prom",
      "unit": "reqps",
      "queries": [
        {
          "query": "sum by (pod) (rate(http_requests_total{service=\"checkout\",pod=~\"$pod\"}[$__rate_interval]))",
          "legend": "{{pod}}"
        }
      ]
    },
    {
      "id": "p_p99",
      "type": "timeseries",
      "title": "p99 latency",
      "gridPos": { "x": 12, "y": 0, "w": 12, "h": 8 },
      "datasource": "prom",
      "unit": "s",
      "queries": [
        {
          "query": "histogram_quantile(0.99, sum by (le) (rate(http_request_duration_seconds_bucket{service=\"checkout\"}[$__rate_interval])))"
        }
      ],
      "thresholds": [
        { "value": 0.25, "color": "warning" },
        { "value": 0.5, "color": "critical" }
      ]
    },
    {
      "id": "p_errlogs",
      "type": "table",
      "title": "Error logs by message (ClickHouse)",
      "gridPos": { "x": 0, "y": 8, "w": 24, "h": 8 },
      "datasource": "ch",
      "queries": [
        {
          "query": "SELECT Body AS message, count() AS n FROM otel_logs WHERE ServiceName = 'checkout' AND SeverityText = 'ERROR' AND $__timeFilter(Timestamp) GROUP BY message ORDER BY n DESC LIMIT 20"
        }
      ]
    }
  ]
}
```

## The dashboard

The fields `specVersion`, `title`, `time`, and `panels` are required.
The other fields are optional, and an absent field means its default.
The following table lists the fields of the dashboard:

| Field | Meaning |
| --- | --- |
| `title` | 1 to 200 characters. |
| `description` | Up to 2000 characters. |
| `tags` | Up to 20 unique tags of 1 to 40 characters each. A tag holds lowercase letters, digits, `_`, `.`, and `-`, and starts with a letter or digit. |
| `time` | The default range, `from` and `to`. A value is relative, such as `now-6h`, `now-1d/d`, or `now/fy`, or an RFC 3339 time. |
| `refresh` | An auto-refresh interval such as `30s`, `1m`, `1h`, or `1d`. |
| `timePicker` | What the time picker offers. See [Time picker](#time-picker). |
| `liveNow` | When `true` and `refresh` is absent, the dashboard refreshes every 5 seconds until someone picks another interval. A `refresh` wins. |
| `timezone` | `browser`, `utc`, or an IANA zone such as `Asia/Kolkata`. Relative times resolve in this zone, and every panel draws its times in it unless the panel sets its own `timezone`. |
| `weekStart` | The first day of the week for `now/w`: `monday` (the default), `sunday`, or `saturday`. |
| `fiscalYearStartMonth` | The month that the fiscal year starts in, for `now/fy` and `now/fQ`, from 0 (January, the default) to 11 (December). |
| `nowDelay` | How far behind the real time `now` is for every relative time, such as `30s` or `1m`, in seconds, minutes, or hours. |
| `cursorSync` | How hovering one time chart shows on the others: `off`, `crosshair`, or `tooltip`. |
| `variables` | Up to 20 [variables](datasources-and-variables.md#variables). |
| `links` | Up to 20 links. See [Dashboard links](#dashboard-links). |
| `panels` | 1 to 200 panels, counting the children of rows. |

### Time picker

The `timePicker` object has these fields:

| Field | Meaning |
| --- | --- |
| `hidden` | When `true`, removes the time picker. |
| `refreshIntervals` | 1 to 20 intervals that replace the auto-refresh choices. |
| `quickRanges` | 1 to 30 preset ranges, each with a `display` name, a `from`, and a `to`. |

The default auto-refresh choices are `5s`, `10s`, `30s`, `1m`, `5m`, `15m`, `30m`, `1h`, `2h`, and `1d`.
A `refresh` that isn't in `refreshIntervals` is still allowed.

### Dashboard links

Each entry of `links` is one of two kinds:

- A link to an address, with a `title` and a `url`, and optionally `newTab`, `keepTime`, `includeVars`, and `tooltip`.
- A link with `"type": "dashboards"`, a `title`, and up to 20 `tags`.
  It lists the other dashboards that carry every tag, or all other dashboards when there are no tags.
  The optional `asDropdown` shows them in one menu.
  This kind takes no `url`.

### Relative times

A relative time is `now`, optionally moved by an offset such as `-6h` or `+1d`, and optionally rounded with a slash and a unit, such as `/d`.
The units are `s`, `m`, `h`, `d`, `w`, `M`, and `y`.
Rounding also takes `fy`, the start of the fiscal year, and `fQ`, the start of the fiscal quarter.
Rounding a `from` goes to the start of the period, and rounding a `to` goes to its last millisecond, so `now/d` to `now/d` is the whole of today.

Days, weeks, months, years, and every rounding are calendar steps in the dashboard's `timezone`.
So `now/d` starts at midnight in that zone, and a day that changes the clock lasts 23 or 25 hours.
Seconds, minutes, and hours are exact durations.

The zone is resolved as follows:

- With `browser`, the web app sends the browser's zone to the server.
- Without a zone, and with `utc`, times resolve in UTC.

A range query's step is aligned on the wall clock of the same zone.
A 1 day step starts at midnight there, and an hourly step in `Asia/Kolkata` starts on the hour of Indian time.
The `nowDelay` field moves `now` back before anything else, for both ends of the range.

## Panels and layout

### Ids and grid position

Every panel has an `id`, a `type`, and a `gridPos`.
An `id` starts with a letter, continues with letters, digits, `_`, or `-`, and is at most 64 characters.
An `id` is unique across the whole dashboard, row children included.

The `gridPos` field places a panel on a grid 24 columns wide.
The following table lists its fields:

| Field | Range |
| --- | --- |
| `x` | 0 to 23 |
| `y` | 0 to 10000 |
| `w` | 1 to 24 |
| `h` | 1 to 100 |

The value of `x + w` can't exceed 24, and panels can't overlap.

### Responsive layout

The web app draws every panel at its saved `gridPos` when the screen is wide enough for it.
When a panel would be narrower than its type reads well at, the panels beside it wrap onto more lines and widen to fill the grid.
The minimum widths are about 160 pixels for a stat, 180 for a gauge, 240 for a chart, and 300 for a table.
Below 768 pixels, every panel takes the full width.
This changes only what you see, because the saved `gridPos` stays as it is, and the layout editor always shows it.

A panel with `responsive: false` keeps its saved size at every width down to the single-column view.
It can move to another line when a panel beside it wraps, but the web app never widens it.

A save that changes an existing panel's width or height sets `responsive: false`.
This holds whether the change comes from the layout editor, the panel editor, the agent, MCP, or the CLI.
A new panel, an import, and a restored version keep what they carry.
The panel menu's **Keep this size** sets the field, and **Make responsive** removes it.

### Panel types

A data panel also has a `title` (up to 200 characters), a `datasource`, and `queries`.
A data panel's `type` is one of these values:

- `timeseries`, `stat`, `gauge`, `bargauge`, `table`, `piechart`, `heatmap`, and `histogram`.
- `state-timeline`, `logs`, `barchart`, `status-history`, `trend`, `xychart`, and `candlestick`.
- `nodeGraph`, `traces`, `flamegraph`, `geomap`, `canvas`, and `alertlist`.

A `table`, `logs`, `nodeGraph`, `traces`, `flamegraph`, `geomap`, or `alertlist` panel always runs its queries as instant queries, whatever `instant` says.
The agent's prompt lists only the common options of each type, and a Spec can use any option that the schema has.

The other panel types are `text`, `dashlist`, `news`, `row`, and `placeholder`.

#### The text panel

A `text` panel holds up to 20,000 characters of Markdown in `content`, which is required.
The web app renders the content sanitized.
The optional `mode` field takes these values:

| Mode | Meaning |
| --- | --- |
| `markdown` | The default. |
| `html` | Sanitized HTML. |
| `code` | The content shown as code, with `code.language` and `code.lineNumbers`. |

The `code.language` field is `plaintext`, `json`, `yaml`, `xml`, `sql`, `go`, `typescript`, `markdown`, or `html`.
People and Grafana imports can write `html`, but the agent and MCP clients can't; see [Maps, canvases and actions](#maps-canvases-and-actions).

An image in the Markdown loads through the server, and only from an `https` address on an allowed domain; see [Outbound access](../operate/outbound-access.md#images-and-geojson).
Otherwise the panel shows the image's alt text.

In `markdown` and `html` modes, the web app cleans the HTML before it draws it:

- It removes scripts, styles, forms, embedded frames, SVG, and event handlers.
- Links keep only `http`, `https`, and `mailto` addresses.
- Every image loads through the server.
- Inline `style` attributes keep colors, fonts, spacing, borders, sizes, and simple layout.
  They drop positioning, backgrounds with images, `var()`, and anything that loads a resource.
- Whatever the HTML draws stays inside its panel.

In all three modes, variable values are inserted as text, never as HTML.

#### The dashlist and news panels

A `dashlist` panel lists other dashboards on this server.
Its `display` field takes these options:

| Option | Meaning |
| --- | --- |
| `query` | Text to match, up to 200 characters. |
| `tags` | Up to 10 tags. |
| `limit` | 1 to 100 dashboards, 10 by default. |
| `keepTime`, `includeVars` | Carry the time range and the variable selections into each link. |

A `news` panel lists the latest items of one RSS or Atom feed.
Its `display.feedUrl` is an `https` address of up to 2000 characters.
The server fetches the feed only when the feed's domain is on the outbound allowlist; see [Outbound access](../operate/outbound-access.md#news-feeds).

The `dashlist` and `news` panels have no datasource and no queries.

#### The row and placeholder panels

A `row` panel groups other panels; see [Rows and repeats](#rows-and-repeats).

Only the importer writes a `placeholder` panel.
It carries the `reason` that the panel couldn't be converted, up to 500 characters, and the Grafana `sourceType`, up to 100 characters.
The agent can move or delete a placeholder panel, but never creates or edits one.

### Panel timezone, time overrides and step

A data panel can set its own `timezone`: `browser`, `utc`, or an IANA zone.
The panel draws its times in that zone instead of the dashboard's, and its queries keep the dashboard's range and zone.

A data panel can also set these fields:

- `timeFrom`, such as `now-1h`, and `timeShift`, such as `1d`.
  They override the dashboard's time range.
  The panel header names the override, and `hideTimeOverride: true` hides that note without changing the queries.
- `interval`, with the same forms as a query's, and `maxDataPoints`, from 10 to 11000.
  They shape the step of the panel's queries.
- `description`, up to 2000 characters.
- `transparent: true`, which draws the panel without a border or background.
- `titleHidden: true`, which keeps the title as the panel's name for menus and screen readers without showing it.
- `display`, a small set of options that depend on the panel's type, such as the legend of a `timeseries` or the `header` of a `table`.

### Time series, trend and candlestick display options

The legend of a `timeseries` or `trend` panel takes these options:

| Option | Meaning |
| --- | --- |
| `legend` | `bottom` (the default), `right`, or `hidden`. |
| `legendMode` | `list` or `table`. When absent, the legend is a table if `legendValues` isn't empty and a list otherwise. |
| `legendValues` | The reducers that the legend shows, each any reducer. See the list after this table. |
| `legendSortBy`, `legendSortDesc` | Sort the legend by a number reducer or by name. |
| `legendWidth` | The width of the legend when it sits on the right. |
| `legendHideZero`, `legendHideEmpty` | Hide all-zero or empty series. |

A panel with one series shows its legend only when `legendValues` isn't empty, because the legend then carries the values.

A `legendValues` entry is any reducer.
The list includes the percentiles `p1` to `p99`, `variance`, `step`, `diffperc`, `logmin`, and `countAll` among the numbers.
Four reducers aren't numbers:

- `allIsNull` and `allIsZero` answer true or false.
- `allValues` and `uniqueValues` list the values as text.

The tooltip of a `timeseries`, `trend`, or `candlestick` panel takes these options:

| Option | Meaning |
| --- | --- |
| `tooltip` | `single` (the default), `all`, or `hidden`. |
| `tooltipSort` | The order of a tooltip that lists all series: `none` for series order, `asc`, or `desc`, which is the default. |
| `tooltipHideZeros` | Drops zero values. |
| `tooltipCumulative` | Shows the running total of a stacked series. |
| `tooltipMaxWidth`, `tooltipMaxHeight` | Clip the tooltip to this many pixels, from 100 to 2000. |

A `timeseries`, `trend`, or `candlestick` panel can hide its x axis with `xAxis: "hidden"`.
The default is `shown`.

A `candlestick` panel draws only its open, high, low, close, and volume fields, unless `includeAllFields` is `true`.
With `includeAllFields`, the panel draws its other number fields as lines.
The following table lists the options that are specific to a `candlestick` panel:

| Option | Meaning |
| --- | --- |
| `mode` | `candles+volume` (the default), `candles`, or `volume`. |
| `candleStyle` | `candles` (the default) or `ohlcbars`. |
| `colorStrategy` | Decides which candles are up. `open-close` (the default) compares the close with the same candle's open, and `close-close` compares it with the previous candle's close. |
| `upColor`, `downColor` | The candle colors, `ok` and `critical` by default. |
| `flatColor` | A color token or a hex color for a candle whose open equals its close. Without it, a flat candle takes the up color. The option adds a Flat swatch to the Up and Down legend. |
| `open`, `high`, `low`, `close`, `volume` | The number field that holds each value. Without a name, the panel looks for a number field with that name, in any case. |

A `candlestick` legend takes the same `legendValues`, `legendMode`, `legendSortBy`, `legendSortDesc`, and `legendWidth` as a `timeseries` legend.
With legend values or table mode, it lists every drawn series through the shared legend, instead of the Up and Down swatches.
The drawn series are open, high, low, close, volume, and any extra series.

### Table display options

A `table` panel's `display` takes these options:

| Option | Meaning |
| --- | --- |
| `header` | Shows the header. Shown by default. |
| `footer` | Up to 5 reducers, each shown as a footer row over the number columns. |
| `footerFields` | Column names. The footer then covers only those columns. |
| `footerCountRows` | Adds a footer row with the number of rows. |
| `cellHeight` | The row padding: `sm` (the default), `md`, or `lg`, or `auto`, which fits each row to its content. |
| `maxRowHeight` | From 20 to 1000 pixels. The tallest that an `auto` row or a `dynamicHeight` cell grows. |
| `frameIndex` | From 0 to 99. See the list after this table. |
| `typeIcons` | Shows an icon for the column type before each header. |
| `pagination` | Splits the rows into pages sized to the panel, with previous and next buttons. |
| `frozenColumns` | From 0 to 10 columns, counted from the left, that stay in view while the table scrolls sideways. The option also fixes the column widths. |
| `sortBy`, `sortDesc` | The sort that the table starts with. `sortBy` is a column name, as written in the header. |

The footer and the row count cover the rows that are left after filtering.

When the data has several frames and no transform merges them, `frameIndex` picks the frame that the table shows:

- With an index that is past the last frame, the table shows the last frame.
- Without `frameIndex`, the table shows every frame.

In either sort direction, NaN sorts after every number and empty cells sort last.
The values `-Inf` and `+Inf` sort as the lowest and highest numbers.

### Heatmap display options

A `heatmap` panel colors its cells with `colorMode`.
The following table lists the color options:

| Option | Meaning |
| --- | --- |
| `colorMode` | `opacity` (the default) varies the opacity of `colorFill`. `scheme` takes the color of the ramp that `colorScheme` names. |
| `colorFill` | A semantic color for the `opacity` mode. The first series color when absent. |
| `colorScheme` | The ramp for the `scheme` mode. It takes the same names as the field prop, and `blues` when absent. |
| `colorSteps` | From 2 to 128. Quantizes the colors into that many steps. The colors are continuous when absent. |
| `colorMin`, `colorMax` | Fix the counts that get the first and last color. The data decides when absent: a scheme starts at the lowest count, and opacity starts at zero. |
| `colorReverse` | Flips the ramp. |
| `colorScale` | `linear` (the default) or `exponential`. Bends the opacity of the `opacity` mode only. |
| `colorExponent` | From 0.1 to 2, 0.5 when absent. Bends the opacity of the `opacity` mode only. |

The following table lists the options that shape the cells and the legend:

| Option | Meaning |
| --- | --- |
| `cellGap` | From 0 to 25 pixels. |
| `cellRadius` | From 0 to 10. |
| `showValues` | Writes each count in its cell: `auto` where the text fits, `always`, or `never`, which is the default. |
| `cellUnit`, `cellDecimals` | Format the counts in the cells, the tooltip, and the color legend. |
| `hideBelow`, `hideAbove` | Leave out cells whose count is at or below, or at or above, the value. These cells don't count toward the color range. `hideBelow` is 0 when absent. |
| `legend` | `bottom` (the default) or `hidden`, which removes the color legend under the chart. |

#### Buckets

With `calculate` on, `xBuckets` and `yBuckets` choose the buckets.
Each takes a `mode` and an optional `value`:

| Mode | With a `value` | Without a `value` |
| --- | --- | --- |
| `size` | Makes columns of that many seconds, as in `{ "mode": "size", "value": 60 }`. A y bucket is `value` wide in the unit of the data. | Picks a round step: about 16 rows, or the sample step for columns. |
| `count` | Makes that many columns or rows, as in `{ "mode": "count", "value": 30 }`. | Keeps the default of 16 rows and one column per sample. |

The following options space the calculated buckets:

- `yBucketScale` is `linear`, `log`, or `symlog`, and falls back to the heatmap's `yScale`.
  It spaces the calculated rows.
- `yBucketLogBase` is 2 or 10, and 2 when absent.
  It sets the base of the log and symlog scales.
- Only calculated rows use these two options, because bucket series and ordinal rows are drawn at equal heights.
- `xBucketScale` and `xBucketLogBase` do the same for the columns.
  A `log` or `symlog` scale spaces the columns by the logarithm of the time, with 16 columns when `xBuckets` has no count.
  A `size` is then a step in scaled units, not seconds.

A heatmap panel whose data holds the output of the `heatmap` transformation draws those cells directly, whatever `calculate` says, and ignores the other frames.
That output is a frame with `xMin`, `yMin`, `yMax`, and `count`.

#### Rows and the y axis

The `rowsLayout` option says how bucket series are named:

| Value | Meaning |
| --- | --- |
| `auto` | The `le` label. |
| `le`, `ge` | The series name is the upper bound (`le`) or the lower bound (`ge`). The rows of `ge` are de-accumulated from above. |
| `unknown` | Ordinal rows. |

When the data is already bucketed in rows, `rowsValue` names the field that holds the cell value.
Each frame that has a number field of that name keeps only that field.

The following table lists the options for the row axis:

| Option | Meaning |
| --- | --- |
| `yUnit`, `yDecimals` | Format the row labels. The field's unit when absent. |
| `yMin`, `yMax` | Crop the rows. |
| `yReverse` | Puts the first row on top. |
| `yAxis` | `left`, `right`, or `hidden`. |
| `yAxisWidth` | From 0 to 400 pixels. |
| `yAxisLabel` | The axis label. |

#### Tooltip and exemplars

The following table lists the tooltip options:

| Option | Meaning |
| --- | --- |
| `tooltip` | `single` (the hovered cell, the default), `all` (every row of the hovered column), or `hidden`. |
| `tooltipHistogram` | Adds a bar per row for the hovered column. |
| `tooltipColorScale` | Marks the count on the color scale. |
| `tooltipMaxWidth`, `tooltipMaxHeight` | Clip the tooltip to this many pixels, from 100 to 2000. |

The `exemplars` option is on by default.
It draws the exemplars of queries with `exemplar: true` as diamonds, placed by time and value.
The `exemplarColor` option sets their color, and the foreground color is the default.

### Traces display options

A `traces` panel filters the spans that it draws.
A span matches when it satisfies every filter that is set.
The following table lists the filters:

| Option | Meaning |
| --- | --- |
| `spanSearch` | Text found, in any case, in the span's service, operation, ID, attribute keys, or attribute values. |
| `serviceNames`, `spanNames` | The span's service or operation is one of the names. With `excludeServices` or `excludeSpanNames`, it is none of them. These options compare whole names. |
| `minSpanDuration`, `maxSpanDuration` | In milliseconds, with the ends included. |

The panel dims the spans that don't match and shows a note that counts the matches.
With `matchesOnly: true`, the panel hides them instead and keeps the indentation of the spans that stay.

With `criticalPathOnly: true`, the panel shows only the spans on the critical path, which is the chain that decides how long the trace takes.
The panel finds the chain as follows:

1. From the end of the trace, it takes the span that finishes last.
2. It then takes the span that finished last before that span started.
3. It descends into each span the same way.

So the panel leaves out spans that ran at the same time as a later-finishing sibling.
A span that ends after its parent, or starts after the parent ended, still counts.
When both options are on, only the spans that match and sit on the critical path stay.

### State timeline and status history display options

A `state-timeline` or `status-history` panel takes these sizing options:

| Option | Meaning |
| --- | --- |
| `rowHeight` | The share of each row that the bar fills, from 0.1 to 1. |
| `columnWidth` | For a `status-history` panel only. The share of each cell's width that the cell fills, from 0.1 to 1. |
| `perPage` | From 1 to 100. Shows that many rows at a time, with previous and next buttons and a page indicator. The row height follows the rows on the page. |

When `rowHeight` or `columnWidth` is absent, a bar leaves a 2 pixel gap under it, and a cell has a 1 pixel inset on each side.

The following table lists the other options:

| Option | Meaning |
| --- | --- |
| `mergeValues` | Joins consecutive samples with the same value into one segment. On by default. |
| `alignValue` | For a `state-timeline` panel. Places a segment's text: `left`, `center`, or `right`. |
| `showValues` | `auto`, `always`, or `never`. |
| `legend`, `legendMode`, `legendWidth` | The same as on a time series. The legend lists the states, and selecting a state hides its segments. |
| `tooltip`, `tooltipSort`, `tooltipHideZeros`, `tooltipMaxWidth`, `tooltipMaxHeight` | The same as on a time series. |

The `legendValues` option, legend sorting, and legend calculations don't apply to these types.

The `fill` and `lineWidth` field props work on these types as follows:

- `fill`, from 0 to 100, sets how opaque the bars are.
  A timeline written without `fill` is opaque, and a `fill` of 0 is drawn opaque.
- `lineWidth`, from 0 to 10, draws a border around the bars.
  A timeline written without `lineWidth` has no border.
- `spanNulls` joins a gap between two values into the earlier state.
  `true` joins every gap, and a number joins gaps up to that many milliseconds.

### Values on stat, gauge, bar gauge and pie chart panels

A `stat`, `gauge`, `bargauge`, or `piechart` panel shows one value per number field, reduced by `reduce`.
Two optional `display` keys change that:

- `allValues: true` shows one value per row of each field instead.
  It shows at most `limit` rows per field, from 1 to 5000, and 5000 when absent.
  Each value is labeled by the first text field of the row.
  Without one, the label is the field's name when the field has a single row, otherwise the row's time, otherwise its row number.
- `fields` picks the fields to show.
  It is a field name, or a pattern written between slashes such as `/^cpu/`, and `/.*/` for every field, text fields included.
  When `fields` is absent, the panel shows the number fields.
  Time fields are never shown as values.

### Stat display options

A `stat` panel takes these optional `display` keys:

| Option | Meaning |
| --- | --- |
| `justify` | `center` centers the name and the value in each tile. |
| `titleSize`, `valueSize` | The font size of the name and the value, in pixels, from 1 to 200. A tile otherwise uses 13 and 28. |
| `percentChange` | `true` shows the change between the first and last value of the range next to the value, with an arrow. For screen readers, the words "up" or "down" come with it. |
| `percentChangeColor` | Colors only the arrow: `standard` (up is green, down is red), `inverted` (the reverse), or `value` (the color of the value). |
| `percentSize` | The font size of the percent change, in pixels, from 1 to 200. |
| `wideLayout` | `true` puts the name and the value on one row when a tile is at least 200 pixels wide and twice as wide as it is tall. When absent or `false`, the name sits above the value. |
| `graph` | Draws a sparkline in each tile. On by default, and `false` leaves it out. |
| `graphStyle` | `line` draws the sparkline as a line without the area under it. `area` is the default. |
| `textMode` | `value`, `name`, `valueAndName`, or `none`. When absent, the name appears with the value only when the panel has several tiles. |
| `orientation` | Lays the tiles out in one row (`horizontal`), one column (`vertical`), or to fit the panel (`auto`, the default). |

### Pie chart display options

A `piechart` panel takes these optional `display` keys:

| Option | Meaning |
| --- | --- |
| `pieType` | `pie` (the default) or `donut`. |
| `sort` | Orders the slices by value: `desc` (largest first, the default), `asc`, or `none` (the order of the data). The legend keeps the order of the data. |
| `sliceLabels` | A list of `name`, `value`, and `percent`, written on the slices that are big enough. |
| `titleSize`, `valueSize` | The font size of the name (`titleSize`) and of the other labels (`valueSize`), from 1 to 200 pixels, and 12 by default. |

The legend takes these options:

| Option | Meaning |
| --- | --- |
| `legend` | `bottom`, `right` (the default), or `hidden`. |
| `legendMode` | `list` (the default) or `table`. |
| `legendShow` | A list of `value` and `percent`, both by default. |
| `legendSortBy`, `legendSortDesc` | Sort by `name` or `value`. |
| `legendWidth` | The width of the legend. |

Selecting a legend entry hides its slice.

The tooltip takes `tooltip` (`single`, which is the default, `all`, or `hidden`), `tooltipSort` (`none`, which is the default, `asc`, or `desc`), `tooltipHideZeros`, `tooltipMaxWidth`, and `tooltipMaxHeight`.

### Gauge and bar gauge display options

A `gauge` panel draws a marker at each threshold on its arc, unless `thresholdMarkers` is `false`.
Its `thresholdLabels: true` writes the value of each threshold along the arc, formatted with the field's unit.
A gauge that is narrower than 120 pixels leaves those labels out.

A gauge that is narrower than 160 pixels shortens its value to at most six characters.
It first uses fewer decimals and then, for a number without a unit, a K, Mil, or Bil scale.
A mapped text, the no-value text, and a value that would round to zero stay as they are.

A `bargauge` panel takes these options:

| Option | Meaning |
| --- | --- |
| `barStyle` | `basic` (a filled track) or `lcd` (equal cells lit up to the value). |
| `orientation` | `horizontal`, `vertical`, or `auto` (the default). |
| `valueMode` | `color` or `text` both draw the value in the foreground color, with the threshold icon and word beside it. `hidden` leaves the value out and keeps the threshold icon and word. |
| `namePlacement` | `auto` (the name over a horizontal bar and under a vertical one), `top` (over both), `left` (in front of a horizontal bar), or `hidden`. |
| `showUnfilled` | `false` leaves out the unfilled part of the track. |
| `maxHeight` | Caps the height of a horizontal bar. |

Both panel types take these options:

- `minWidth` and `minHeight` keep each gauge or bar at least that many pixels, from 1 to 2000.
  The panel scrolls when they don't fit.
- `titleSize` and `valueSize` set the size of the name and the value text, in pixels, from 1 to 200.

### Bar chart display options

A `barchart` panel takes its categories from the first text field, otherwise from the time field, unless `xField` names a field.
When every frame holds one row, as an instant query returns, and `xField` is absent, each frame is one category.
The panel names the category by its text field, otherwise by its series label; see [Queries and datasources](#queries-and-datasources).
The bars of one number field form one series.

The following table lists the `display` keys that shape the bars and the labels:

| Option | Meaning |
| --- | --- |
| `orientation` | `auto` (the default), `horizontal`, or `vertical`. |
| `barWidth`, `groupWidth` | The shares of the space that a bar (0.97 by default) and a group of bars (0.7 by default) fill, above 0 and at most 1. |
| `barRadius` | From 0 to 0.5, 0 by default. Rounds the bar ends as a share of the bar width. |
| `fullHighlight` | `true` highlights the whole category on hover. |
| `colorByField` | A number field whose thresholds and colors color each bar. |
| `xTickRotation` | From -90 to 90 degrees, 0 by default. |
| `xTickSpacing` | The least number of pixels between labels, from 0 to 500. 0 is automatic: the panel slants labels that would collide by 45 degrees before it leaves any out. |
| `xTickMaxLength` | From 1 to 200 characters. |
| `valueSize` | The size of the value text, from 6 to 100 pixels, 12 by default. |
| `showValues` | Writes each bar's value on the bar: `auto` (the default) where the text fits, `always`, or `never`. |

The legend and tooltip options work as on a time series.
These are the options: `legend`, `legendMode`, `legendValues` (up to 8 reducers), `legendSortBy`, `legendSortDesc`, `legendWidth` (40 to 2000), `tooltip`, `tooltipSort`, `tooltipHideZeros`, `tooltipMaxWidth`, and `tooltipMaxHeight`.
There are two differences:

- `tooltipSort` defaults to `none`.
- There are no `legendHideZero`, `legendHideEmpty`, or `tooltipCumulative` options.

### Histogram display options

A `histogram` panel counts every number field into buckets.
The following table lists its options:

| Option | Meaning |
| --- | --- |
| `bucketCount` | From 1 to 1000 buckets. |
| `bucketSize` | The size of a bucket, above 0. |
| `bucketOffset` | Shifts the buckets. |
| `combine` | `true` counts all fields together. |
| `stack` | `none`, `normal` (the default), or `percent`. |

The legend and tooltip options are the same as a bar chart's.
The differences are that `tooltip` is `all` by default, and `tooltipHideZeros` is `true` by default.

### XY chart display options

An `xychart` panel's `display` takes these options:

| Option | Meaning |
| --- | --- |
| `show` | `points` (the default), `lines`, or `points+lines`. |
| `xField` | The field on the x axis. |
| `pointSize` | From 1 to 40, 5 by default. |
| `pointSizeMin`, `pointSizeMax` | From 1 to 100, 4 and 30 by default. The sizes of the smallest and largest points when a size field is mapped. |
| `series` | Up to 20 mappings. Each mapping picks a frame and its fields. See the list after this table. |
| `legend`, `tooltip` | The same, with their options, as on a bar chart. |

Each `series` mapping takes these keys:

- `query`, a ref.
- `frame`, a frame name or a pattern written between slashes.
- `x`, `y`, `size`, `color`, and `name`.

A `trend` panel takes `xField` as well.

### Node graph and alert list display options

A `nodeGraph` panel's `layout` is `layered` (the default), `grid`, or `force`.
The `wheelZoom: true` option zooms the graph with the scroll wheel.

An `alertlist` panel takes these options:

| Option | Meaning |
| --- | --- |
| `limit` | Shows up to this many alerts, from 1 to 100, 20 by default. |
| `sort` | `alphaAsc` (the default), `alphaDesc`, `importance`, `timeAsc`, or `timeDesc`. |
| `viewMode` | `list` (the default) or `stat`, which shows a count. |

### Logs display options

A `logs` panel shows its lines newest first (`order`), with `wrap` and `showTime` off.
It takes these optional `display` keys:

| Option | Meaning |
| --- | --- |
| `showLabels` | `true` writes each line's unique labels after the time. |
| `showCommonLabels` | `true` writes the labels that every line shares once, above the list. With one series, every label is common. |
| `showAttributes` | `false` hides the labels that `showLabels` writes on each line. |
| `details` | `false` turns off expanding a line. |
| `detailsMode` | `sidebar` shows the fields of the chosen line in a column beside the list, instead of under the line. |
| `prettify` | `true` indents a message that is a JSON object or array. |
| `dedup` | Shows one line for messages that the strategy counts as equal, and writes "Repeated N times" beside it. The strategies are `exact`, `numbers` (numbers are ignored), and `signature` (letters and numbers are ignored). `none` is the default. |
| `controls` | `true` adds a bar above the list to change the order, wrapping, time, and deduplication while you look at the panel. The panel doesn't save the choices. |
| `fontSize` | `small` draws the lines at 11 pixels. |
| `highlight` | `true` colors `key=value` pairs and upper case level words in a message. |
| `lineFields` | From 1 to 20 names. Builds each line from those fields or labels, joined by a space, instead of the message. The panel skips a name that the data lacks. |
| `timePrecision` | `ns` writes the time with nine digits after the second, using the digits that the time carries and zeros after the millisecond otherwise. `ms` is the default. |

## Maps, canvases and actions

All the options in this section are optional.

### Geomap

A `geomap` panel can load map tiles and draw several layers.
Without `layers`, the panel draws one marker layer from its data, using these flat options:

| Option | Meaning |
| --- | --- |
| `location` | `auto` (the default), `coords`, or `geohash`. |
| `latField`, `lonField`, `geohashField` | The fields that hold the position. |
| `sizeField`, `colorField` | The fields that set the size and the color of each marker. |
| `markerSize` | From 1 to 100, 5 by default. |
| `markerSizeMax` | From 1 to 100, 15 by default. |

The `display` of a `geomap` panel takes the options in the following groups.

#### View

| Option | Meaning |
| --- | --- |
| `view` | `fit`, `world`, `coords`, or a region: `north-america`, `south-america`, `europe`, `africa`, `west-asia`, `south-asia`, `south-east-asia`, `east-asia`, `australia`, or `oceania`. |
| `lat`, `lon`, `zoom` | The center and zoom of the `coords` view. `lat` is from -85 to 85, `lon` is from -180 to 180, and `zoom` is from 1 to 18. |
| `minZoom`, `maxZoom` | From 0 to 18. `minZoom` can't exceed `maxZoom`. When `minZoom`, `maxZoom`, and `zoom` are all set, `zoom` lies between them. |
| `fitLayer`, `fitLastOnly`, `fitPadding`, `sharedView` | Control how the `fit` view frames the data. `fitPadding` is from 0 to 50. |
| `showZoom`, `mouseWheelZoom`, `showAttribution`, `showScale`, `showMeasure`, `showDebug` | Turn the map controls on or off. |
| `tooltip` | `details` or `none`. |

#### Basemap

The `basemap` option is `outline` (the default), `carto`, `esri`, `osm`, `xyz`, or `none`.
The following options adjust it:

| Option | Meaning |
| --- | --- |
| `basemapTheme`, `basemapLabels` | The theme and the labels of the basemap. |
| `esriServer` | The Esri server, for the `esri` basemap. |
| `basemapUrl` | The tile address, for the `xyz` basemap. |
| `basemapAttribution`, `basemapOpacity` | The attribution text and the opacity of the basemap. |
| `basemapMinZoom`, `basemapMaxZoom` | Whole levels from 0 to 18. They are the zoom levels that an `xyz` tile server serves. The map requests tiles only at those levels, and scales the nearest served level outside them. |
| `noRepeat` | `true` draws the basemap and tile layers once, instead of repeating the world sideways when it is narrower than the panel. |

### Geomap layers

The `layers` option holds up to 10 layers.
Each layer has a `type` and the options of that type.
The `type` is one of `markers`, `heatmap`, `geojson`, `dayNight`, `route`, `photos`, `network`, `carto`, `esri`, `osm`, or `xyz`.
Common options are `query`, `location`, `latField`, `lonField`, `rules`, and `opacity`.

When `layers` is set, the list is the whole layer set.
The server then refuses the flat marker options (`location`, `latField`, `lonField`, `geohashField`, `sizeField`, `colorField`, `markerSize`, and `markerSizeMax`) with `geomap_layers_conflict`.

Every layer takes a `name` (up to 100 characters) and `tooltip`.

#### Markers layers

A markers layer takes a fixed `color` and a `symbol`: `circle`, `square`, `triangle`, `star`, `cross`, or `x`.
The following options shape the markers:

| Option | Meaning |
| --- | --- |
| `fillOpacity` | From 0 to 1, 0.8 when absent. Sets how opaque the marker symbols are, inside the layer's `opacity`. |
| `symbolAlign`, `symbolVerticalAlign` | Move each symbol by one marker radius against its point, while the label stays on the point. `symbolAlign` is `left`, `center`, or `right`, and `symbolVerticalAlign` is `top`, `center`, or `bottom`. |
| `symbolField` | A field whose values pick the symbol of each row. A value is a name (`circle`, `square`, `triangle`, `star`, `cross`, or `x`) or a path that ends in `/<symbol>.svg`. Any other value draws a circle. The field wins over `symbol`. |
| `rotation` | Turns every marker by a fixed number of degrees, from -360 to 360. |
| `rotationField` | Turns each marker by its own angle, and wins over `rotation`. The angle wraps around by default, and `rotationMode: clamp` stops it at -360 and 360. |

A markers layer can draw a label:

- `text` draws a fixed label, and `textField` draws a label per row.
  `textField` wins when both are set.
- `textSize` sets the size of the label, from 6 to 48.
- `textOffsetX` and `textOffsetY` place the label, in pixels from -100 to 100.
- `textAlign` is `left`, `center`, or `right`.
- `textBaseline` is `top`, `middle`, or `bottom`, measured against the marker center.
  Without it, the label sits below the marker.

With `location: wkt`, the layer reads the position from the field that `wktField` names, otherwise from a field called `wkt` or `geometry`.
Only `POINT (lon lat)` text places a marker, with an optional `SRID=...;` prefix, in any case.
Rows that hold lines, polygons, or anything else count as having no location.

With `location: lookup`, the layer reads the position from `lookupField` through a `gazetteer`: `countries`, `usa-states`, or `airports`.

With `showLegend: true`, the layer is listed in the map legend at the bottom right.
Absent means no legend.
The legend entry shows the layer's name, followed by one of these:

- One swatch, for a fixed color.
- One entry per threshold step, when the color field has thresholds.
  Each entry shows the lower bound in the field's unit, and the base step as Base.
- The smallest and largest color values, otherwise.

#### Heatmap layers

A heatmap layer takes `weight`, `weightField`, `weightMin`, `weightMax`, `radius`, and `blur`:

- Without `weightField`, every point gets the `weight`, from 0 to 1, and 1 when absent.
- With `weightField`, the layer scales the values by the largest value, and then into `weightMin` to `weightMax`.
  Both are from 0 to 100, and 0 and 1 when absent.
  A weight above 1 draws as 1.
- `radius` (1 to 100) and `blur` (0 to 100) are 15 when absent.

#### GeoJSON layers

A geojson layer reads `source`, which is `countries` or `usa-states`, or an `https` `url`.
It styles what it draws with `rules`, which are up to 20 entries.
Each rule has a feature `property`, an `operation` (`eq`, `neq`, `lt`, `lte`, `gt`, or `gte`), a `value`, and a `color` or `opacity`.
The first rule that matches a feature applies.

#### Route and network layers

A route layer draws a line through the points of each frame, in time order when every row has a time.
A route layer and a network layer both take `arrow` (`none`, `forward`, `reverse`, or `both`) and `lineWidth` (1 to 20).
A network layer draws its edges in `edgeColor` when set, otherwise in the node `color`.

#### Day and night layers

A day and night layer draws the night in `nightColor`, and draws the sun when `showSun` is `true`.
It shows the night at the end of the dashboard time range, or at its start with `nightAt: from`.
The default is `to`.

#### Photos layers

A photos layer reads each photo from `imageField`.
The following options shape the photos:

| Option | Meaning |
| --- | --- |
| `shape` | `square` (the default) or `circle`. |
| `border` | From 0 to 20 pixels. |
| `crop` | `true` fills the frame and cuts the photo to it. Otherwise, the layer shows each whole photo inside its frame. |
| `shadow` | `true` adds a drop shadow. |

#### Tile layers

A tile layer (`carto`, `esri`, `osm`, or `xyz`) takes these options:

| Option | Meaning |
| --- | --- |
| `theme` | `auto`, `light`, or `dark`. |
| `labels` | Shows the labels. |
| `server` | The Esri server: `streets`, `world-imagery`, `world-physical`, `topo`, `usa-topo`, or `ocean`. |
| `url` | The tile address, for `xyz`. |
| `attribution` | Up to 200 characters. |

### Canvas panels

A `canvas` panel takes these options:

| Option | Meaning |
| --- | --- |
| `backgroundColor`, `backgroundImage`, `backgroundSize` | The background of the panel. |
| `borderColor`, `borderWidth`, `borderRadius` | The border of the panel. |
| `panZoom`, `infinitePan` | Let the reader pan and zoom the canvas. |
| `tooltip` | `details` or `none`. |

An image is `{ "url": "https://..." }` or `{ "field": "FIELD" }`, where `FIELD` is the name of a field.

A canvas panel holds up to 50 `elements` and up to 100 `connections`.

#### Elements

Each element has an `id`, a `kind`, and a position in `left`, `top`, `width`, and `height`.
The position values are percentages of the panel body from 0 to 100, and `width` and `height` must be above 0.
The kinds are `metric`, `text`, `rectangle`, `ellipse`, `icon`, `button`, `server`, `triangle`, `cloud`, `parallelogram`, `windTurbine`, `droneTop`, `droneFront`, and `droneSide`.

An element can also set the following options:

| Option | Meaning |
| --- | --- |
| `placement` | See the list after this table. |
| `field` | The field of the panel's data that the element is bound to. |
| `fill`, `stroke`, `textColor`, `iconColor`, `accentColor` | Each is a color, or `field` to take the bound field's threshold or mapping color. |
| `borderWidth` | From 0 to 20 pixels, 1 by default. |
| `radius` | From 0 to 100, 0 by default. |
| `fontSize` | From 8 to 72, 14 by default. |
| `align` | `left`, `center` (the default), or `right`. |
| `valign` | `top`, `middle` (the default), or `bottom`. |
| `rotation` | From -360 to 360 degrees. |
| `backgroundImage`, `image` | An image, as described for the panel. |
| `backgroundSize` | `original`, `contain`, `cover`, `fill`, or `tile`. |
| `icon` | The name of an icon: lowercase letters, digits, and `-`, up to 64 characters. |
| `server` | `single`, `stack`, `database`, or `terminal`. |
| `buttonStyle` | `primary`, `secondary`, `success`, or `destructive`. |
| `rateField` | Gives a `windTurbine` its rate. |
| `yawField`, `rollField`, `pitchField` | Give a `droneTop`, `droneFront`, or `droneSide` its angle. |
| `links`, `actions` | Up to 10 each. |
| `oneClick` | `action` or `link`. It needs at least one action or link. |
| `strokeWidth` | The width of an icon's outline, a whole number of pixels from 0 to 20, 0 by default. No outline is drawn while the width is 0. |
| `textTemplate` | A text of 1 to 200 characters. It is never combined with `text`. See the paragraph after the list. |

The `placement` option has a `horizontal` of `left`, `right`, `leftright`, `center`, or `scale`.
It also has a `vertical` of `top`, `bottom`, `topbottom`, `center`, or `scale`.
The numbers `left`, `right`, `top`, `bottom`, `width`, and `height` supply the values that the modes use.
When present, `placement` wins over the percentages.
The numbers are pixels of the panel body, or percent on an axis whose mode is `scale`.

In a `textTemplate`, the web app replaces `${...}` data references, such as `${__data.fields.cpu}` and `${__value.text}`, with the element's field values.
A reference to a missing field becomes an empty string.

#### Connections

A connection joins two elements by their IDs, in `from` and `to`.
The following table lists the options of a connection:

| Option | Meaning |
| --- | --- |
| `color`, `field` | The color of the line, and the field that it is bound to. |
| `width` | From 1 to 10, 2 by default. |
| `widthField`, `minWidth`, `maxWidth` | Take the width from a field, scaled between `minWidth` and `maxWidth`, which are from 1 to 10. |
| `path` | `straight` (the default) or `curved`. |
| `vertices` | Up to 20 points of `x` and `y`, each from 0 to 100. |
| `lineStyle` | `solid`, `dashed`, or `dotted`. |
| `arrow` | `none`, `forward`, `reverse`, or `both`. |

### Actions

An element's `actions` are HTTP requests that a person triggers from the panel.
The following example is one action:

```json
{
  "title": "Deploy",
  "method": "POST",
  "url": "https://deploy.example.com/api/deploy",
  "body": "{\"env\": \"${env}\"}",
  "confirm": "Deploy to ${env}?",
  "variables": [{ "key": "env", "name": "Environment" }]
}
```

The following table lists the fields of an action:

| Field | Meaning |
| --- | --- |
| `title` | Up to 100 characters. |
| `url` | An `https` address with the host written out. `${name}` references can appear only after the host. |
| `method` | `GET`, `POST` (the default), `PUT`, `PATCH`, or `DELETE`. |
| `contentType` | `application/json` (the default), `text/plain`, or `application/x-www-form-urlencoded`. |
| `body` | Up to 10,000 characters. |
| `headers` | Up to 10 pairs. |
| `query` | Up to 20 pairs. |
| `confirm` | Up to 500 characters. The question that the person answers before the action runs. |
| `variables` | Up to 10 values that the person enters when running the action. See the list after this table. |
| `color` | The color of the action's button. |
| `oneClick` | For a field action only. See [Field actions](#field-actions). |

Each pair in `headers` and `query` has a `name` of up to 64 characters and a `value` of up to 1000 characters.

An action follows these rules:

- The server refuses credentials and transport headers, such as `Authorization`, `Cookie`, or a name that contains `token`, `secret`, or `password`, with `action_header_not_allowed`.
  The server adds what it needs.
- The `url`, the `body`, and the header and query values can reference these names:
  - The variables that the action declares.
  - `__from`, `__to`, `__user.login`, `__user.email`, `__user.name`, and `__user.id`.
  - `__value.raw`, `__value.text`, `__value.numeric`, and `__data.fields.FIELD`, where `FIELD` is a field name.
- The server refuses any other name with `unknown_variable`.
- A person with Edit on the dashboard runs an action.
  The server sends it on their behalf to an allowed domain; see [Actions](../operate/outbound-access.md#actions).
  The server sends the action as the latest saved version describes it, and the request carries no credentials.
- Each entry of `variables` has a `key` and a `name`.
  The `key` holds letters, digits, and underscores, starts with a letter, and is unique within the action.
  The `name` labels the field in the form.
  `${key}` refers to the entered value in the `url`, the `body`, and the header and query values, and shadows a dashboard variable of the same name.

### Field actions

Field props take `actions` too, from 1 to 10, on any panel and on any override.
A field action has the same fields as an element's action.
A stat tile, a gauge, a bar gauge, or a table cell offers the actions, and the table cell type `actions` shows them as buttons.

The `oneClick` field of a field action makes selecting the cell, tile, gauge, or bar run the action when it is the field's only link or action.
A canvas element keeps its own `oneClick`, and the server refuses a `oneClick` on a canvas element's action with `invalid_reference`.

### What the agent and MCP clients can't write

People and imports write HTML text panels, canvas actions, and field actions.
The agent and MCP clients can't add or change them, and can't write HTML tags in any text panel.
The server refuses a save that does with `html_not_allowed` or `action_not_allowed`.
The agent and MCP clients can still move or delete such a panel or element.

## Queries and datasources

### Query fields

A data panel has 1 to 26 `queries`.
A query has the text in `query`, from 1 to 20,000 characters, and these optional fields:

| Field | Meaning |
| --- | --- |
| `ref` | The query's name for overrides. It defaults to `A`, `B`, `C` by position. |
| `legend` | A template such as `{{pod}}`, up to 200 characters. |
| `datasource` | Runs this query on a datasource other than the panel's. |
| `instant` | Asks for one value per series instead of a range. |
| `format` | `timeseries`, `table`, `heatmap`, or `logs`. |
| `interval` | The smallest step: a duration such as `30s`, or `${name}` naming an `interval` variable. The variable then gives the step that the viewer selected, `$__auto` included. |
| `intervalFactor` | A whole number from 2 to 10 that multiplies the query's step, as Grafana's resolution 1/N does. |
| `exemplar` | On a Prometheus range query, also fetches the query's exemplars, which a time series and a heatmap draw. |
| `hide` | Keeps the query out of the panel's data. |

### Series labels

A Prometheus series without a `legend` is named like `up{job="api", pod="checkout-0"}`.
Overrides, `fillBelowTo`, and Grafana imports match that name.

When the panel has more than one series, legend rows, tooltip rows, and the categories of an instant bar chart show a shorter label instead.
The label is built as follows:

- It holds the values of the labels that differ between the series, joined by a space, in the label order of the first series.
- It starts with the metric name only when the name differs.
- It reads `<no label>` for a series that has none of the differing labels.

When two series of different queries end up with the same label, the web app shows their query ref before the label.

### Query language and macros

The query language follows the datasource:

| Datasource | Query language |
| --- | --- |
| Prometheus | PromQL |
| ClickHouse | A single SQL `SELECT` |
| Loki | LogQL |
| Tempo | TraceQL or a trace ID |
| Jaeger | `key=value` pairs or a trace ID |
| Elasticsearch and OpenSearch | KQL. Start a Lucene query with `lucene:`. A body that starts with `{` is Query DSL. |

The forms `$name`, `${name}`, and `${name:format}` insert the value of a variable.
Macros such as `$__rate_interval` for Prometheus and `$__timeFilter(Timestamp)` for ClickHouse expand when the query runs, from the time range and step of the request.

On ClickHouse, two macros handle a variable that selects All:

- `$__conditionalAll(condition, $variable)` writes `(condition)`, or `1=1` when the variable selects All.
- `$__conditionalAll(condition, otherwise, $variable)` writes `(otherwise)` instead of `1=1` when the variable selects All.
  The otherwise condition can't use that variable.

### Datasource selection

A datasource is a `uid` from the datasources file, or `${name}`, which names a datasource variable.
When the panels of a dashboard read more than one datasource, each panel header names the datasources that the panel reads.
On a dashboard that reads one datasource, no header names it.

### Ad hoc and group by variables

An `adhoc` variable filters Prometheus, Elasticsearch, and OpenSearch queries automatically.
It filters ClickHouse queries that leave out `$name` only when it sets `applyToAll`.

An `adhoc` variable's `default` and `baseFilters` are lists of up to 20 filters.
The following table lists the fields of a filter:

| Field | Meaning |
| --- | --- |
| `key` | The label or field to filter on. |
| `operator` | `=`, `!=`, `=~`, or `!~`. On ClickHouse, Elasticsearch, and OpenSearch, `<` and `>` also work. They compare as numbers when both sides are plain numbers, and as text otherwise. |
| `value` | The value to match. |
| `condition` | Optional. `and` (the default) or `or`, on ClickHouse, Elasticsearch, and OpenSearch. |
| `keyLabel`, `valueLabel` | The chip texts. They change what the viewer sees, and never what is filtered or put in the URL. |

Filters combine left to right, and `or` starts a new group.
So `a, b, or c` means `(a AND b) OR c`.

The `baseFilters` are always applied, never shown, and never in the URL.
They form one more group that is combined with the selected filters as a whole using AND, so a selection can't loosen them.

Prometheus can only combine label matchers with AND.
A Prometheus variable that uses `<`, `>`, or `or` makes its queries fail with an error that names the variable.

An `adhoc` variable can set these options:

- `keys`, up to 100 unique names, which the filter picker offers instead of asking the datasource.
- `listedValuesOnly: true`, which makes the picker accept a filter only when its key and value are picked from the lists that it shows.
  The value list comes from Prometheus label values.
  When the option is absent, the viewer can enter any text.

A `groupby` variable can set `keys`, up to 100 unique label names, in the same way for its label picker.

### Other variable options

Variables take these further options:

- Any variable can set `skipUrlSync: true` to stay out of the URL.
  The web app neither reads its selection from `var-NAME` nor writes it there, and the variable starts from its default on every load.
- A `query` variable can set `staticOptions`, up to 50 pairs of `text` and `value`.
  A `value` can be empty, and an option with an empty `value` is never part of All.
  The options appear next to the query results, before them by default.
  `staticOrder` changes that: `before`, `after`, or `sorted`, which merges them with the results and sorts them with `sort`.
- A `query` variable with `refresh: "never"` runs no query and offers only the `staticOptions`.

See [Datasources and variables](datasources-and-variables.md).

## Expressions

A query can be an expression instead of datasource text.
An expression has a required `ref` and an `expression` object, and no `query` or `datasource`.
The server computes it from other queries of the same panel, after they have run.

The `type` of the expression says what it does:

| Type | Fields and behavior |
| --- | --- |
| `math` | `math` holds arithmetic over query refs written `$A` or `${A}`, such as `$A * 2` or `abs($A) / $B`. |
| `reduce` | Takes an `input` ref and a `reducer` (`mean`, `min`, `max`, `sum`, `count`, `last`, or `median`), and turns each series into one number. The `mode` field is described after this table. |
| `resample` | Takes an `input` ref, a `window` such as `1m`, a `downsampler` (`mean`, `min`, `max`, `sum`, or `last`), and an `upsampler` (`pad`, `backfill`, or `fillNA`). It puts the series on a regular grid of that width. |
| `threshold` | Takes an `input` ref, an `evaluator` (`gt`, `lt`, `withinRange`, `outsideRange`, `withinRangeIncluded`, or `outsideRangeIncluded`), and `params`. It turns each number into 1 or 0. `params` is one number for `gt` and `lt`, and a lower and an upper number for the range evaluators. |

The `mode` field of a `reduce` expression says what happens to a value that isn't a number:

- `strict`, the default, gives no number for a series that has one.
- `dropNonNumbers` leaves the value out.
- `replaceNonNumbers` swaps the value for `replaceWith`.
  This mode requires `replaceWith`, and every other mode refuses it.

The server refuses a document when an expression names a ref that the panel doesn't have, or when expressions depend on each other in a circle.
A query that an expression reads can set `hide` to stay out of the panel's data.
The server runs a hidden query only when an expression that is itself shown names it.

An expression that can't be computed fails with status `422` and the code `expression_error`.
An example is a `resample` whose input is a single number instead of a time series.

## Reusing another panel's results

A panel can show the results of another data panel of the same dashboard, as Grafana's `-- Dashboard --` source does.
The panel's only query is `{"source": {"panel": "ID"}}`, where `ID` is the ID of the source panel.
The panel has no `datasource`, `interval`, `maxDataPoints`, `timeFrom`, or `timeShift` of its own, because it takes them from the source panel.

The source must be a data panel with queries.
It can't repeat or itself reuse another panel, and a panel can't reuse itself.
The server runs the source panel's queries once, under the source's cache key, so both panels share one run.

The `source` object takes these options:

| Option | Meaning |
| --- | --- |
| `withTransforms` | `true` applies the source panel's transforms to the results before the panel's own `transform` list. |
| `adHocFilters` | `true` filters the reused rows in the browser by the selections of every ad hoc variable of the dashboard. See the list after this table. |

The `adHocFilters` option filters after the source panel's transforms, when `withTransforms` is set, and before the panel's own transforms.
It works as follows:

- A filter keeps the rows whose field named by its key passes the operator.
  The operators `=`, `!=`, `=~`, and `!~` match the whole value for regular expressions.
  The operators `<` and `>` skip empty cells.
- The variable's base filters apply too.
- Groups and `or` combine as for queries.
- A frame with no field of that name is left as it is.

The panel's `overrides` match the source's query refs.
A reusing query can set `hide`, which leaves the panel without data.
The response of a reusing panel names the source in `meta.source_panel`.

## Field options, overrides and transforms

A data panel carries its display options directly.
An override repeats the same options for the series or fields that it matches.

The options fall into three groups:

- General options: `unit`, `decimals`, `min`, `max`, `fieldMinMax`, `thresholds`, `thresholdMode`, `color`, `colorMode`, `colorScheme`, `colorBy`, `displayName`, `noValue`, `mappings`, and `links`.
- Chart options: `style`, `fill`, `lineStyle`, `lineDash`, `lineColor`, `fillColor`, `pointColor`, `showValues`, `lineInterpolation`, `lineWidth`, `points`, `pointSize`, `pointShape`, `pointStrokeWidth`, `spanNulls`, `insertNulls`, `neutral`, `nullAsZero`, `barAlignment`, `barWidthFactor`, `barMaxWidth`, `thresholdsStyle`, `stack`, `axis`, and `hidden`.
- Axis options: `axisLabel`, `axisSoftMin`, `axisSoftMax`, `scale`, `logBase`, `linearThreshold`, `axisCenteredZero`, `axisWidth`, `axisGrid`, `axisBorder`, and `axisColor`.

### Minimum, maximum and display names

With `fieldMinMax: true`, a gauge or bar gauge ranges each field by its own values when it has no `min` or `max`.
Without it, every field shares one range.
Other panel types already range each field by itself.

A `displayName` can use these references:

- `${__field.name}`, `${__field.displayName}`, `${__series.name}`, and `${__data.refId}`.
- `${__field.labels}`, and `${__field.labels.LABEL}`, where `LABEL` is a label name.
- Dashboard variables, as `$name`, `${name}`, `[[name]]`, and `${name:format}`.
  The `format` is `raw`, `csv`, `text`, `pipe`, `json`, `percentencode`, or `queryparam`.

When a variable has several selected values, the name joins them with a comma and a space.
A selection of All reads `All`.
A name that isn't known stays as written.

### Data links

A field has up to 20 `links`.
Each link has a `title`, a `url` of up to 2000 characters, and optionally `newTab` and `oneClick`.

A link with `oneClick: true` is a data link on stat, gauge, bar gauge, and table panels.
When it is the only data link, the whole tile, bar, gauge, or cell is the link.
On those panels, a field's actions show in the same menu after its links, and a bar gauge shows its actions in a menu of their own.
A `oneClick` action that is the field's only link or action runs from the whole tile, gauge, bar, or cell, after the same confirm dialog that a menu item opens.

A link `url` follows these rules:

- It is a relative address, or it starts with `http:`, `https:`, or `mailto:`.
  The server refuses any other scheme, `javascript:` and `data:` included, with `unsafe_link`.
  The issue path is `/links/N/url` for dashboard links, or the `url` of the panel, override, or canvas element link.
- A `url` that starts with a variable is checked when the web app draws it, and a link whose address is unsafe then isn't shown.
- It can use `${__url_time_range}`, which becomes `from=...&to=...` for the time range of the page.
- It can use `${__all_variables}`, which becomes `var-NAME=VALUE` for the selection of every dashboard variable.
  An All selection is written as `$__all`.
- It can use `${name:queryparam}` for one variable.

A link to `/dashboards/by-title?title=TITLE` opens the one dashboard that you can see with that title.
An exact match comes first, then a match that differs only in case.
The link carries `from`, `to`, and the `var-` parameters over.
When several dashboards or none match, the link opens the dashboards list filtered by the title.

### Lines and points

The following table lists the line and point options:

| Option | Meaning |
| --- | --- |
| `style` | `line` (the default), `bars`, or `points`. |
| `lineInterpolation` | `linear`, `smooth`, `stepBefore`, or `stepAfter`. Stacked series always draw linear. |
| `lineStyle` | `solid` (the default), `dashed`, `dotted` (round dots), or `square` (square dots as long as the line is wide). |
| `lineDash` | A dash length and a gap length in pixels, 1 to 100 each. It replaces the pattern of a dashed line. |
| `lineColor`, `fillColor`, `pointColor` | Fix the color of the line, the area fill, and the points. The fill is still drawn at the `fill` opacity. Each falls back to the series color. The legend and tooltip keep the series color. |
| `showValues` | `true` prints each visible point's value above it, formatted as the tooltip formats it. The panel leaves out a label that would touch the previous one. |
| `lineWidth` | From 0 to 10 pixels, 2 by default. 0 draws no line, so a filled series shows only its fill. |
| `points` | `auto` (the default), `always`, or `never`. `auto` draws a marker on samples with no neighbor. |
| `pointSize` | The marker diameter in pixels, from 1 to 40, 4 by default. It also sizes the markers of the `points` style. |
| `pointShape` | `circle` (the default) or `square`. An `xychart` panel draws both, and time series and trend panels draw the shape. |
| `pointStrokeWidth` | The width of the marker outline, from 0 to 20, 0 by default. |
| `nullAsZero` | `true` draws a series' missing values as 0. `false` by default. |

The `spanNulls` and `insertNulls` options control gaps:

- `spanNulls` is `false` (the default, so a gap breaks the line), `true` (every gap is joined), or a number of milliseconds (gaps up to that long are joined).
- `insertNulls` is a number of milliseconds or `true`.
  A series with a longer pause between two samples breaks its line there.
  `true` means longer than the query's own resolution, which is the step that the panel data reports for that query.
  A series that also sets `spanNulls` then joins only up to its own limit.
- A time series with neither `insertNulls` nor `spanNulls: true` breaks its line at any pause longer than the query's own resolution, as if `insertNulls` were `true`.
- A state timeline and a status history hold a state until the next sample.
  They break it only when `insertNulls` is set.
  The state then ends one interval, or the written number of milliseconds, after its last sample.

### Neutral value, bars, and threshold style

The following table lists the options for the neutral value, bars, and threshold style:

| Option | Meaning |
| --- | --- |
| `neutral` | The value that a gauge's bar grows from instead of the minimum, upward or downward to the value. A neutral value outside the range is held at the nearest end. |
| `barAlignment` | Puts a bar `before`, at the `center` (the default), or `after` its sample. |
| `barWidthFactor` | The share of the space between samples that a bar fills, from 0.05 to 1, 0.6 by default. |
| `barMaxWidth` | Caps a bar at 1 to 200 pixels, 64 by default. |
| `thresholdsStyle` | Draws the thresholds on the chart: `off`, `line`, `dashed` (the default), `area`, `line+area`, `dashed+area`, or `series`. With `series`, the line takes the color of the threshold band that its value is in. The first series on the left axis decides the style for the panel. |

### Axes

The axis options belong to the axis that a series draws on, and the first series on an axis decides its settings.
The following table lists them:

| Option | Meaning |
| --- | --- |
| `axisLabel` | Up to 100 characters of text beside the axis. |
| `axisSoftMin`, `axisSoftMax` | Widen the automatic range to include them, but never cut data. `min` and `max` are hard limits that win over them. |
| `scale` | `linear` (the default), `log`, or `symlog`. See the list after this table. |
| `axisCenteredZero` | Makes the range symmetric around zero. |
| `axisWidth` | Fixes the width of the axis in pixels, from 0 to 400. |
| `axisGrid` | Shows or hides the grid lines of the axis. By default, only the left axis draws a grid, or the right axis when there is no left axis. |
| `axisBorder` | Draws a line along the axis. |
| `axisColor` | `text` (the default) or `series`, where the axis takes the color of its first series. |

The `scale` values work as follows:

- `log` takes a `logBase` of 2 or 10, and 10 by default.
  The panel doesn't draw values at or below zero.
- `symlog` is linear within `linearThreshold` of zero, 1 by default, and logarithmic outside.

Only `timeseries`, `trend`, and `candlestick` panels draw the line style and axis options.
Other panel types ignore them, and a Grafana import reports them there.

### Series display and stacking

The following table lists the options for series display and stacking:

| Option | Meaning |
| --- | --- |
| `valueTransform` | `negativeY` draws a series below zero, mirrored, while the legend and tooltip keep its real values. `constant` draws a flat line at the series' first value. |
| `hideInLegend`, `hideInTooltip` | Leave a series out of the legend or the tooltip, but keep it drawn. |
| `hidden` | Leaves the series out of the chart. |
| `stackGroup` | Up to 50 characters, `A` by default. A series stacks only with the others of the same group. |
| `fillBelowTo` | The name of another series. The panel fills the area between the two in the series' color at its `fill`, or at 20% when `fill` is 0. The option is ignored for a stacked series, or for a name that no series has. |

Only `timeseries` and `trend` panels draw these five options.
A percent stack always uses a 0 to 100% axis, whatever the scale.

### Table cells and columns

A `table` panel also takes `cell`, which sets how a column draws its cells.
The `type` of a cell is one of these values:

| Type | Meaning |
| --- | --- |
| `auto` | The plain cell, colored by thresholds and colored mappings. |
| `text` | Text colored by the threshold, mapping, or field `color`. |
| `background` | A cell filled with that color, with text chosen for contrast. `wholeRow` fills the whole row. |
| `gauge` | A bar over the column's range. `gaugeStyle` is `basic` or `lcd`. |
| `sparkline` | A mini chart of an array of numbers, such as the `Trend` column of a `timeSeriesTable` transform. The chart uses the column's `style`, `fill`, `lineInterpolation`, `lineWidth`, `points`, `pointSize`, `spanNulls`, `min`, `max`, `axisSoftMin`, and `axisSoftMax`. |
| `json` | A disclosure with the pretty-printed value. |
| `image` | The value is an `https` address, drawn through the server, with `imageAlt` and `imageTitle`. |
| `links` | The field's data links as anchors. |
| `pill` | The value split on commas into labels. |
| `actions` | One button per field action, with the value kept for screen readers. |
| `markdown` | The value drawn as sanitized Markdown, with the same renderer as a text panel. It shows one line unless `dynamicHeight` is `true`, which lets the cell grow up to the table's `maxRowHeight`. |

The `valueMode` option (`color`, `text`, the default, or `hidden`) sets how a gauge or sparkline cell shows its value.
The `wrap` option lets the cell's text wrap onto several lines.
A column's field actions also show in the menu beside its cell's value, and a one-click action runs from the whole cell.
Other panel types ignore `cell`, and the agent's prompt doesn't list it.

A `table` column also takes these options:

| Option | Meaning |
| --- | --- |
| `width`, `minWidth` | From 20 to 2000 pixels. See the paragraph after this table. |
| `align` | `auto` (the default) right-aligns numbers and left-aligns the rest. `left`, `center`, and `right` set the alignment. |
| `filterable` | A button in the header opens a checklist of the column's distinct values, and keeps the rows that match. |
| `inspect` | A button in every cell opens its full value in a dialog. |
| `hideHeader` | Hides the header text visually, and screen readers still read it. |
| `wrapHeader` | Wraps the header text onto several lines. |
| `fieldDescription` | A tooltip on the column header. The name differs from the panel's `description` because field props sit beside it on the panel. |
| `tooltipField`, `tooltipPlacement` | `tooltipField` shows the value of another field in the same row as a tooltip on this column's cells. `tooltipPlacement` is `auto` (the default), `top`, `bottom`, `left`, or `right`. |

A column with `width` has exactly that width.
The other columns share what is left, and never get narrower than their `minWidth`.
The table scrolls sideways when the columns don't fit.
When none of them set a width, the browser sizes the columns from their content.

### Colors

The `colorMode` option chooses how a color is picked:

| Mode | Meaning |
| --- | --- |
| `palette` | The series palette. The default when no `color` is set. |
| `paletteByName` | A palette color from a stable hash of the series name, so a series keeps its color when others come and go. |
| `fixed` | The `color`. The default when one is set. |
| `shades` | The `color` in a step lighter or darker for each series. |
| `thresholds` | Each series takes the color of the threshold that its value reaches. |
| `scheme` | Each value or series takes a color from the ramp that `colorScheme` names. The color depends on its place between the field's `min` and `max`, otherwise the data range. |

The `colorScheme` option is one of `greenYellowRed`, `redYellowGreen`, `blueYellowRed`, `yellowRed`, `bluePurple`, `yellowBlue`, `blues`, `reds`, `greens`, `purples`, `oranges`, `viridis`, `magma`, `plasma`, `inferno`, `cividis`, or `warm`.
Every ramp is built from the theme's own colors, so light and dark themes follow it.

The `colorBy` option is the value of a series that picks its color under `thresholds` and `scheme`: `last` (the default), `min`, or `max`.

The panel types draw the modes as follows:

- Time series and trend panels draw every `colorMode`.
- Stat, gauge, bar gauge, table cells with colored values, bar chart, and XY chart draw `scheme`.
- Stat, gauge, bar gauge, table, bar chart, pie chart, and XY chart already color values by their thresholds.

### Value mappings

The `mappings` option changes how a value is shown.
A field has up to 50 mappings, and each can set a `text` of up to 200 characters, a `color`, or both.
Each mapping matches in one of four ways:

| Match | Meaning |
| --- | --- |
| `value` | A text of 1 to 200 characters that equals the value, or the number that it spells. |
| `range` | A pair `[from, to]` of numbers, with both ends included. Either number can be `null` for no limit. |
| `regex` | A pattern of up to 500 characters. |
| `special` | One of `null`, `nan`, `empty`, `true`, or `false`. |

The first mapping that matches wins.
Only a `special` mapping matches a missing, `NaN`, or empty value.
When none does, a missing or empty value shows `noValue`, up to 100 characters, or a dash, and `NaN` shows `NaN`.

### Thresholds and color names

A field has 1 to 10 thresholds, strictly ascending by `value`.
The first step can leave out `value` to act as the base color.

The `thresholdMode` option is one of these values:

- `absolute`, the default, where each `value` is in the field's unit.
- `percentage`, where each `value` is a percent of the range from the field's `min` to its `max`.

A color is `ok`, `info`, `warning`, `critical`, `text`, or a `#rrggbb` hex value.
The `text` color is the theme's text color, which follows the light and dark themes.

Beside a stat, gauge, or bar gauge value, the panel names a step colored `ok`, `info`, `warning`, or `critical` by that word.
It names a step with any other color by its value in the field's unit, such as `80%`.

### Units

A unit is one of the Grafana unit IDs that the schema lists, such as `reqps`, `s`, `bytes`, `percentunit`, or `radbq`.
A Spec can use any of them, although the agent's prompt lists only the common IDs and `suffix:` and `prefix:`.

A unit can also be custom text:

| Form | Meaning |
| --- | --- |
| `suffix:TEXT`, `prefix:TEXT` | 1 to 20 characters of text after the number or before it. |
| `time:FORMAT` | A date format, with 1 to 40 characters. |
| `si:SYMBOL` | A symbol that scales by 1000 with SI prefixes. For example, `si:mF` starts at milli. |
| `count:TEXT` | Text after a K, Mil, or Bil scaled number. |
| `currency:SYMBOL` | A symbol before a scaled number. |

### Reducers

A reducer turns a field into one value.
The places that use one are the `reduce` of a stat, gauge, bar gauge, pie chart, or canvas, a legend value, a table footer, and a `reduce` or `groupBy` transform.

The following table lists the reducer names:

| Group | Names |
| --- | --- |
| Common | `last`, `lastNotNull`, `first`, `firstNotNull`, `min`, `max`, `mean`, `median`, `sum`, `count`, `range`, `delta`, `diff`, `stdDev`, `distinctCount`, and `changeCount`. |
| Further | `variance`, `step`, `diffperc`, `logmin`, `countAll`, and the percentiles `p1` to `p99`. |
| Not numbers | `allIsNull`, `allIsZero`, `allValues`, and `uniqueValues`. Legend values and the `reduce` and `groupBy` transforms take them, and an override's `value` match takes `allIsNull` and `allIsZero`. |

The reducers `last`, `lastNotNull`, `first`, and `firstNotNull` can pick a NaN or infinite value, and `count` counts one.
Every other number reducer leaves them out.

### Overrides

An override has a `match` and at least one option to apply.
The `match` selects by `query` (a `ref`), `series`, `seriesRegex`, `field`, `fieldType`, `value`, or `fields`.
A panel has at most 50 overrides.

Two kinds of match need more detail:

- A `value` match selects the number fields whose `reducer` result compares to `value` with `op`: `eq`, `neq`, `lt`, `lte`, `gt`, or `gte`.
  A `value` reducer can also be `allIsNull` or `allIsZero`, whose true result compares as 1 and false as 0.
- A `fields` match selects by position: `first` is the first field of each frame, `firstTime` is the first time field of each frame, and `all` is every field.

### Transforms

The `transform` field is an ordered list of up to 20 steps.
The steps reshape the result in the browser after the query runs.
Every step can carry `queries`; see [Using transforms](#using-transforms).

The following steps are the first group:

| Step | Fields |
| --- | --- |
| `merge`, `seriesToRows` | Take only `queries`. |
| `organize` | `exclude`, `rename` (a map from the old name to the new one), and `order`, up to 100 each. |
| `reduce` | `reducers` (1 to 10) and a `mode` of `seriesToRows` (the default, one row per series) or `reduceFields` (each number field reduced where it is). A number reducer gives a number field, `allIsNull` and `allIsZero` give a true or false field, and `allValues` and `uniqueValues` give a text field. |
| `joinByField` | The `field` to join on and a `mode` of `outer` or `inner`. |
| `filterFieldsByName` | `include`, `includeRegex`, `exclude`, and `excludeRegex`. |
| `calculateField` | An `alias` for the new field, and an `expr` such as `Value #A * 2`, or `reduceRow` to reduce each row. |
| `sortBy` | A `field` and `desc`. It sorts NaN after every number and empty values last in either direction, and `-Inf` and `+Inf` as the lowest and highest numbers. |
| `limit` | A `count` from 1 to 100000. |

### Field and row transform steps

Seven more steps reshape single fields and filter rows:

| Step | Fields |
| --- | --- |
| `convertFieldType` | `conversions`, each with a `field` and a `to` of `number`, `string`, `time`, `boolean`, `enum`, or `other`, and optionally `dateFormat` and `joinWith`. |
| `formatString` | A `field` and a `format` of `upper`, `lower`, `title`, `trim`, `substring`, `sentence`, `pascal`, `camel`, `snake`, or `kebab`. For `substring`, `start` and `end` are from 0 to 10000. |
| `formatTime` | A `field`, a date `format` made of `YYYY YY MM M DD D HH H hh h mm ss SSS A a`, and `utc`. |
| `renameByRegex` | A `regex` and `renameTo`, where `$1` is a captured group. |
| `filterByValue` | See the list after this table. |
| `filterByRefId` | `include` lists the query refs to keep. |
| `extractFields` | A `field`, a `format` of `auto`, `json`, `kvp`, `delimiter`, or `regexp`, and `paths`, `delimiter`, `regex`, `replace`, and `keepTime`. |

The `filterByValue` step takes these fields:

- `keep` is `include` or `exclude`, and `match` is `any` or `all`.
- `filters` holds up to 20 entries.
  Each has a `field`, an `op`, and a `value`, or `from` and `to` for `range`.
  The `op` is `gt`, `gte`, `lt`, `lte`, `eq`, `neq`, `null`, `notNull`, `regex`, or `range`.
- A comparison or `eq` never matches NaN, so `neq` keeps it.
  The values `+Inf` and `-Inf` compare as numbers.

### Label and layout transform steps

Eight more steps reshape frames by their labels and layout:

| Step | Fields |
| --- | --- |
| `labelsToFields` | A `mode` of `columns` or `rows`, `include` to keep some labels, and `valueLabel` to name the value field after a label. |
| `joinByLabels` | `value` is the label whose values become columns, and `on` lists the labels to join on. |
| `partitionByValues` | `fields`, `keepFields`, and `naming` of `labels`, `name`, or `append`. |
| `prepareTimeSeries` | A `format` of `wide`, `many`, or `long`. |
| `timeSeriesTable` | One row per series with a trend and a reduced value. `stats` chooses the reducer for each query ref, and `lastNotNull` by default. |
| `rowsToFields` | Each row becomes a field. `mappings` map a column `field` to `name`, `value`, `unit`, `min`, `max`, `decimals`, `displayName`, `noValue`, or `color`. |
| `configFromData` | Reads field settings from the frame of the `configQuery` ref. `mappings` map a `field` to `unit`, `min`, `max`, `decimals`, `displayName`, `noValue`, or `color`, with an optional `reducer`. The step applies them to the number fields, or to the fields that `applyTo` matches. |
| `concatenate` | Puts the fields of every frame side by side. `nameMode` is `drop`, `field`, or `label`, and says where the frame name goes. With `label`, `nameLabel` names the label. |

### Grouping and computing transform steps

Seven more steps group rows and compute new data:

| Step | Fields |
| --- | --- |
| `groupBy` | See the list after this table. |
| `groupToNestedTable` | The same `by` and `aggregate`. The rows of each group go in a nested table that opens from the row and scrolls inside itself past 10 rows. `hideHeaders` drops its header. |
| `groupingToMatrix` | A matrix of the `row` field by the `column` field, holding the `value` field. The first three fields are the default. `empty` is `empty`, `zero`, `true`, or `false` for cells without data. |
| `heatmap` | See the list after this table. |
| `histogram` | Counts every number field into `bucketCount` or `bucketSize` buckets, shifted by `bucketOffset`, or counts all of them together with `combine`. |
| `regression` | A least squares `model` of `linear` or `polynomial`, with a `degree` of 1 to 5, 2 by default. The fit goes from the `x` field to the `y` field. The step adds a series named after the `y` field and "regression", at `predictions` evenly spaced points. |
| `transpose` | Fields become rows and rows become fields. `firstName` names the first column, `restName` names the others, and `empty` fills missing cells. |

The `groupBy` step works as follows:

- It makes one row per distinct combination of the `by` fields.
- `aggregate` entries each hold a `field` and its `reducers`, and each reducer gives a `FIELD (REDUCER)` column.
- The step keeps only those fields.
- A reducer here can be any reducer.
  So `allIsNull` and `allIsZero` give a true or false column, and `allValues` and `uniqueValues` give a text column.

The `heatmap` step counts the samples of the time series into the cells of a time column and a value row.
It takes these fields:

- `xBuckets` and `yBuckets`, each with a `mode` of `size` or `count` and a `value`.
- `yScale`, which is `linear`, `log`, `symlog`, or `ordinal`.
  With `ordinal`, each distinct value is its own row, in order of first appearance.
- `yLogBase`, which is 2 or 10.
- `xScale`, which is `linear`, `log`, or `symlog`, and `xLogBase`, which is 2 or 10.
- `keepOriginalData`, which puts the original frames before the output.

The step gives one output row per non-empty cell, with `xMin`, `yMin`, `yMax`, and `count`.

### Location transform steps

Two steps add locations to rows so that a map can draw them:

- `fieldLookup` looks up the `lookupField` text field by name or code in the built-in `gazetteer`, and adds `lat` and `lon` fields.
  The default lookup field is the first text field, and the gazetteer is `countries` (the default) or `usa-states`.
  The fields are empty where nothing matched.
- `spatial` has a `source` that says where a row is, and an `action`.

The `mode` of a `spatial` source is one of these values:

- `auto`, the default, takes fields named `lat`, `latitude`, `lon`, `lng`, or `longitude`, otherwise a field named `geohash`.
- `coords`, `geohash`, and `lookup` name the fields.
  A lookup takes a `gazetteer`.

The `action` of a `spatial` step is one of these values:

- `prepare`, the default, adds `lat` and `lon`.
- `calculate` adds a field that `field` names.
  The `calc` is measured from the previous located row, and is one of these values:
  - `heading`, in degrees, the default.
  - `distance`, in meters.
  - `area`, in square meters of the polygon that the rows outline, repeated on every row.
- `modify` takes a `modify` value:
  - `lineBuilder`, the default, turns each row into a two-row frame from the `source` to the `target` location.
  - `asLine` keeps the located rows in order for the map's route layer.

A lookup step waits for its gazetteer to load and changes nothing until it has loaded.

### Options added to the first transform steps

The first steps take more options:

| Step | Added options |
| --- | --- |
| `organize` | `include` keeps only the listed fields, before `exclude`, `rename`, and `order`. |
| `reduce` | `includeTime` reduces the time field too. `labelsToFields` adds each label as a column. `fields` or `fieldsRegex` reduces only those number fields. |
| `joinByField` | The `mode` `outerTabular`, an outer join that keeps repeated keys as separate rows instead of pairing them. |
| `filterFieldsByName` | `variable` keeps the fields that the variable's selection names. An unset selection or All keeps every field. |
| `sortBy` | `then` holds further `field` and `desc` keys that break ties. |
| `limit` | `count` can be `${name}` to read the row count from a variable. An unset selection or All keeps every row. |
| `calculateField` | Several options. See the list after this table. |

The `calculateField` step adds these options:

- `unary`, with an `fn` of `abs`, `exp`, `ln`, `floor`, `ceil`, or `round` on a `field`.
  The first number field is the default.
- `index`, which gives the row number, or with `percentile` its place from 0 to 1.
- `cumulative`, a running `sum` or `mean` of a `field`.
- `window`, a moving `mean`, `stdDev`, or `variance` of a `field` over `size` rows, or over a `share` of the rows.
  The `align` is `trailing` or `centered`.
- `replace`, which keeps only the time field and the new field.
- The operators `%` and `^` in `expr`.
- Field names with spaces in `expr`.
  Write spaces around the operator, as in `Value #A (lastNotNull) - Value #B (lastNotNull)`.
  A name that holds its own ` - ` is ambiguous, and you can't use it.
- `include`, with `reduceRow`, lists the names of the number fields to reduce.
  The step skips names that the frame lacks.

### Using transforms

Any step can carry `queries`, a list of query refs.
The step then reshapes only the frames of those queries and passes the others through unchanged.
A list that matches no frame changes nothing.

Field names match a field's name or its series name.
A step that names a field that the data doesn't have changes nothing.
Prefer a query that returns the shape that you need, and use a transform when it can't.

## Rows and repeats

A `row` panel has a `title`, a `gridPos`, a `collapsed` flag, and its child panels in `panels`.
The children are always nested in the row, whether it is collapsed or not, and each keeps its own `gridPos`.

The `repeat` field on a data panel or a row names a variable.
The web app draws one copy for each selected value, and All means every value of the variable.
The variable must be declared.

A data panel also takes these fields:

- `repeatDirection` is `h` or `v`.
- `maxPerRow`, from 1 to 24, sets how many copies share a row.
  The default is 4.

The web app draws at most 50 copies and adds a note when it leaves values out.

## Validation

A save checks a document in layers:

1. The schema rejects unknown or malformed fields.
2. Further rules reject what a schema can't express, such as duplicate panel IDs or variable names, overlapping panels, thresholds that don't ascend, and references to undeclared variables.
3. The server checks that every datasource `uid` is configured, and runs the queries; see [How the agent builds a dashboard](agent.md).

The server refuses a document that fails a check with `422` and the code `invalid_spec`.
The body lists the problems in `issues`, at most 50.
Each issue has a path into the document, a code, and a message.
When there are more problems, the last entry is `too_many_issues`, and it says how many the server left out.

## Where the schema is

The schema is `spec/schema/observespec.v0.json` in the repository.
Its `$id` is `https://slashobserve.com/schemas/observespec.v0.json`, and the documentation site publishes it at that address, so editors and validators can fetch it there.
Over MCP, `get_spec_guide` returns the authoring guide, the schema and an example for a model that has not seen them (see [MCP](../use/mcp.md)); inside an agent run it returns only the schema.

A document can't carry a `$schema` field, because the schema refuses unknown fields.

## Related resources

How-to guides:

- [Dashboards as code](../use/dashboards-as-code.md) to keep documents in Git and apply them from a CI job.
- [Edit a panel](../use/edit-panel.md) to change a panel and save a version.
- [Import Grafana dashboards](../use/import-grafana.md) for what each Grafana option becomes.
- [MCP](../use/mcp.md) to read and write documents from an agent of your own.

Concepts:

- [Datasources and variables](datasources-and-variables.md) for the fields that name a datasource and a variable.
- [Versions](versions.md) for how a saved document becomes a version.

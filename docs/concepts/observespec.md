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

`specVersion`, `title`, `time`, and `panels` are required.
The rest is optional, and an absent field means its default.
The following table lists the fields of the dashboard:

| Field                  | Meaning                                                                                                                                                                                                             |
| ---------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `title`                | 1 to 200 characters.                                                                                                                                                                                                |
| `description`          | Up to 2000 characters.                                                                                                                                                                                              |
| `tags`                 | Up to 20 unique tags of 1 to 40 characters: lowercase letters, digits, `_`, `.` and `-`, each starting with a letter or digit.                                                                                                                                |
| `time`                 | The default range, `from` and `to`. A value is relative, such as `now-6h`, `now-1d/d` or `now/fy`, or an RFC 3339 time.                                                                                             |
| `refresh`              | An auto-refresh interval such as `30s`, `1m`, `1h` or `1d`.                                                                                                                                                         |
| `timePicker`           | What the time picker offers: `hidden` removes it, `refreshIntervals` (1 to 20) replaces the auto-refresh choices and `quickRanges` (1 to 30 of `display`, `from` and `to`) the preset ranges. A `refresh` that isn't in `refreshIntervals` is still allowed, and the default choices are `5s`, `10s`, `30s`, `1m`, `5m`, `15m`, `30m`, `1h`, `2h` and `1d`.                       |
| `liveNow`              | `true` refreshes the dashboard every 5 seconds until someone picks another interval, when `refresh` is absent; a `refresh` wins.                                                                                                                                |
| `timezone`             | `browser`, `utc` or an IANA zone such as `Asia/Kolkata`. Relative times resolve in this zone, and every panel draws its times in it unless the panel sets its own `timezone`.                                        |
| `weekStart`            | The first day of the week for `now/w`: `monday` (the default), `sunday` or `saturday`.                                                                                                                              |
| `fiscalYearStartMonth` | The month the fiscal year starts in for `now/fy` and `now/fQ`, from 0 (January, the default) to 11 (December).                                                                                                      |
| `nowDelay`             | How far behind the real time `now` is for every relative time, such as `30s` or `1m`, in seconds, minutes or hours.                                                                                                                               |
| `cursorSync`           | How hovering one time chart shows on the others: `off`, `crosshair` or `tooltip`.                                                                                                                                   |
| `variables`            | Up to 20 [variables](datasources-and-variables.md#variables).                                                                                                                                                       |
| `links`                | Up to 20 links: a `title` with a `url` (and optionally `newTab`, `keepTime`, `includeVars`, `tooltip`), or `"type": "dashboards"` with `tags` to list the other dashboards that carry every tag (`asDropdown` shows one menu). |
| `panels`               | 1 to 200 panels, counting the children of rows.                                                                                                                                                                     |

### Relative times

A relative time is `now`, optionally moved by an offset such as `-6h` or `+1d`, and optionally rounded with a slash and a unit, such as `/d`.
The units are `s`, `m`, `h`, `d`, `w`, `M`, and `y`; rounding also takes `fy` (the start of the fiscal year) and `fQ` (the start of the fiscal quarter).
Rounding a `from` goes to the start of the period and rounding a `to` goes to its last millisecond, so `now/d` to `now/d` is the whole of today.

Days, weeks, months, years and every rounding are calendar steps in the dashboard's `timezone`, so `now/d` starts at midnight in that zone and a day that changes the clock lasts 23 or 25 hours.
Seconds, minutes and hours are exact durations.
With `browser`, the web app sends the browser's zone to the server; without a zone, and with `utc`, times resolve in UTC.
A range query's step is aligned on the wall clock of the same zone, so a 1 day step starts at midnight there and an hourly step in `Asia/Kolkata` starts on the hour of Indian time.
`nowDelay` moves `now` back before anything else, for both ends of the range.

## Panels and layout

### Ids and grid position

Every panel has an `id`, a `type`, and a `gridPos`.
An `id` starts with a letter, continues with letters, digits, `_`, or `-`, is at most 64 characters, and is unique across the whole dashboard, row children included.

`gridPos` places a panel on a grid 24 columns wide with `x` (0 to 23), `y` (0 to 10000), `w` (1 to 24), and `h` (1 to 100).
`x + w` can't exceed 24, and panels can't overlap.

### Responsive layout

The web app draws every panel at its saved `gridPos` when the screen is wide enough for it.
When a panel would be narrower than its type reads well at, about 160 pixels for a stat, 180 for a gauge, 240 for a chart and 300 for a table, the panels beside it wrap onto more lines and widen to fill the grid; below 768 pixels every panel takes the full width.
This changes only what you see, because the saved `gridPos` stays as it is, and the layout editor always shows it.

A panel with `responsive: false` keeps its saved size at every width down to the single-column view; it can move to another line when a panel beside it wraps, but it is never widened.
A save that changes an existing panel's width or height sets `responsive: false`, whether the change comes from the layout editor, the panel editor, the agent, MCP, or the CLI.
A new panel, an import, and a restored version keep what they carry.
The panel menu's **Keep this size** sets it, and **Make responsive** removes it.

### Panel types

A data panel also has a `title` (up to 200 characters), a `datasource`, and `queries`.
A `table`, `logs`, `nodeGraph`, `traces`, `flamegraph`, `geomap`, or `alertlist` panel always runs its queries as instant queries, whatever `instant` says.
A data panel's `type` is one of `timeseries`, `stat`, `gauge`, `bargauge`, `table`, `piechart`, `heatmap`, `histogram`, `state-timeline`, `logs`, `barchart`, `status-history`, `trend`, `xychart`, `candlestick`, `nodeGraph`, `traces`, `flamegraph`, `geomap`, `canvas`, or `alertlist`.
The agent's prompt lists only the common options of each type, and a Spec can use any option that the schema has.
The other panel types are:

- `text`, which holds up to 20,000 characters of Markdown in `content` (required), rendered sanitized.
  - An image in the Markdown loads through the server, and only from an https address on an allowed domain (see [Outbound access](../operate/outbound-access.md#images-and-geojson)); otherwise the panel shows its alt text.
  - Its optional `mode` is `markdown` (the default), `html` (sanitized HTML) or `code` (the content shown as code, with `code.language` and `code.lineNumbers`).
  - `code.language` is `plaintext`, `json`, `yaml`, `xml`, `sql`, `go`, `typescript`, `markdown`, or `html`.
  - People and Grafana imports can write `html`; the agent and MCP clients can't (see [Maps, canvases and actions](#maps-canvases-and-actions)).
  - In `markdown` and `html` modes HTML is cleaned before it is drawn: scripts, styles, forms, embedded frames, SVG and event handlers are removed, links keep only http, https and mailto addresses, and every image loads through the server.
  - Inline `style` attributes keep colours, fonts, spacing, borders, sizes and simple layout, and drop positioning, backgrounds with images, `var()` and anything that loads a resource.
  - Whatever the HTML draws stays inside its panel.
  - Variable values are inserted as text in all three modes, never as HTML.
- `dashlist`, which lists other dashboards on this server.
  Its `display` takes `query` (text to match, up to 200 characters), `tags` (up to 10), `limit` (1 to 100, 10 by default), and `keepTime` and `includeVars`, which carry the time range and the variable selections into each link.
- `news`, which lists the latest items of one RSS or Atom feed.
  Its `display.feedUrl` is an `https` address of up to 2000 characters, and the server fetches it only when its domain is on the outbound allowlist (see [Outbound access](../operate/outbound-access.md#news-feeds)).
- `dashlist` and `news` have no datasource and no queries.
- `row`, described below.
- `placeholder`, which only the importer writes.
  It carries the `reason` the panel could not be converted (up to 500 characters) and the Grafana `sourceType` (up to 100).
  The agent can move or delete one but never creates or edits one.

### Panel timezone, time overrides and step

A data panel can set its own `timezone` (`browser`, `utc`, or an IANA zone), which draws that panel's times in this zone instead of the dashboard's, and the queries keep the dashboard's range and zone.

A data panel can also set these fields:

- `timeFrom` (such as `now-1h`) and `timeShift` (such as `1d`), which override the dashboard's time range (the panel header names the override, and `hideTimeOverride: true` hides that note without changing the queries).
- `interval` (the same forms as a query's) and `maxDataPoints` (10 to 11000), which shape the step of its queries.
- `description` (up to 2000 characters), `transparent: true` to draw it without a border or background, and `titleHidden: true` to keep the title as the panel's name for menus and screen readers without showing it.
- `display`, a small set of options that depend on its type, such as the legend of a `timeseries` or the `header` of a `table`.

### Time series, trend and candlestick display options

The legend of a `timeseries` or `trend` panel:

- is a `list` or a `table` (`legendMode`).
- can show `legendValues`, each any reducer (the percentiles `p1` to `p99` and `variance`, `step`, `diffperc`, `logmin`, and `countAll` among the numbers, and the four that aren't numbers: `allIsNull` and `allIsZero` answer true or false, `allValues` and `uniqueValues` list the values as text).
- sorts by a number reducer or by name (`legendSortBy`, `legendSortDesc`).
- takes a width when it sits on the right (`legendWidth`).
- hides all-zero or empty series (`legendHideZero`, `legendHideEmpty`).

`legend` is `bottom` (the default), `right`, or `hidden`, and `tooltip` is `single` (the default), `all`, or `hidden`.
When `legendMode` is absent the legend is a table if `legendValues` isn't empty and a list otherwise.
A panel with one series shows its legend only when `legendValues` isn't empty, since the legend then carries the values.

A `timeseries`, `trend`, or `candlestick` tooltip that lists all series:

- is sorted by `tooltipSort` (`none` for series order, `asc` or `desc`, which is the default).
- can drop zero values with `tooltipHideZeros`.
- can show the running total of a stacked series with `tooltipCumulative`.
- is clipped to `tooltipMaxWidth` and `tooltipMaxHeight` pixels (100 to 2000).

A `timeseries`, `trend`, or `candlestick` panel can hide its x axis with `xAxis: "hidden"` (`shown` by default).

A `candlestick` panel draws only its open, high, low, close and volume fields unless `includeAllFields` is `true`, which draws its other number fields as lines.
`flatColor` paints a candle whose open equals its close, a color token or a hex color, and adds a Flat swatch to the Up and Down legend; without it a flat candle takes the up color.
`mode` is `candles+volume` (the default), `candles` or `volume`, and `candleStyle` is `candles` (the default) or `ohlcbars`.
`colorStrategy` decides which candles are up: `open-close` (the default) compares the close with the same candle's open, and `close-close` compares it with the previous candle's close.
`upColor` (`ok` by default) and `downColor` (`critical` by default) are the candle colors.
`open`, `high`, `low`, `close`, and `volume` name the number field that holds each value; without a name the panel looks for a number field called that, in any case.
A `candlestick` legend takes the same `legendValues`, `legendMode`, `legendSortBy`, `legendSortDesc`, and `legendWidth` as a `timeseries` one; with legend values or table mode it lists every drawn series (open, high, low, close, volume and any extra) through the shared legend instead of the Up and Down swatches.

### Table display options

A `table` panel's `display` takes `header` (shown by default) and `footer` (up to 5 reducers, each shown as a footer row over the number columns), and also:

- `cellHeight` (`sm`, the default, `md` or `lg` row padding, or `auto`, which fits each row to its content).
- `maxRowHeight` (20 to 1000 pixels, the tallest an `auto` row or a `dynamicHeight` cell grows).
- `frameIndex` (0 to 99; the table shows only that frame when the data has several and no transform merges them, the last one when the index is past it, and every frame when absent).
- `typeIcons` (an icon for the column type before each header).
- `pagination` (pages of rows sized to the panel, with previous and next buttons).
- `frozenColumns` (0 to 10 columns from the left that stay in view while the table scrolls sideways, which also fixes the column widths).
- `sortBy` (a column name, as written in the header) with `sortDesc`, which set the sort the table starts with.
  In either direction NaN sorts after every number and empty cells sort last, while `-Inf` and `+Inf` sort as the lowest and highest numbers.
- `footerFields` (column names; the footer then covers only those columns).
- `footerCountRows` (a footer row with the number of rows).

The footer and the row count cover the rows left after filtering.

### Heatmap display options

A `heatmap` panel colors its cells with `colorMode`: `opacity` (the default) varies the opacity of `colorFill` (a semantic color; the first series color when absent), and `scheme` takes the color of the ramp `colorScheme` names (the same names as the field prop, `blues` when absent).
`colorSteps` (2 to 128) quantizes the colors into that many steps and is continuous when absent, `colorMin` and `colorMax` fix the counts that get the first and last color (the data otherwise; a scheme starts at the lowest count and opacity at zero), and `colorReverse` flips the ramp.
`colorScale` (`linear`, the default, or `exponential`) and `colorExponent` (0.1 to 2, 0.5 when absent) bend the opacity of the opacity mode only.

`cellGap` (0 to 25 pixels) and `cellRadius` (0 to 10) shape the cells, `showValues` (`auto` where the text fits, `always` or `never`, the default) writes each count in its cell, and `cellUnit` and `cellDecimals` format the counts in the cells, the tooltip and the color legend.
`hideBelow` (0 when absent) and `hideAbove` leave out cells whose count is at or below, or at or above, them, and those cells don't count toward the color range.

With `calculate` on, `xBuckets` and `yBuckets` choose the buckets: `{ "mode": "size", "value": 60 }` makes columns of 60 seconds (a y bucket is `value` wide in the unit of the data) and `{ "mode": "count", "value": 30 }` makes that many columns or rows; with no `value`, `size` picks a round step (about 16 rows, or the sample step for columns) and `count` keeps the default of 16 rows and one column per sample.

`yBucketScale` (`linear`, `log`, or `symlog`, else the heatmap's `yScale`) spaces the calculated rows and `yBucketLogBase` (2 or 10, 2 when absent) sets the base of the log and symlog scales; only calculated rows use them, because bucket series and ordinal rows are drawn at equal heights.
`xBucketScale` and `xBucketLogBase` do the same for the columns: a `log` or `symlog` scale spaces them by the logarithm of the time, with 16 columns when `xBuckets` has no count, and a `size` is then a step in scaled units and not seconds.
A heatmap panel whose data holds the output of the `heatmap` transformation (a frame with `xMin`, `yMin`, `yMax`, and `count`) draws those cells directly, whatever `calculate` says, and ignores the other frames.

`rowsLayout` says how bucket series are named: `auto` (the `le` label), `le` or `ge` (the series name is the upper or lower bound; `ge` rows are de-accumulated from above) or `unknown` (ordinal rows).
`rowsValue` names the field that holds the cell value when the data is already bucketed in rows: each frame that has a number field of that name keeps only that field.

`yUnit` and `yDecimals` format the row labels (the field's unit when absent), `yMin` and `yMax` crop the rows, `yReverse` puts the first row on top, and `yAxis` (`left`, `right`, or `hidden`), `yAxisWidth` (0 to 400 pixels) and `yAxisLabel` set the row axis.
`tooltip` is `single` (the hovered cell, the default), `all` (every row of the hovered column) or `hidden`; `tooltipHistogram` adds a bar per row for the hovered column, `tooltipColorScale` marks the count on the color scale, and `tooltipMaxWidth` and `tooltipMaxHeight` (100 to 2000 pixels) clip it.

`exemplars` (on by default) draws the exemplars of queries with `exemplar: true` as diamonds in `exemplarColor` (the foreground color when absent), placed by time and value.
`legend: "hidden"` removes the color legend under the chart.

### Traces display options

A `traces` panel filters the spans it draws.
A span matches when it satisfies every filter that is set: `spanSearch` (text found, in any case, in its service, operation, id, attribute keys or attribute values), `serviceNames` and `spanNames` (the span's service or operation is one of the names, or none of them with `excludeServices` or `excludeSpanNames`, which compare whole names), and `minSpanDuration` and `maxSpanDuration` (milliseconds, ends included).
The spans that don't match are dimmed and a note counts the matches, and `matchesOnly: true` hides them instead, keeping the indentation of the spans that stay.

`criticalPathOnly: true` shows only the spans on the critical path, the chain that decides how long the trace takes: from the end of the trace it takes the span that finishes last, then the span that finished last before that one started, and descends into each the same way, so spans that ran at the same time as a later-finishing sibling are left out; a span that ends after its parent, or starts after the parent ended, still counts.
When both options are on, only the spans that match and sit on the critical path stay.

### State timeline and status history display options

A `state-timeline` or `status-history` panel sizes its bars with `rowHeight`, the share of each row the bar fills (0.1 to 1), and a `status-history` panel sizes its cells with `columnWidth`, the share of each cell's width (0.1 to 1).
When either is absent the bar leaves a 2 pixel gap under it and a cell a 1 pixel inset on each side.

`mergeValues` (on by default) joins consecutive samples with the same value into one segment, and `alignValue` (`left`, `center`, or `right`) places a `state-timeline` segment's text.
`perPage` (1 to 100) shows that many rows at a time, with previous and next buttons and a page indicator, and the row height follows the rows on the page.

These two types take the same `legend`, `legendMode`, and `legendWidth` as a time series, where the legend lists the states and selecting one hides its segments, and `tooltip` (`single`, `all`, or `hidden`), `tooltipSort`, `tooltipHideZeros`, `tooltipMaxWidth`, and `tooltipMaxHeight`.
`legendValues`, legend sorting and legend calculations don't apply to them.

Their `fill` field prop (0 to 100) sets how opaque the bars are, and `lineWidth` (0 to 10) draws a border around them.
A timeline written without `fill` is opaque and one written without `lineWidth` has no border, and a `fill` of 0 is drawn opaque.
`spanNulls` joins a gap between two values into the earlier state: `true` joins every gap and a number joins gaps up to that many milliseconds.

### Values on stat, gauge, bar gauge and pie chart panels

A `stat`, `gauge`, `bargauge`, or `piechart` panel shows one value per number field, reduced by `reduce`.
Three optional `display` keys change that.

- `allValues: true` shows one value per row of each field instead, at most `limit` rows per field (1 to 5000, 5000 when absent), labelled by the first text field of the row, else the field's name when it has a single row, else the row's time, else its row number.
- `fields` picks the fields to show: a field name, or a pattern written between slashes such as `/^cpu/`, and `/.*/` for every field, text fields included.
  When `fields` is absent the panel shows the number fields.
  Time fields are never shown as values.

### Stat display options

A `stat` panel has more optional `display` keys.

- `justify: center` centers the name and the value in each tile.
- `titleSize` and `valueSize` set the font size of the name and the value in pixels (1 to 200), where the tile otherwise uses 13 and 28.
- `percentChange: true` shows the change between the first and last value of the range next to the value, with an arrow and, for screen readers, the words "up" or "down".
- `percentChangeColor` colors only the arrow: `standard` (up is green, down is red), `inverted` (the reverse) or `value` (the color of the value).
- `wideLayout: true` puts the name and the value on one row when a tile is at least 200px wide and twice as wide as it is tall; when it is absent or `false` the name sits above the value.
- `percentSize` sets the font size of the percent change in pixels (1 to 200), and `graphStyle: line` draws the sparkline as a line without the area under it (`area` by default).
- `graph` (on by default) draws that sparkline in each tile, and `graph: false` leaves it out.
- `textMode` is `value`, `name`, `valueAndName`, or `none`; `name` shows the name as the tile's text, and when it is absent the name appears with the value only when the panel has several tiles.
- `orientation` lays the tiles out in one row (`horizontal`), one column (`vertical`) or to fit the panel (`auto`, the default).

### Pie chart display options

A `piechart` panel has more optional `display` keys.

- `sliceLabels` is a list of `name`, `value`, and `percent` written on the slices that are big enough, with `titleSize` for the name and `valueSize` for the rest (1 to 200 pixels, 12 by default).
- Its legend takes `legend` (`bottom`, `right`, or `hidden`), `legendMode` (`list` or `table`), `legendShow` (a list of `value` and `percent`, both by default), `legendSortBy` (`name` or `value`), `legendSortDesc` and `legendWidth`, and clicking an entry hides its slice.
- Its tooltip takes `tooltip` (`single`, `all`, or `hidden`), `tooltipSort` (`none`, `asc`, or `desc`), `tooltipHideZeros`, `tooltipMaxWidth`, and `tooltipMaxHeight`.
- `pieType` is `pie` (the default) or `donut`.
- `sort` orders the slices by value: `desc` (largest first, the default), `asc` or `none` (the order of the data); the legend keeps the order of the data.

### Gauge and bar gauge display options

A `gauge` panel draws a marker at each threshold on its arc unless `thresholdMarkers` is `false`, and its `thresholdLabels: true` writes the value of each threshold, formatted with the field's unit, along the arc.
A gauge narrower than 120 pixels leaves those labels out, and one narrower than 160 pixels shortens its value to at most six characters, first with fewer decimals and then, for a number without a unit, with a K, Mil or Bil scale; a mapped text, the no-value text and a value that would round to zero stay as they are.

A `bargauge` panel draws its bars as `barStyle` `basic` (a filled track) or `lcd` (equal cells lit up to the value), horizontal or vertical by `orientation` (`auto` by default).
Its `valueMode` is `color` or `text`, which both draw the value in the foreground color with the threshold icon and word beside it, or `hidden`, which leaves the value out and keeps the threshold icon and word.
Its `namePlacement` is `auto` (the name over a horizontal bar and under a vertical one), `top` (over both), `left` (in front of a horizontal bar) or `hidden`, and `showUnfilled: false` leaves out the unfilled part of the track.

`minWidth` and `minHeight` keep each gauge or bar at least that many pixels (1 to 2000), the panel scrolls when they don't fit, and a bar gauge's `maxHeight` caps the height of a horizontal bar.
`titleSize` and `valueSize` set the size in pixels (1 to 200) of the name and the value text of a gauge or a bar gauge.

### Bar chart display options

A `barchart` panel takes its categories from the first text field, else the time field, unless `xField` names one.
When every frame holds one row, as an instant query returns, and `xField` is absent, each frame is one category, named by its text field or else by its series label (see [Queries and datasources](#queries-and-datasources)), and the bars of one number field form one series.

More `display` keys shape the bars and the labels:

- `orientation` is `auto` (the default), `horizontal` or `vertical`.
- `barWidth` (0.97 by default) and `groupWidth` (0.7 by default) are the shares of the space a bar and a group of bars fill, above 0 and at most 1.
- `barRadius` (0 to 0.5, 0 by default) rounds the bar ends as a share of the bar width, and `fullHighlight: true` highlights the whole category on hover.
- `colorByField` names a number field whose thresholds and colors color each bar.
- `xTickRotation` (-90 to 90 degrees, 0 by default), `xTickSpacing` (the least pixels between labels, 0 to 500, 0 for automatic: labels that would collide are slanted 45 degrees before any is left out) and `xTickMaxLength` (1 to 200 characters) shape the category labels.
- `valueSize` (6 to 100 pixels, 12 by default) sizes the value text.
- `legend`, `legendMode`, `legendValues` (up to 8 reducers), `legendSortBy`, `legendSortDesc`, `legendWidth` (40 to 2000), `tooltip`, `tooltipSort`, `tooltipHideZeros`, `tooltipMaxWidth`, and `tooltipMaxHeight` work as on a time series, except that `tooltipSort` defaults to `none` and there are no `legendHideZero`, `legendHideEmpty`, or `tooltipCumulative` options.
- `showValues` (`auto` where the text fits, `always` or `never`; `auto` by default) writes each bar's value on it.

### Histogram display options

A `histogram` panel counts every number field into buckets.
`bucketCount` (1 to 1000) or `bucketSize` (above 0) sets them, `bucketOffset` shifts them, and `combine: true` counts all fields together.
`stack` is `none`, `normal` (the default) or `percent`.
The legend and tooltip options are the same as a bar chart's, with `tooltip` `all` by default.

### XY chart display options

An `xychart` panel's `display` takes:

- `show`: `points` (the default), `lines` or `points+lines`.
- `xField`, the field on the x axis.
- `pointSize` (1 to 40, 5 by default), and `pointSizeMin` and `pointSizeMax` (1 to 100, 4 and 30 by default), the sizes of the smallest and largest points when a size field is mapped.
- `series`, up to 20 mappings that each pick a frame and its fields: `query` (a ref), `frame` (a frame name, or a pattern written between slashes), `x`, `y`, `size`, `color`, and `name`.
- `legend`, `tooltip` and their options, the same as a bar chart's.

A `trend` panel takes `xField` as well.

### Node graph and alert list display options

A `nodeGraph` panel's `layout` is `layered` (the default), `grid` or `force`, and `wheelZoom: true` zooms it with the scroll wheel.

An `alertlist` panel shows up to `limit` alerts (1 to 100, 20 by default) ordered by `sort` (`alphaAsc`, the default, `alphaDesc`, `importance`, `timeAsc`, or `timeDesc`).
Its `viewMode` is `list` (the default) or `stat`, which shows a count.

### Logs display options

A `logs` panel shows its lines newest first (`order`), with `wrap` and `showTime` off, and has more optional `display` keys.

- `showLabels: true` writes each line's unique labels after the time, and `showCommonLabels: true` writes the labels shared by every line once above the list; with one series every label is common.
- `details: false` turns off expanding a line, and `detailsMode: sidebar` shows the fields of the chosen line in a column beside the list instead of under the line.
- `prettify: true` indents a message that is a JSON object or array.
- `dedup` shows one line for messages the strategy counts as equal and writes "Repeated N times" beside it: `exact`, `numbers` (numbers are ignored) or `signature` (letters and numbers are ignored), `none` by default.
- `controls: true` adds a bar above the list to change the order, wrapping, time and deduplication while looking at the panel; the choices aren't saved.
- `fontSize: small` draws the lines at 11px, and `highlight: true` colors `key=value` pairs and upper case level words in a message.
- `lineFields` (1 to 20 names) builds each line from those fields, or labels, joined by a space instead of the message, and skips a name the data lacks.
- `showAttributes: false` hides the labels that `showLabels` writes on each line.
- `timePrecision: ns` writes the time with nine digits after the second, using the digits the time carries and zeros after the millisecond otherwise (`ms` by default).

## Maps, canvases and actions

These options are all optional.

### Geomap

A `geomap` panel can load map tiles and draw several layers.
Without `layers`, one marker layer is drawn from the panel's data with the flat options `location` (`auto`, the default, `coords` or `geohash`), `latField`, `lonField`, `geohashField`, `sizeField`, `colorField`, `markerSize` (1 to 100, 5 by default) and `markerSizeMax` (1 to 100, 15 by default).
Its `display` takes:

- `view`: `fit`, `world`, `coords` or a region (`north-america`, `south-america`, `europe`, `africa`, `west-asia`, `south-asia`, `south-east-asia`, `east-asia`, `australia`, or `oceania`).
- `basemap`: `outline` (the default), `carto`, `esri`, `osm`, `xyz`, or `none`, with `basemapTheme`, `basemapLabels`, `esriServer`, `basemapUrl` for `xyz`, `basemapAttribution`, and `basemapOpacity`.
  `basemapMinZoom` and `basemapMaxZoom` (whole levels from 0 to 18) are the zoom levels an `xyz` tile server serves: tiles are requested only at those levels, and outside them the nearest served level is scaled.
  `noRepeat: true` draws the basemap and tile layers once, instead of repeating the world sideways when it is narrower than the panel.
- `lat` (-85 to 85), `lon` (-180 to 180) and `zoom` (1 to 18), the centre and zoom of the `coords` view.
- `minZoom`, `maxZoom`, and `zoom`: `minZoom` and `maxZoom` are 0 to 18, `minZoom` can't exceed `maxZoom`, and when all three are set `zoom` lies between them.
- Fit and controls: `fitLayer`, `fitLastOnly`, `fitPadding`, `sharedView`, `showZoom`, `mouseWheelZoom`, `showAttribution`, `showScale`, `showMeasure`, `showDebug`, and `tooltip` (`details` or `none`).

### Geomap layers

`layers`: up to 10 layers, each with a `type` (`markers`, `heatmap`, `geojson`, `dayNight`, `route`, `photos`, `network`, `carto`, `esri`, `osm`, or `xyz`) and the options of that type, such as `query`, `location`, `latField`, `lonField`, `rules`, and `opacity`.

- A markers layer can draw a fixed label with `text` (or a label per row with `textField`, which wins when both are set), placed with `textOffsetX` and `textOffsetY` (pixels from -100 to 100), `textAlign` (`left`, `center`, or `right`) and `textBaseline` (`top`, `middle`, or `bottom`, measured against the marker center; without it the label sits below the marker).
- `fillOpacity` (0 to 1, 0.8 when absent) sets how opaque the marker symbols are inside the layer's `opacity`, and `symbolAlign` (`left`, `center`, or `right`) with `symbolVerticalAlign` (`top`, `center`, or `bottom`) moves each symbol by one marker radius against its point while the label stays on the point.
- `symbolField` names a field whose values pick the symbol of each row, by name (`circle`, `square`, `triangle`, `star`, `cross`, `x`) or by a path ending in `/<symbol>.svg`, and any other value draws a circle; it wins over `symbol`.
- `rotation` turns every marker by a fixed number of degrees (-360 to 360), and `rotationField` turns each marker by its own angle, wrapped around by default or stopped at -360 and 360 with `rotationMode` `clamp`; the field wins over `rotation`.
- `location` `wkt` reads the position from the field named by `wktField` (else a field called `wkt` or `geometry`): only `POINT (lon lat)` text places a marker, with an optional `SRID=...;` prefix and in any case, and rows holding lines, polygons or anything else count as having no location.
- `showLegend: true` lists the layer in the map legend at the bottom right: its name, then one swatch for a fixed color, one entry per threshold step (the lower bound in the field's unit, the base step as Base) when the color field has thresholds, else the smallest and largest color values; absent means no legend.
- A heatmap layer without `weightField` gives every point the `weight` (0 to 1, 1 when absent); with `weightField` the values are scaled by the largest value and then into `weightMin` to `weightMax` (0 to 100, 0 and 1 when absent), and a weight above 1 draws as 1.
- A network layer draws its edges in `edgeColor` when set, else in the node `color`, with `arrow` (`none`, `forward`, `reverse`, or `both`) and `lineWidth` (1 to 20).
- A heatmap layer's `radius` (1 to 100) and `blur` (0 to 100) are 15 when absent.
- A geojson layer reads `source` (`countries` or `usa-states`) or an https `url`, and styles what it draws by `rules`: up to 20 of a feature `property`, an `operation` (`eq`, `neq`, `lt`, `lte`, `gt`, or `gte`), a `value` and a `color` or `opacity`, where the first rule that matches a feature applies.
- `lookup` reads the position from `lookupField` through a `gazetteer` (`countries`, `usa-states`, or `airports`).
- A markers layer takes a fixed `color` and a `symbol` (`circle`, `square`, `triangle`, `star`, `cross`, or `x`), and every layer takes a `name` (up to 100 characters) and `tooltip`.
- A tile layer (`carto`, `esri`, `osm`, or `xyz`) takes `theme` (`auto`, `light`, or `dark`), `labels`, an Esri `server` (`streets`, `world-imagery`, `world-physical`, `topo`, `usa-topo`, or `ocean`), a `url` for `xyz` and an `attribution` of up to 200 characters.
- A day and night layer draws the sun when `showSun` is `true`, and the night in `nightColor`.
- A photos layer reads each photo from `imageField`, in a `shape` of `square` (the default) or `circle`, with a `border` of 0 to 20 pixels.
- A day and night layer shows the night at the end of the dashboard time range, or at its start with `nightAt` `from` (`to` when absent).
- A photos layer shows each whole photo inside its frame, or fills the frame and cuts the photo to it with `crop: true`, and `shadow: true` adds a drop shadow.
- When `layers` is set, the list is the whole layer set, so the flat marker options (`location`, `latField`, `lonField`, `geohashField`, `sizeField`, `colorField`, `markerSize`, `markerSizeMax`) are refused with `geomap_layers_conflict`.

### Canvas panels

A `canvas` panel takes a background (`backgroundColor`, `backgroundImage`, `backgroundSize`), a border (`borderColor`, `borderWidth`, `borderRadius`), `panZoom`, `infinitePan`, and `tooltip`.
An image is `{ "url": "https://..." }` or `{ "field": "<field>" }`.

A canvas panel holds up to 50 `elements` and up to 100 `connections`.
Each element has an `id`, a `kind` and a position in `left`, `top`, `width`, and `height`, which are percentages of the panel body from 0 to 100 (`width` and `height` above 0).
The kinds are `metric`, `text`, `rectangle`, `ellipse`, `icon`, `button`, `server`, `triangle`, `cloud`, `parallelogram`, `windTurbine`, `droneTop`, `droneFront`, and `droneSide`.

An element can also set:

- `placement`, with a `horizontal` of `left`, `right`, `leftright`, `center`, or `scale`, a `vertical` of `top`, `bottom`, `topbottom`, `center`, or `scale`, and the numbers `left`, `right`, `top`, `bottom`, `width`, and `height` they use.
  It wins over the percentages when present: the numbers are pixels of the panel body, or percent on an axis whose mode is `scale`.
- `field`, the field of the panel's data it is bound to.
- `fill`, `stroke`, `textColor`, `iconColor`, and `accentColor`, each a color, or `field` to take the bound field's threshold or mapping color.
- `borderWidth` (0 to 20 pixels), `radius` (0 to 100, 0 by default), `fontSize` (8 to 72, 14 by default), `align` (`left`, `center`, the default, or `right`), `valign` (`top`, `middle`, the default, or `bottom`) and `rotation` (-360 to 360 degrees).
- `backgroundImage`, `backgroundSize` (`original`, `contain`, `cover`, `fill`, or `tile`) and `image`, which are images as above.
- `icon`, the name of an icon (lowercase letters, digits and `-`, up to 64 characters), `server` (`single`, `stack`, `database`, or `terminal`) and `buttonStyle` (`primary`, `secondary`, `success`, or `destructive`).
- `rateField`, which gives a `windTurbine` its rate, and `yawField`, `rollField`, and `pitchField`, which give a `droneTop`, `droneFront`, and `droneSide` its angle.
- `links` and `actions`, up to 10 each, and `oneClick`.

An icon's `stroke` and `strokeWidth` (a whole number of pixels from 0 to 20, 0 by default) draw its outline; no outline is drawn while the width is 0.
`textTemplate` is a text of 1 to 200 characters whose `${...}` data references, such as `${__data.fields.cpu}` and `${__value.text}`, are replaced with the element's field values, and a reference to a missing field becomes an empty string; it is never combined with `text`.

A connection joins two elements by their ids in `from` and `to`, and can set `color`, `field`, `width` (1 to 10, 2 by default), `path` (`straight`, the default, or `curved`), `vertices` (up to 20 points of `x` and `y`, 0 to 100), `lineStyle` (`solid`, `dashed`, or `dotted`), `arrow` (`none`, `forward`, `reverse`, or `both`), and `widthField` with `minWidth` and `maxWidth` (1 to 10).

### Actions

An element's `actions` are HTTP requests that a person triggers from the panel:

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

An action follows these rules:

- A `url` is an `https` address with the host written out; `${name}` references can appear only after the host.
- `headers` and `query` take `name` and `value` pairs.
  Credentials and transport headers (such as `Authorization`, `Cookie` or a name containing `token`, `secret`, or `password`) are refused with `action_header_not_allowed`, because the server adds what it needs.
- The `url`, `body` and header and query values can reference declared variables, `__from`, `__to`, `__user.login`, `__user.email`, `__user.name`, `__user.id`, `__value.raw`, `__value.text`, `__value.numeric`, and `__data.fields.<field>`.
  Any other name is refused with `unknown_variable`.
- `oneClick` on an element (`action` or `link`) needs at least one action or link.
- A person with Edit on the dashboard runs an action, and the server sends it on their behalf to an allowed domain; see [Actions](../operate/outbound-access.md#actions).
  An action is sent as the latest saved version describes it, and it carries no credentials.
- `variables` lists up to 10 values the person types when running the action, each a `key` (letters, digits and underscores, starting with a letter, unique within the action) and a `name` for the form; `${key}` refers to the typed value in the `url`, `body` and header and query values, and shadows a dashboard variable of the same name.
- `method` is `GET`, `POST` (the default), `PUT`, `PATCH`, or `DELETE`, and `contentType` is `application/json` (the default), `text/plain` or `application/x-www-form-urlencoded`.
- `title` is up to 100 characters, `body` up to 10,000, `headers` up to 10 pairs and `query` up to 20, each with a `name` of up to 64 characters and a `value` of up to 1000, and `confirm` (up to 500 characters) is the question asked before it runs.
- `color` is the color of the action's button.
- `oneClick` (fields only; a canvas element keeps its own `oneClick`, and one set on a canvas element's action is refused with `invalid_reference`) makes a click on the cell, tile, gauge or bar run the action when it is the field's only link or action.

### Field actions

Field props take `actions` too (1 to 10), on any panel and on any override, with the same fields, and a stat tile, gauge, bar gauge or table cell offers them (the table cell type `actions` shows them as buttons).

### What the agent and MCP clients can't write

People and imports write HTML text panels, canvas actions and field actions.
The agent and MCP clients can't add or change them, and can't write HTML tags in any text panel: a save that does is refused with `html_not_allowed` or `action_not_allowed`.
They can still move or delete such a panel or element.

## Queries and datasources

### Query fields

A data panel has 1 to 26 `queries`.
A query has the text in `query` (1 to 20,000 characters) and, optionally:

- `ref`, its name for overrides, which defaults to `A`, `B`, `C` by position.
- `legend`, a template such as `{{pod}}`, up to 200 characters.
- `datasource`, to run this query on a datasource other than the panel's.
- `instant`, to ask for one value per series instead of a range.
- `format`, one of `timeseries`, `table`, `heatmap`, or `logs`.
- `interval`, the smallest step: a duration such as `30s`, or `${name}` naming an `interval` variable, which then gives the step the viewer selected, `$__auto` included.
- `intervalFactor`, a whole number from 2 to 10 that multiplies the query's step, as Grafana's resolution 1/N does.
- `exemplar`, on a Prometheus range query, to also fetch its exemplars, which a time series and a heatmap draw.
- `hide`, to keep the query out of the panel's data.

### Series labels

A Prometheus series without a `legend` is named like `up{job="api", pod="checkout-0"}`, and overrides, `fillBelowTo` and Grafana imports match that name.
Legend rows, tooltip rows and the categories of an instant bar chart show a shorter label instead when the panel has more than one series: the values of the labels that differ between its series, joined by a space in the label order of the first series, with the metric name first only when it differs, and `<no label>` for a series that has none of them.
Two series of different queries that end up with the same label show their query ref before it.

### Query language and macros

The query language follows the datasource: PromQL for Prometheus, a single SQL `SELECT` for ClickHouse, LogQL for Loki, TraceQL or a trace id for Tempo, `key=value` pairs or a trace id for Jaeger, and KQL for Elasticsearch and OpenSearch, with `lucene:` before a Lucene query and a body that starts with `{` for Query DSL.
`$name`, `${name}`, and `${name:format}` insert the value of a variable.
Macros such as `$__rate_interval` for Prometheus and `$__timeFilter(Timestamp)` for ClickHouse expand when the query runs, from the time range and step of the request.
On ClickHouse, `$__conditionalAll(condition, $variable)` writes `(condition)`, or `1=1` when the variable selects All.
`$__conditionalAll(condition, otherwise, $variable)` writes `(otherwise)` instead of `1=1` when the variable selects All, and the otherwise condition can't use that variable.

### Datasource selection

A datasource is a uid from the datasources file or `${name}`, naming a datasource variable.
When the panels of a dashboard read more than one datasource, each panel header names the datasources that panel reads; on a dashboard that reads one, no header names it.

### Ad hoc and group by variables

An `adhoc` variable filters Prometheus, Elasticsearch and OpenSearch queries automatically, and filters ClickHouse queries that leave out `$name` only when it sets `applyToAll`.

An `adhoc` variable's `default` and `baseFilters` are lists of up to 20 filters, each with:

- a `key`.
- an `operator` (`=`, `!=`, `=~`, and `!~`, plus `<` and `>` on ClickHouse, Elasticsearch and OpenSearch, which compare as numbers when both sides are plain numbers and as text otherwise).
- a `value`.
- an optional `condition` (`and`, the default, or `or`, on ClickHouse, Elasticsearch and OpenSearch).
- the chip texts `keyLabel` and `valueLabel`, which change what is shown and never what is filtered or put in the URL.

Filters combine left to right and `or` starts a new group, so `a, b, or c` means `(a AND b) OR c`.
`baseFilters` are always applied, never shown and never in the URL, and form one more group that is ANDed with the selected filters as a whole, so a selection can't loosen them.
Prometheus can only AND label matchers, so a Prometheus variable that uses `<`, `>`, or `or` makes its queries fail with an error that names it.

An `adhoc` variable can set `keys` (up to 100 unique names), which the filter picker offers instead of asking the datasource, and `listedValuesOnly: true`, which makes the picker accept a filter only when its key and value are picked from the lists it shows (the value list comes from Prometheus label values); absent means the viewer can enter any text.
A `groupby` variable can set `keys` (up to 100 unique label names) in the same way for its label picker.

### Other variable options

Variables take these further options:

- Any variable can set `skipUrlSync: true` to stay out of the URL: its selection isn't read from `var-<name>` and not written to it, and it starts from its default on every load.
- A `query` variable can set `staticOptions` (up to 50 `text` and `value` pairs, where a `value` can be empty) that are offered next to the query results, before them by default and after them or merged and sorted with `sort` through `staticOrder` (`before`, `after`, or `sorted`); an option with an empty `value` is never part of All.
  `refresh: "never"` runs no query and offers only the `staticOptions`.

See [Datasources and variables](datasources-and-variables.md).

## Expressions

A query can be an expression instead of datasource text: it has a required `ref` and an `expression` object, and no `query` or `datasource`.
The server computes it from other queries of the same panel, after they have run.
The `type` of the expression says what it does:

- `math` takes `math`, arithmetic over query refs written `$A` or `${A}`, such as `$A * 2` or `abs($A) / $B`.
- `reduce` takes an `input` ref and a `reducer` (`mean`, `min`, `max`, `sum`, `count`, `last`, or `median`), and turns each series into one number.
  `mode` says what happens to a value that isn't a number: `strict` (the default) gives no number for a series that has one, `dropNonNumbers` leaves it out, and `replaceNonNumbers` swaps it for `replaceWith`, which that mode requires and every other mode refuses.
- `resample` takes an `input` ref, a `window` such as `1m`, a `downsampler` (`mean`, `min`, `max`, `sum`, or `last`) and an `upsampler` (`pad`, `backfill`, or `fillNA`), and puts the series on a regular grid of that width.
- `threshold` takes an `input` ref, an `evaluator` (`gt`, `lt`, `withinRange`, `outsideRange`, `withinRangeIncluded`, or `outsideRangeIncluded`) and `params`, one number for `gt` and `lt` and a lower and an upper number for the range evaluators, and turns each number into 1 or 0.

A ref that the panel doesn't have, or expressions that depend on each other in a circle, are refused when the document is saved.
A query that an expression reads can set `hide` to stay out of the panel's data.
The server runs a hidden query only when an expression that is itself shown names it.

An expression that can't be computed, such as a `resample` whose input is a single number instead of a time series, fails with status `422` and the code `expression_error`.

## Reusing another panel's results

A panel can show the results of another data panel of the same dashboard, as Grafana's `-- Dashboard --` source does.
Its only query is `{"source": {"panel": "<id>"}}`, and it has no `datasource`, `interval`, `maxDataPoints`, `timeFrom`, or `timeShift` of its own, because it takes them from the source panel.
The source must be a data panel with queries that neither repeats nor itself reuses another panel, and a panel can't reuse itself.
The server runs the source panel's queries once, under the source's cache key, so both panels share one run.

`withTransforms: true` applies the source panel's transforms to the results before the panel's own `transform` list.
`adHocFilters: true` filters the reused rows in the browser by the selections of every ad hoc variable of the dashboard, after the source panel's transforms (when `withTransforms` is set) and before the panel's own: a filter keeps the rows whose field named by its key passes the operator (`=`, `!=`, `=~`, and `!~`, the regular expressions matching the whole value, and `<` and `>`, which skip empty cells), the variable's base filters apply too, groups and `or` combine as for queries, and a frame with no field of that name is left as it is.

The panel's `overrides` match the source's query refs.
A reusing query can set `hide`, which leaves the panel without data.
The response of a reusing panel names the source in `meta.source_panel`.

## Field options, overrides and transforms

A data panel carries its display options directly, and an override repeats the same options for the series or fields it matches.

The options are:

- `unit`, `decimals`, `min`, `max`, `fieldMinMax`, `thresholds`, and `thresholdMode`, `color`, `colorMode`, `colorScheme`, `colorBy`, `displayName`, `noValue`, `mappings`, `links`.
- For charts, `style`, `fill`, `lineStyle`, `lineDash`, `lineColor`, `fillColor`, `pointColor`, `showValues`, `lineInterpolation`, `lineWidth`, `points`, `pointSize`, `pointShape`, `pointStrokeWidth`, `spanNulls`, `insertNulls`, `neutral`, `nullAsZero`, `barAlignment`, `barWidthFactor`, `barMaxWidth`, `thresholdsStyle`, `stack`, `axis`, `hidden`.
- For the axes, `axisLabel`, `axisSoftMin`, `axisSoftMax`, `scale`, `logBase`, `linearThreshold`, `axisCenteredZero`, `axisWidth`, `axisGrid`, `axisBorder`, and `axisColor`.

### Minimum, maximum and display names

`fieldMinMax: true` makes a gauge or bar gauge range each field by its own values when it has no `min` or `max`, instead of one range shared by every field; other panel types already range each field by itself.

`displayName` can use `${__field.name}`, `${__field.displayName}`, `${__series.name}`, `${__data.refId}`, `${__field.labels}`, and `${__field.labels.<label>}`, and dashboard variables as `$name`, `${name}`, `[[name]]`, and `${name:format}` (`raw`, `csv`, `text`, `pipe`, `json`, `percentencode`, or `queryparam`); several selected values are joined with a comma and a space, and All reads `All`.
A name that isn't known is left as written.

### Data links

A link with `oneClick: true` is a data link on stat, gauge, bar gauge and table panels: when it is the only data link, the whole tile, bar, gauge or cell is the link.
A field has up to 20 `links`, each a `title`, a `url` of up to 2000 characters, `newTab` and `oneClick`.
A link `url` is a relative address or starts with `http:`, `https:`, or `mailto:`; any other scheme, `javascript:` and `data:` included, is refused with `unsafe_link` at `/links/N/url` (dashboard links) or at the `url` of the panel, override or canvas element link.
A `url` that starts with a variable is checked when it is drawn, and a link whose address is unsafe then isn't shown.
A link `url` can use `${__url_time_range}`, which becomes `from=...&to=...` for the time range of the page, and `${__all_variables}`, which becomes `var-<name>=<value>` for every dashboard variable's selection (an All selection is written as `$__all`), next to `${name:queryparam}` for one variable.
A link to `/dashboards/by-title?title=<title>` opens the one dashboard you can see with that title (an exact match first, else a match that differs only in case) and carries `from`, `to` and the `var-` parameters over; when several dashboards or none match, it opens the dashboards list filtered by the title.
On those panels a field's actions show in the same menu after its links (a bar gauge shows its actions in a menu of their own), and a `oneClick` action that is the field's only link or action runs from the whole tile, gauge, bar or cell, after the same confirm dialog a menu item opens.

### Lines and points

The line and point options are:

- `style` is `line` (the default), `bars` or `points`.
- `lineInterpolation` is `linear`, `smooth`, `stepBefore`, or `stepAfter`, and stacked series always draw linear.
- `lineStyle` is `solid` (the default), `dashed`, `dotted` (round dots) or `square` (square dots as long as the line is wide), and `lineDash` is a dash length and a gap length in pixels, 1 to 100 each, that replaces the pattern of a dashed line.
- `lineColor`, `fillColor`, and `pointColor` fix the color of the line, the area fill (still drawn at the `fill` opacity) and the points, and each falls back to the series color; the legend and tooltip keep the series color.
- `showValues: true` prints each visible point's value above it, formatted as the tooltip formats it, and leaves out a label that would touch the previous one.
- `lineWidth` is 0 to 10 pixels (2 by default; 0 draws no line, so a filled series shows only its fill).
- `points` is `auto` (a marker on samples with no neighbour, the default), `always` or `never`, and `pointSize` is the marker diameter in pixels, 1 to 40 (4 by default), which also sizes the markers of the `points` style.
- `pointShape` is `circle` (the default) or `square` and `pointStrokeWidth` is the width of the marker outline, 0 to 20 (0 by default); an `xychart` panel draws both, and time series and trend panels draw the shape.
- `spanNulls` is `false` (the default, a gap breaks the line), `true` (every gap is joined) or a number of milliseconds (gaps up to that long are joined).
- `insertNulls` is a number of milliseconds or `true`: a series with a longer pause between two samples breaks its line there, and `true` means longer than the query's own resolution, which is the step the panel data reports for that query; a series that also sets `spanNulls` then joins only up to its own limit.
- A time series with neither `insertNulls` nor `spanNulls: true` breaks its line at any pause longer than the query's own resolution, as if `insertNulls` were `true`.
- A state timeline and a status history hold a state until the next sample, and break it only when `insertNulls` is set: it then ends one interval (or the written number of milliseconds) after its last sample.
- `nullAsZero` draws a series' missing values as 0 (`false` by default).

### Neutral value, bars, and threshold style

The options for the neutral value, bars, and threshold style are:

- `neutral` is the value a gauge's bar grows from instead of the minimum, upward or downward to the value; a neutral value outside the range is held at the nearest end.
- `barAlignment` puts a bar `before`, at the `center` (the default) or `after` its sample, `barWidthFactor` is the share of the space between samples a bar fills, 0.05 to 1 (0.6 by default), and `barMaxWidth` caps a bar at 1 to 200 pixels (64 by default).
- `thresholdsStyle` draws the thresholds on the chart as `off`, `line`, `dashed` (the default), `area`, `line+area`, `dashed+area`, or `series` (the line takes the color of the threshold band its value is in), and the first series on the left axis decides it for the panel.

### Axes

The axis options belong to the axis a series draws on, and the first series on an axis decides its settings.

- `axisLabel` is up to 100 characters of text beside the axis.
- `axisSoftMin` and `axisSoftMax` widen the automatic range to include them but never cut data, while `min` and `max` are hard limits that win over them.
- `scale` is `linear` (the default), `log` (with `logBase` 2 or 10, 10 by default; values at or below zero aren't drawn) or `symlog` (linear within `linearThreshold` of zero, 1 by default, and logarithmic outside).
- `axisCenteredZero` makes the range symmetric around zero.
- `axisWidth` fixes the width of the axis in pixels (0 to 400), `axisGrid` shows or hides its grid lines (by default only the left axis, or the right one when there is no left axis, draws a grid), `axisBorder` draws a line along the axis, and `axisColor` is `text` (the default) or `series` (the axis takes the color of its first series).

Only `timeseries`, `trend`, and `candlestick` panels draw the line style and axis options, so other panel types ignore them and a Grafana import reports them there.

### Series display and stacking

The options for series display and stacking are:

- `valueTransform` draws a series `negativeY` (below zero, mirrored, while the legend and tooltip keep its real values) or `constant` (a flat line at its first value).
- `hideInLegend` and `hideInTooltip` leave a series out of the legend or the tooltip but keep it drawn, and `hidden` leaves it out of the chart.
- `stackGroup` (up to 50 characters, `A` by default) makes series stack with the others of the same group only, and `fillBelowTo` is the name of another series: the area between the two is filled, in the series' color at its `fill` (20% when `fill` is 0), and it is ignored for a stacked series or a name no series has.

Only `timeseries` and `trend` panels draw these five options.
A percent stack always uses a 0 to 100% axis whatever the scale.

### Table cells and columns

A `table` panel also takes `cell`, which sets how a column draws its cells.
Its `type` is:

- `auto` (the plain cell, colored by thresholds and colored mappings).
- `text` (colored by the threshold, mapping or field `color`).
- `background` (filled with that color, with text chosen for contrast; `wholeRow` fills the whole row).
- `gauge` (a bar over the column's range, `gaugeStyle` `basic` or `lcd`).
- `sparkline` (a mini chart of an array of numbers, such as the `Trend` column of a `timeSeriesTable` transform, drawn with the column's `style`, `fill`, `lineInterpolation`, `lineWidth`, `points`, `pointSize`, `spanNulls`, `min`, `max`, `axisSoftMin`, and `axisSoftMax`).
- `json` (a disclosure with the pretty-printed value).
- `image` (the value is an https address, drawn through the server, with `imageAlt` and `imageTitle`).
- `links` (the field's data links as anchors).
- `pill` (the value split on commas into labels).
- `actions` (one button per field action, with the value kept for screen readers).
- `markdown` (the value drawn as sanitized markdown, the same renderer as a text panel; it shows one line unless `dynamicHeight` is true, which lets the cell grow up to the table's `maxRowHeight`).

`valueMode` (`color`, `text`, the default, or `hidden`) sets how a gauge or sparkline cell shows its value, and `wrap` lets the cell's text wrap onto several lines.
A column's field actions also show in the menu beside its cell's value, and a one-click action runs from the whole cell.
Other panel types ignore `cell`, and the agent's prompt doesn't list it.

A `table` column also takes:

- `width` and `minWidth` (20 to 2000 pixels).
- `align` (`auto`, the default, right-aligns numbers and left-aligns the rest, or `left`, `center`, `right`).
- `filterable` (a button in the header opens a checklist of the column's distinct values and keeps the rows that match).
- `inspect` (a button in every cell opens its full value in a dialog).
- `hideHeader` (the header text is hidden visually but still read by screen readers).
- `wrapHeader` (the header text wraps onto several lines).
- `fieldDescription` (a tooltip on the column header; it is named apart from the panel's `description` because field props sit beside it on the panel).
- `tooltipField` with `tooltipPlacement` (`auto`, the default, `top`, `bottom`, `left`, or `right`), which show the value of another field in the same row as a tooltip on this column's cells.

A column with `width` has exactly that width, the other columns share what is left and never get narrower than their `minWidth`, and the table scrolls sideways when they don't fit; with none of them set the browser sizes the columns from their content.

### Colors

`colorMode` chooses how a color is picked:

- `palette` (the series palette, the default when no `color` is set).
- `paletteByName` (a palette color from a stable hash of the series name, so a series keeps its color when others come and go).
- `fixed` (the `color`, the default when one is set).
- `shades` (the `color` in a step lighter or darker per series).
- `thresholds` (each series takes the color of the threshold its value reaches).
- `scheme` (each value or series takes a color from the ramp `colorScheme` names, by its place between the field's `min` and `max`, else the data range).

`colorScheme` is one of `greenYellowRed`, `redYellowGreen`, `blueYellowRed`, `yellowRed`, `bluePurple`, `yellowBlue`, `blues`, `reds`, `greens`, `purples`, `oranges`, `viridis`, `magma`, `plasma`, `inferno`, `cividis`, or `warm`; every ramp is built from the theme's own colors, so light and dark themes follow it.
`colorBy` is the value of a series that picks its color under `thresholds` and `scheme`: `last` (the default), `min` or `max`.
Time series and trend panels draw every `colorMode`, while stat, gauge, bar gauge, table cells with colored values, bar chart and XY chart draw `scheme`; stat, gauge, bar gauge, table, bar chart, pie chart and XY chart already color values by their thresholds.

### Value mappings

`mappings` change how a value is shown: a field has up to 50, each can set a `text` (up to 200 characters), a `color`, or both.
Each mapping matches in one of four ways:

- `value`, a text of 1 to 200 characters that equals the value, or the number it spells.
- `range`, a pair `[from, to]` of numbers, either of them `null` for no limit, with both ends included.
- `regex`, a pattern of up to 500 characters.
- `special`, one of `null`, `nan`, `empty`, `true`, or `false`.

The first mapping that matches wins.
A missing, `NaN` or empty value is matched only by a `special` mapping.
When none does, a missing or empty value shows `noValue` (up to 100 characters) or a dash, and `NaN` shows `NaN`.

### Thresholds and color names

A field has 1 to 10 thresholds, strictly ascending by `value`, and the first step can leave out `value` to act as the base color.
`thresholdMode` is `absolute` (the default), where each `value` is in the field's unit, or `percentage`, where it is a percent of the range from the field's `min` to its `max`.
A color is `ok`, `info`, `warning`, `critical`, `text` (the theme's text color, which follows the light and dark themes) or a `#rrggbb` hex value.
Beside a stat, gauge or bar gauge value, a step colored `ok`, `info`, `warning`, or `critical` is named by that word, and a step with any other color by its value in the field's unit, such as `80%`.

### Units

A unit is one of the Grafana unit ids the schema lists (the agent's prompt lists only the common ids and `suffix:` and `prefix:`, but a Spec can use any of them), such as `reqps`, `s`, `bytes`, `percentunit`, or `radbq`, or custom text: `suffix:` or `prefix:` with 1 to 20 characters after it, or `time:`, `si:`, `count:`, or `currency:` with 1 to 40.
The text after `time:` is a date format, `si:` a symbol that scales by 1000 with SI prefixes (`si:mF` starts at milli), `count:` text after a K, Mil or Bil scaled number, and `currency:` a symbol before a scaled number.

### Reducers

A reducer turns a field into one value, for a stat, gauge, bar gauge, pie chart or canvas `reduce`, a legend value, a table footer and a `reduce` or `groupBy` transform.
The names are `last`, `lastNotNull`, `first`, `firstNotNull`, `min`, `max`, `mean`, `median`, `sum`, `count`, `range`, `delta`, `diff`, `stdDev`, `distinctCount`, and `changeCount`, and also `variance`, `step`, `diffperc`, `logmin`, `countAll` and the percentiles `p1` to `p99`.
Legend values and the `reduce` and `groupBy` transforms take `allIsNull`, `allIsZero`, `allValues`, and `uniqueValues` as well, and an override's `value` match takes `allIsNull` and `allIsZero`.
`last`, `lastNotNull`, `first`, and `firstNotNull` can pick a NaN or infinite value, and `count` counts one; every other number reducer leaves them out.

### Overrides

An override has a `match`, which selects by `query` (a `ref`), `series`, `seriesRegex`, `field`, `fieldType`, `value`, or `fields`, and at least one option to apply.

- A `value` match selects the number fields whose `reducer` result compares to `value` with `op` (`eq`, `neq`, `lt`, `lte`, `gt`, or `gte`).
  A `value` reducer can also be `allIsNull` or `allIsZero`, whose true result compares as 1 and false as 0.
- A `fields` match selects by position: `first` the first field of each frame, `firstTime` the first time field of each frame, and `all` every field.

A panel has at most 50 overrides.

### Transforms

`transform` is an ordered list of up to 20 steps that reshape the result in the browser after the query runs.
The steps are `merge`, `seriesToRows`, `organize`, `reduce`, `joinByField`, `filterFieldsByName`, `calculateField`, `sortBy`, and `limit`.

- `merge` and `seriesToRows` take only `queries`, which every step takes (see [Using transforms](#using-transforms)).
- `organize` takes `exclude`, `rename` (a map from the old name to the new one) and `order`, up to 100 each.
- `reduce` takes `reducers` (1 to 10) and a `mode` of `seriesToRows` (the default, one row per series) or `reduceFields` (each number field reduced where it is).
  A number reducer gives a number field, `allIsNull` and `allIsZero` a true or false field, and `allValues` and `uniqueValues` a text field.
- `joinByField` takes the `field` to join on and a `mode` of `outer` or `inner`.
- `filterFieldsByName` takes `include`, `includeRegex`, `exclude`, and `excludeRegex`.
- `calculateField` takes an `alias` for the new field and an `expr` such as `Value #A * 2`, or `reduceRow` to reduce each row.
- `sortBy` takes a `field` and `desc`, and `limit` takes a `count` from 1 to 100000.
  It sorts NaN after every number and empty values last in either direction, and `-Inf` and `+Inf` as the lowest and highest numbers.

### Field and row transform steps

Seven more steps reshape single fields and filter rows:

- `convertFieldType` (`conversions` of `field` and `to`: `number`, `string`, `time`, `boolean`, `enum`, or `other`, with `dateFormat` and `joinWith`).
- `formatString` (`field`, a `format` of `upper`, `lower`, `title`, `trim`, `substring`, `sentence`, `pascal`, `camel`, `snake`, or `kebab` and, for `substring`, `start`, and `end` from 0 to 10000).
- `formatTime` (`field`, a date `format` made of `YYYY YY MM M DD D HH H hh h mm ss SSS A a`, and `utc`).
- `renameByRegex` (`regex` and `renameTo`, where `$1` is a captured group).
- `filterByValue` (`keep` of `include` or `exclude`, `match` of `any` or `all`, and up to 20 `filters` of `field`, `op` (`gt`, `gte`, `lt`, `lte`, `eq`, `neq`, `null`, `notNull`, `regex`, or `range`) and `value`, or `from` and `to` for `range`).
  A comparison or `eq` never matches NaN, so `neq` keeps it, and `+Inf` and `-Inf` compare as numbers.
- `filterByRefId` (`include` lists the query refs to keep).
- `extractFields` (`field`, `format` of `auto`, `json`, `kvp`, `delimiter`, or `regexp`, `paths`, `delimiter`, `regex`, `replace`, and `keepTime`).

### Label and layout transform steps

Eight more steps reshape frames by their labels and layout:

- `labelsToFields` (`mode` of `columns` or `rows`, `include` to keep some labels, `valueLabel` to name the value field after a label).
- `joinByLabels` (`value` is the label whose values become columns and `on` the labels to join on).
- `partitionByValues` (`fields`, `keepFields`, and `naming` of `labels`, `name`, or `append`).
- `prepareTimeSeries` (`format` of `wide`, `many`, or `long`).
- `timeSeriesTable` (one row per series with a trend and a reduced value, `stats` choosing the reducer per query ref, `lastNotNull` by default).
- `rowsToFields` (each row becomes a field, with `mappings` of a column `field` to `name`, `value`, `unit`, `min`, `max`, `decimals`, `displayName`, `noValue`, or `color`).
- `configFromData` (reads field settings from the frame of the `configQuery` ref, with `mappings` of `field` to `unit`, `min`, `max`, `decimals`, `displayName`, `noValue`, or `color` and an optional `reducer`, and applies them to the number fields or to the fields `applyTo` matches).
- `concatenate` (puts the fields of every frame side by side, and `nameMode` of `drop`, `field`, or `label` with `nameLabel` says where the frame name goes).

### Grouping and computing transform steps

Seven more steps group rows and compute new data:

- `groupBy` (one row per distinct combination of the `by` fields, with `aggregate` entries of a `field` and its `reducers`, each giving a `<field> (<reducer>)` column; only those fields are kept; a reducer here can be any reducer, so `allIsNull` and `allIsZero` give a true or false column and `allValues` and `uniqueValues` a text column).
- `groupToNestedTable` (the same `by` and `aggregate`, with the rows of each group in a nested table that opens from the row and scrolls inside itself past ten rows, and `hideHeaders` to drop its header).
- `groupingToMatrix` (a matrix of the `row` field by the `column` field holding the `value` field, the first three fields unless named, and `empty` of `empty`, `zero`, `true`, or `false` for cells without data).
- `heatmap` (counts the samples of the time series into the cells of a time column and a value row, with `xBuckets` and `yBuckets` of a `mode` of `size` or `count` and a `value`, `yScale` of `linear`, `log`, `symlog`, or `ordinal` (each distinct value is its own row, in order of first appearance) with `yLogBase` of 2 or 10, `xScale` of `linear`, `log`, or `symlog` with `xLogBase` of 2 or 10, and one output row per non-empty cell with `xMin`, `yMin`, `yMax`, and `count`; `keepOriginalData` puts the original frames before it).
- `histogram` (counts every number field into `bucketCount` or `bucketSize` buckets shifted by `bucketOffset`, or all of them together with `combine`).
- `regression` (a least squares `model` of `linear` or `polynomial` with a `degree` of 1 to 5, 2 by default, fitted from the `x` field to the `y` field and added as a series named after the `y` field and "regression", at `predictions` evenly spaced points).
- `transpose` (fields become rows and rows become fields, `firstName` names the first column, `restName` the others and `empty` fills missing cells).

### Location transform steps

Two steps add locations to rows so a map can draw them:

- `fieldLookup` (looks the `lookupField` text field, the first text field by default, up in the built-in `gazetteer` of `countries` (the default) or `usa-states` by name or code, and adds `lat` and `lon` fields, empty where nothing matched).
- `spatial`, whose `source` says where a row is:
  `mode` `auto` (the default) takes fields named lat, latitude, lon, lng or longitude, else a field named geohash; `coords`, `geohash`, and `lookup` name the fields, and a lookup takes a `gazetteer`.
  Its `action` is one of:
  - `prepare` (the default) adds `lat` and `lon`.
  - `calculate` adds a field named by `field` with the `calc` `heading` (degrees, the default), `distance` (meters) or `area` (square meters of the polygon the rows outline, repeated on every row) measured from the previous located row.
  - `modify` with `modify` `lineBuilder` (the default) turns each row into a two-row frame from the `source` to the `target` location, or `asLine` keeps the located rows in order for the map's route layer.

A lookup step waits for its gazetteer to load and changes nothing until it has.

### Options added to the first transform steps

The first steps take more options:

- `organize` adds `include` (keep only the listed fields, before `exclude`, `rename`, and `order`).
- `reduce` adds `includeTime` (reduce the time field too), `labelsToFields` (add each label as a column) and `fields` or `fieldsRegex` (reduce only those number fields).
- `joinByField` adds the `mode` `outerTabular` (an outer join that keeps repeated keys as separate rows instead of pairing them).
- `filterFieldsByName` adds `variable` (keep the fields named by the variable's selection; an unset selection or All keeps every field).
- `sortBy` adds `then`, further `field` and `desc` keys that break ties.
- `limit` takes `count` as `${name}` to read the row count from a variable (an unset selection or All keeps every row).
- `calculateField` adds:
  - `unary` (`fn` of `abs`, `exp`, `ln`, `floor`, `ceil`, or `round` on a `field`, the first number field when none is named).
  - `index` (the row number, or with `percentile` its place from 0 to 1).
  - `cumulative` (a running `sum` or `mean` of a `field`).
  - `window` (a moving `mean`, `stdDev`, or `variance` of a `field` over `size` rows or a `share` of the rows, `trailing` or `centered`).
  - `replace` (keep only the time field and the new field).
  - the operators `%` and `^` in `expr`.
  - field names with spaces in `expr` (write spaces around the operator, as in `Value #A (lastNotNull) - Value #B (lastNotNull)`; a name that holds its own ` - ` is ambiguous and can't be used).
  - `include` (with `reduceRow`, the names of the number fields to reduce; names the frame lacks are skipped).

### Using transforms

Any step can carry `queries`, a list of query refs: the step then reshapes only the frames of those queries and passes the others through unchanged, and a list that matches no frame changes nothing.

Field names match a field's name or its series name, and a step that names a field the data doesn't have changes nothing.
Prefer a query that returns the shape you need, and use a transform when it can't.

## Rows and repeats

A `row` panel has a `title`, a `gridPos`, a `collapsed` flag and its child panels in `panels`.
The children are always nested in the row, whether it is collapsed or not, and each keeps its own `gridPos`.

`repeat` on a data panel or a row names a variable and draws one copy for each selected value, with All meaning every value of the variable.
On a data panel, `repeatDirection` is `h` or `v` and `maxPerRow` (default 4) sets how many copies share a row.
The web app draws at most 50 copies and adds a note when it leaves values out.
The variable has to be declared.

## Validation

A save checks a document in layers.
The schema rejects unknown or malformed fields.
Further rules reject what a schema can't express, such as duplicate panel ids or variable names, overlapping panels, thresholds that don't ascend, and references to undeclared variables.
The server then checks that every datasource uid is configured and runs the queries (see [How the agent builds a dashboard](agent.md)).

A document that fails a check is refused with `422` and the code `invalid_spec`.
The body lists the problems in `issues`, at most 50 (a last `too_many_issues` entry says how many were left out), each with a path into the document, a code and a message.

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

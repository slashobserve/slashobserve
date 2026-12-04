package grafana

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

const altinityDS = `{"type":"vertamedia-clickhouse-datasource","uid":"a"}`

func targetsPanel(t *testing.T, ds string, targets ...string) []byte {
	t.Helper()
	return panelWith(t, `{"type":"timeseries","datasource":`+ds+`,"targets":[`+strings.Join(targets, ",")+`]}`)
}

func targetsWithVariable(t *testing.T, ds string, targets ...string) []byte {
	t.Helper()
	panel := overlay(t, basePanel, `{"type":"timeseries","datasource":`+ds+`,"targets":[`+strings.Join(targets, ",")+`]}`)
	raw, err := json.Marshal(map[string]any{"title": "D", "panels": []any{panel}, "templating": map[string]any{"list": []any{map[string]any{"name": "v", "type": "custom", "query": "a,b", "multi": true}}}})
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func promTargets(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf(`{"refId":"Q%d","expr":"up"}`, i)
	}
	return out
}

func TestPrometheusQueriesAreConvertedOrReported(t *testing.T) {
	t.Parallel()
	promDS := `{"type":"prometheus","uid":"p"}`
	runImports(t, []importCase{
		{name: "legends, steps and resolution", raw: targetsPanel(t, promDS,
			`{"refId":"A","expr":"rate(x[[[interval]]])","legendFormat":"`+strings.Repeat("l", 201)+`","interval":"fast","intervalFactor":1.5}`,
			`{"refId":"B","expr":"up","step":0.5,"format":"heatmap"}`,
			`{"refId":"C","expr":"up","step":30,"format":"table","instant":true,"exemplar":true}`),
			lines:   []string{"panels[0] timeseries partial: It uses ${interval}, which SlashObserve does not support. | The step 0.5s cannot be kept; SlashObserve picks the step. [targets[0] targets[1].step]"},
			queries: []string{"A dropped: It uses ${interval}, which SlashObserve does not support.", "B", "C"},
			at:      map[string]string{"/panels/0/queries": `[{"format":"heatmap","query":"up","ref":"B"},{"format":"table","instant":true,"interval":"30s","query":"up","ref":"C"}]`}},
		{name: "a long legend, an unknown min step and an odd resolution", raw: targetsPanel(t, promDS,
			`{"refId":"A","expr":"up","legendFormat":"`+strings.Repeat("l", 201)+`","interval":"fast","intervalFactor":1.5}`),
			lines: []string{"panels[0] timeseries partial: The legend was cut to 200 characters. | The min step fast cannot be kept; SlashObserve picks the step. | The resolution factor of this query is not supported yet. [targets[0].legendFormat targets[0].interval targets[0].intervalFactor]"}},
		{name: "queries past the limit are dropped", raw: targetsPanel(t, promDS, promTargets(27)...),
			lines: []string{"panels[0] timeseries partial: A panel holds at most 26 queries. [targets[26]]"}},
		{name: "an instant and range query splits until the panel is full", raw: targetsPanel(t, promDS, append(promTargets(25), `{"refId":"Z","expr":"up","instant":true,"range":true}`)...),
			lines: []string{"panels[0] timeseries partial: Grafana runs an instant and a range query here; only the range query is kept. [targets[25].instant]"}},
		{name: "unreadable and unknown references drop the query", raw: targetsPanel(t, promDS,
			`{"refId":"A","expr":"up{a=\"${oops\"}"}`, `{"refId":"B","expr":"up{a=\"$__weird\"}"}`, `{"refId":"C","expr":"`+strings.Repeat("u", 20001)+`"}`, `{"refId":"D","expr":"up","hide":true,"extra":1}`),
			queries: []string{
				`A dropped: It uses ${oops"}, which SlashObserve does not support.`,
				"B dropped: It uses $__weird, which SlashObserve does not support.",
				"C dropped: Its query is longer than 20000 bytes.",
				"D",
			}},
	})
}

func TestAltinityQueriesAreRewritten(t *testing.T) {
	t.Parallel()
	q := func(ref, query, extra string) string {
		return `{"refId":"` + ref + `","query":"` + query + `","table":"events","database":"db","dateColDataType":"d","dateTimeColDataType":"t"` + extra + `}`
	}
	runImports(t, []importCase{
		{name: "simple macros", raw: targetsPanel(t, altinityDS, q("A", `SELECT $timeSeries, count() FROM $table WHERE $timeFilter AND $dateTimeCol > $from AND $dateCol < $to GROUP BY t ORDER BY t`, `,"round":"1m","dateTimeType":"DATETIME64"`)),
			queries: []string{"A rewrites: $timeSeries -> $__timeInterval_ms(t); $table -> db.events; $timeFilter -> ((d >= toDate(toDateTime(intDiv(${__from:date:seconds}, 60) * 60)) AND d <= toDate(toDateTime(intDiv(${__to:date:seconds} + 60 - 1, 60) * 60))) AND (t >= toDateTime(intDiv(${__from:date:seconds}, 60) * 60) AND t <= toDateTime(intDiv(${__to:date:seconds} + 60 - 1, 60) * 60))); $dateTimeCol -> t; $from -> (intDiv(${__from:date:seconds}, 60) * 60); $dateCol -> d; $to -> (intDiv(${__to:date:seconds} + 60 - 1, 60) * 60)"}},
		{name: "unsupported time types and rounding are reported", raw: targetsPanel(t, altinityDS, q("A", `SELECT 1`, `,"round":"1.5s","dateTimeType":"WEIRD","adHocValuesQuery":"x","format":"logs"`)),
			lines: []string{"panels[0] timeseries partial: The time column type WEIRD is not supported; the column is read as a DateTime. | The rounding 1.5s cannot be kept; the time range is not rounded. | The Altinity ad hoc values query is not part of SlashObserve. [targets[0].dateTimeType targets[0].round targets[0].adHocValuesQuery]"},
			at:    map[string]string{"/panels/0/queries/0/format": `"logs"`}},
		{name: "whole-query macros expand only at the start", raw: targetsPanel(t, altinityDS,
			q("A", `$rate(count() c) FROM $table`, ""), q("B", `SELECT 1 UNION ALL $rate(count() c) FROM $table`, ""), q("C", `$rate FROM $table`, "")),
			queries: []string{
				"A rewrites: $rate(count() c) FROM $table -> SELECT t, c / (toInt64(toUnixTimestamp(t)) - lagInFrame(toInt64(toUnixTimestamp(t)), 1, toInt64(toUnixTimestamp(t)) - $__interval_s) OVER w) AS cRate FROM (SELECT $__timeInterval(t) AS t, count() c\nFROM db.events\nWHERE $__dateTimeFilter(d, t)\nGROUP BY t ORDER BY t) WINDOW w AS (ORDER BY t) ORDER BY t",
				"B dropped: Altinity macro $rate builds the whole query and is not supported; rewrite it as SQL.",
				"C dropped: Altinity macro $rate builds the whole query and is not supported; rewrite it as SQL.",
			}},
		{name: "conditional tests, time filters by column and unescape", raw: targetsWithVariable(t, altinityDS,
			q("A", `SELECT 1 WHERE $timeFilterByColumn(ts) $conditionalTest(AND a IN ($v), $v) $conditionalTest(x, $v)`, ""),
			q("B", `SELECT 1 WHERE $conditionalTest(AND a, OR b, $v)`, ""),
			q("C", `SELECT 1 WHERE $timeFilterByColumn(1x)`, ""),
			q("D", `SELECT $unescape($v)`, ""), q("E", `SELECT $unescape(x)`, ""), q("F", `SELECT $conditionalTest`, "")),
			queries: []string{
				"A rewrites: $timeFilterByColumn(ts) -> $__timeFilter(ts); $conditionalTest(AND a IN ($v), $v) -> AND $__conditionalAll(a IN ($v), $v); $conditionalTest( -> $__conditionalAll(",
				"B dropped: Altinity macro $conditionalTest has different leading keywords in its two conditions and is not supported; rewrite it as SQL.",
				"C dropped: Altinity macro $timeFilterByColumn builds the whole query and is not supported; rewrite it as SQL.",
				"D rewrites: $unescape($v) -> ${v:raw}",
				"E dropped: It uses $unescape, which SlashObserve does not support.",
				"F dropped: It uses $conditionalTest, which SlashObserve does not support.",
			}},
	})
}

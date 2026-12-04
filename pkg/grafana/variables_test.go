package grafana

import (
	"fmt"
	"strings"
	"testing"
)

func varsWith(t *testing.T, list ...string) []byte {
	t.Helper()
	return dashboardWith(t, `{"templating":{"list":[`+strings.Join(list, ",")+`]}}`)
}

func customVars(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf(`{"name":"v%d","type":"custom","query":"a"}`, i)
	}
	return out
}

func TestVariablesAreConvertedOrNoted(t *testing.T) {
	t.Parallel()
	long := func(n int) string { return strings.Repeat("x", n) }
	prom := `"datasource":{"type":"prometheus","uid":"p"}`
	runImports(t, []importCase{
		{name: "bad names, repeats and unknown types are dropped", raw: varsWith(t,
			`{"name":"1bad","type":"custom","query":"a"}`, `{"name":"ok","type":"custom","query":"a"}`, `{"name":"ok","type":"custom","query":"b"}`, `{"name":"odd","type":"system"}`, `5`),
			notes: []string{
				"variable 1bad: The variable name is not valid in SlashObserve: use letters, digits and underscores, start with a letter and keep it under 41 characters. [templating.list[0].name]",
				"variable ok: Another variable already uses this name. [templating.list[2].name]",
				`variable odd: Grafana variable type "system" is not supported yet. [templating.list[3].type]`,
			}},
		{name: "variables past twenty are dropped", raw: varsWith(t, customVars(21)...),
			notes: []string{"variable v20: A SlashObserve dashboard holds at most 20 variables. [templating.list[20]]"}},
		{name: "long labels and descriptions are cut and unhandled keys noted", raw: varsWith(t,
			`{"name":"a","type":"custom","query":"x","label":"`+long(101)+`","description":"`+long(501)+`","hide":3,"skipUrlSync":true,"extra":1}`,
			`{"name":"b","type":"constant","query":"x","hide":3}`, `{"name":"c","type":"textbox","hide":1}`, `{"name":"d","type":"textbox","hide":2}`),
			notes: []string{
				"variable a: The label was cut to 100 characters. [templating.list[0].label]",
				"variable a: The description was cut to 500 characters. [templating.list[0].description]",
				"variable a: The variable controls menu is not part of SlashObserve. [templating.list[0].hide]",
				"variable a: Some Grafana options of this variable are not supported yet. [templating.list[0].extra]",
			},
			at: map[string]string{"/variables/0/skipUrlSync": "true", "/variables/2/hide": `"label"`, "/variables/3/hide": `"variable"`}},
		{name: "a query variable keeps its options", raw: varsWith(t,
			`{"name":"job","type":"custom","query":"a"}`,
			`{"name":"q",`+prom+`,"type":"query","query":{"query":"label_values(up{job=\"[[job:csv]]\"}, instance)"},"refresh":0,"sort":3,
			"options":[{"text":"","value":""},{"text":"i1","value":"i1"}],"staticOptions":[{"text":"","value":""},{"text":"s","value":"s"}],"staticOptionsOrder":"after",
			"regex":"/(.*)/","allValue":"`+long(201)+`","includeAll":true,"multi":true,"current":{"value":["i1","i9"]}}`),
			notes: []string{
				"variable q: Rewrote [[job:csv]] -> ${job:csv} in the query. [templating.list[1].query]",
				"variable q: Some static options have no text and no value, are too long or are past the first 50, and are not kept. [templating.list[1].staticOptions]",
				"variable q: Some saved options have no text and no value, are too long or are past the first 50, and are not kept. [templating.list[1].options]",
				"variable q: The custom All value is longer than 200 characters and is not kept. [templating.list[1].allValue]",
			},
			at: map[string]string{"/variables/1": `{"allowCustomValue":true,"datasource":"prom","default":["i1","i9"],"includeAll":true,"multi":true,"name":"q","query":"label_values(up{job=\"${job:csv}\"}, instance)","refresh":"never","regex":"/(.*)/","sort":"num","staticOptions":[{"text":"s","value":"s"},{"text":"i1","value":"i1"}],"staticOrder":"after","type":"query"}`}},
		{name: "query variable regexes that cannot apply", raw: varsWith(t,
			`{"name":"a",`+prom+`,"type":"query","query":"label_values(x)","regex":"/x/","regexApplyTo":"text","refresh":2}`,
			`{"name":"b",`+prom+`,"type":"query","query":"label_values(x)","regex":"`+long(501)+`","refresh":0}`,
			`{"name":"c",`+prom+`,"type":"query","query":"label_values(x)","regex":"/((/"}`),
			notes: []string{
				"variable a: Grafana applies the regular expression to the option text, and options here carry a value only, so it is not applied. [templating.list[0].regexApplyTo]",
				"variable b: The regular expression is longer than 500 characters and is not applied. [templating.list[1].regex]",
				"variable b: Grafana never refreshes this variable's values; SlashObserve loads them with the dashboard. [templating.list[1].refresh]",
				"variable c: The regular expression is not supported and is not applied. [templating.list[2].regex]",
			},
			at: map[string]string{"/variables/0/refresh": `"timeRange"`}},
		{name: "empty and oversized queries drop the variable", raw: varsWith(t,
			`{"name":"a",`+prom+`,"type":"query","query":" "}`, `{"name":"b",`+prom+`,"type":"query","query":"`+long(20001)+`"}`),
			notes: []string{
				"variable a: It has no query. [templating.list[0].query]",
				"variable b: Its query is longer than 20000 bytes. [templating.list[1].query]",
			}},
		{name: "Loki label values objects become queries", raw: varsWith(t,
			`{"name":"a","datasource":{"type":"loki","uid":"l"},"type":"query","query":{"type":1,"label":"app","stream":"{ns=\"x\"}"}}`,
			`{"name":"b","datasource":{"type":"loki","uid":"l"},"type":"query","query":{"type":1,"label":"app"}}`,
			`{"name":"c","datasource":{"type":"loki","uid":"l"},"type":"query","query":{"type":2},"current":{"value":["v1","v2"]},"multi":true}`,
			`{"name":"d","datasource":{"type":"loki","uid":"l"},"type":"query","query":{"type":2}}`),
			notes: []string{
				"variable c: This Loki variable query is not supported yet; its saved values are kept as a fixed list. [templating.list[2].datasource]",
				"variable d: This Loki variable query is not supported yet, and it has no saved values to keep. [templating.list[3]]",
			},
			at: map[string]string{"/variables/0/query": `"label_values({ns=\"x\"}, app)"`, "/variables/1/query": `"label_values(app)"`, "/variables/2": `{"allowCustomValue":true,"default":["v1","v2"],"multi":true,"name":"c","options":["v1","v2"],"type":"custom"}`}},
		{name: "variables on Tempo and unknown datasources keep their saved values", raw: varsWith(t,
			`{"name":"a","datasource":{"type":"tempo","uid":"t"},"type":"query","query":"x","options":[{"text":"o","value":"o"}]}`,
			`{"name":"b","datasource":{"type":"graphite","uid":"g"},"type":"query","query":"x","current":{"value":"`+long(201)+`"}}`),
			notes: []string{
				"variable a: Query variables on Tempo are not supported yet; its saved values are kept as a fixed list. [templating.list[0].datasource]",
				"variable b: Some values are empty, longer than 200 characters or past the first 200, and are not kept. [templating.list[1]]",
				"variable b: It queries Graphite, which is not supported yet, and it has no saved values to keep. [templating.list[1]]",
			}},
		{name: "custom variables split, pair and pick defaults", raw: varsWith(t,
			`{"name":"a","type":"custom","query":"x\\,y, B : b ,c","current":{"value":["c","b"]}}`,
			`{"name":"b","type":"custom","query":"p,q","current":{"value":"z"}}`,
			`{"name":"c","type":"custom","query":" , "}`),
			notes: []string{
				"variable a: The variable takes one value, so only the first of the saved selection is kept. [templating.list[0].current]",
				"variable b: The saved selection is not one of the options, so the default selection applies. [templating.list[1].current]",
				"variable c: It has no options. [templating.list[2].query]",
			},
			at: map[string]string{"/variables/0": `{"allowCustomValue":true,"default":"c","name":"a","options":["x,y",{"text":"B","value":"b"},"c"],"type":"custom"}`}},
		{name: "custom variables past two hundred options are cut", raw: varsWith(t, `{"name":"a","type":"custom","query":"`+optionList(201)+`"}`),
			notes: []string{"variable a: Some values are empty, longer than 200 characters or past the first 200, and are not kept. [templating.list[0]]"}},
		{name: "constants need a short value", raw: varsWith(t, `{"name":"a","type":"constant","query":""}`, `{"name":"b","type":"constant","query":"`+long(2001)+`"}`),
			notes: []string{
				"variable a: It has no value. [templating.list[0].query]",
				"variable b: Its value is longer than 2000 characters. [templating.list[1].query]",
			}},
		{name: "intervals keep valid choices", raw: varsWith(t,
			`{"name":"a","type":"interval","query":"1m,,bad,1m,5m","auto":true,"auto_count":30,"auto_min":"soon","current":{"value":"5m"}}`,
			`{"name":"b","type":"interval","query":"bad"}`, `{"name":"c","type":"interval","query":"`+intervalOptionList(51)+`"}`),
			notes: []string{
				"variable a: Some intervals are not valid in SlashObserve or are past the first 50, and are not kept. [templating.list[0].query]",
				"variable a: The smallest automatic interval is not valid in SlashObserve and is not kept. [templating.list[0].auto_min]",
				"variable b: Some intervals are not valid in SlashObserve or are past the first 50, and are not kept. [templating.list[1].query]",
				"variable b: It has no valid intervals. [templating.list[1].query]",
				"variable c: Some intervals are not valid in SlashObserve or are past the first 50, and are not kept. [templating.list[2].query]",
			},
			at: map[string]string{"/variables/0": `{"auto":true,"autoSteps":30,"default":"5m","name":"a","options":["1m","5m"],"type":"interval"}`}},
		{name: "textboxes keep a cut default", raw: varsWith(t, `{"name":"a","type":"textbox","query":"q","current":{"value":"`+long(201)+`"}}`),
			notes: []string{"variable a: The default text was cut to 200 characters. [templating.list[0].current]"}},
		{name: "datasource variables", raw: varsWith(t,
			`{"name":"a","type":"datasource","query":"graphite"}`,
			`{"name":"b","type":"datasource","query":"prometheus","multi":true,"allowCustomValue":false,"regex":"/pr.*/"}`),
			notes: []string{
				`variable a: Datasource variables of type "graphite" are not supported yet. [templating.list[0].query]`,
				"variable b: Several datasources, All and custom values in a datasource variable are not part of SlashObserve. [templating.list[1]]",
				"variable b: Several datasources, All and custom values in a datasource variable are not part of SlashObserve. [templating.list[1].allowCustomValue]",
			},
			at: map[string]string{"/variables/0": `{"datasourceType":"prometheus","default":"prom","name":"b","regex":"/pr.*/","type":"datasource"}`}},
		{name: "ad hoc filters need a datasource that filters", raw: varsWith(t,
			`{"name":"a","type":"adhoc","datasource":{"type":"loki","uid":"l"}}`, `{"name":"b","type":"adhoc","datasource":{"type":"graphite","uid":"g"}}`),
			notes: []string{
				"variable a: Ad hoc filters on Loki are not supported yet. [templating.list[0].datasource]",
				"variable b: It filters Graphite, which is not supported yet. [templating.list[1].datasource]",
			}},
		{name: "undeclared references are renamed to the variable listing that label or dropped", raw: varsWith(t,
			`{"name":"inst",`+prom+`,"type":"query","query":"label_values(up{job=\"${job}\", ns=\"$ns\"}, instance)"}`,
			`{"name":"jobs",`+prom+`,"type":"query","query":"label_values(up, job)"}`,
			`{"name":"bad",`+prom+`,"type":"query","query":"label_values(up{a=\"$x\",b=\"$y\"}, z)"}`),
			notes: []string{
				"variable inst: Its query uses $job, $ns, but this dashboard declares no variable with those names, and SlashObserve cannot keep a reference to an undeclared variable. [templating.list[0]]",
				"variable bad: Its query uses $x, $y, but this dashboard declares no variable with those names, and SlashObserve cannot keep a reference to an undeclared variable. [templating.list[2]]",
			}},
		{name: "a single undeclared label is renamed and variables reordered", raw: varsWith(t,
			`{"name":"inst",`+prom+`,"type":"query","query":"label_values(up{job=\"${job:regex}\"}, instance)"}`,
			`{"name":"jobs",`+prom+`,"type":"query","query":"label_values(up, job)"}`),
			notes: []string{
				"variable inst: Its query used $job, which this dashboard does not declare; SlashObserve uses the variable jobs, which lists that label, instead. [templating.list[0].query]",
				"variables: Variables were reordered so that each one comes after the variables its query uses. [templating.list[0] templating.list[1]]",
			},
			at: map[string]string{"/variables/1/query": `"label_values(up{job=\"${jobs:regex}\"}, instance)"`}},
	})
}

func optionList(n int) string {
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf("o%d", i)
	}
	return strings.Join(items, ",")
}

func intervalOptionList(n int) string {
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf("%dm", i+1)
	}
	return strings.Join(items, ",")
}

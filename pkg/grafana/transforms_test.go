package grafana

import (
	"fmt"
	"strings"
	"testing"
)

func transformPanel(t *testing.T, transforms ...string) []byte {
	t.Helper()
	return panelWith(t, `{"type":"table","targets":[{"refId":"A","expr":"up"},{"refId":"B","expr":"down"}],"transformations":[`+strings.Join(transforms, ",")+`]}`)
}

func nameFlags(n int) string {
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf(`"f%02d":true`, i)
	}
	return "{" + strings.Join(items, ",") + "}"
}

func calc(options string) string {
	return `{"id":"calculateField","options":` + options + `}`
}

func TestTransformationsAreConvertedOrReported(t *testing.T) {
	t.Parallel()
	runImports(t, []importCase{
		{name: "unknown, disabled and too many transformations", raw: transformPanel(t, append([]string{`{"id":"mystery"}`, `{"id":"merge","disabled":true}`, `5`}, strings.Split(strings.Repeat(`{"id":"merge"},`, 21), ",")[:21]...)...),
			lines: []string{"panels[0] table partial: Some transformations are not supported yet. | A panel holds at most 20 transformations. [transformations[0] transformations[23]]"}},
		{name: "frame filters by ref id", raw: transformPanel(t,
			`{"id":"merge","filter":{"id":"byRefId","options":"/a|B/i"}}`, `{"id":"merge","filter":{"id":"byRefId","options":"A|Z"}}`,
			`{"id":"merge","filter":{"id":"byValue"}}`, `{"id":"merge","filter":{"id":"byRefId","options":"/(/"}}`, `{"id":"merge","topic":"annotations","filter":{"id":"byRefId","options":["B"]}}`),
			lines: []string{"panels[0] table partial: Some transformations are not supported yet. | Annotations are not part of SlashObserve. [transformations[1].filter transformations[2].filter transformations[3].filter transformations[4].topic]"},
			at:    map[string]string{"/panels/0/transform": `[{"queries":["A","B"],"type":"merge"},{"queries":["A"],"type":"merge"},{"type":"merge"},{"type":"merge"},{"queries":["B"],"type":"merge"}]`}},
		{name: "organize keeps at most fifty names", raw: transformPanel(t, `{"id":"organize","options":{"includeByName":`+nameFlags(101)+`,"renameByName":`+strings.ReplaceAll(nameFlags(101), "true", `"x"`)+`,"indexByName":{"b":"x","a":1}}}`),
			lines: []string{"panels[0] table partial: A transformation keeps at most 100 names. [transformations[0].options.includeByName transformations[0].options.renameByName]"}},
		{name: "field filters by matcher", raw: transformPanel(t,
			`{"id":"filterFieldsByName","options":{"include":{"names":["a"],"variable":"x"},"exclude":{"pattern":"b.*","other":1}}}`,
			`{"id":"filterFieldsByName","options":{"byVariable":true,"include":{"variable":"1x"}}}`,
			`{"id":"filterFields","options":{"include":{"id":"byNames","options":{"names":["a","b"]}},"exclude":{"id":"byRegexp","options":"`+strings.Repeat("r", 501)+`"}}}`,
			`{"id":"filterFields","options":{"include":{"id":"byType","options":"number"}}}`),
			lines: []string{"panels[0] table partial: Some transformations are not supported yet. [transformations[0].options.include.variable transformations[0].options.exclude.other transformations[1].options.byVariable transformations[2].options.exclude transformations[3].options.include]"}},
		{name: "reduce and join modes", raw: transformPanel(t,
			`{"id":"reduce","options":{"reducers":["mean","p99x"],"mode":"weird","fields":{"id":"byName","options":"a"}}}`,
			`{"id":"reduce","options":{"reducers":["nope"]}}`,
			`{"id":"reduce","options":{"reducers":["max"],"fields":{"id":"other"}}}`,
			`{"id":"joinByField","options":{"byField":"time","mode":"left"}}`),
			lines: []string{"panels[0] table partial: Some reducers are not supported yet. | Some transformations are not supported yet. [transformations[0].options.reducers transformations[0].options.mode transformations[1].options.reducers transformations[1] transformations[2].options.fields transformations[3].options.mode]"}},
		{name: "row calculations", raw: transformPanel(t,
			calc(`{"mode":"reduceRow","reduce":{"reducer":"mean","include":["a","a",1,"`+strings.Repeat("n", 201)+`"],"nullValueMode":"null"},"timeSeries":false}`),
			calc(`{"mode":"reduceRow","reduce":{"reducer":"nope"}}`),
			calc(`{"mode":"binary","binary":{"left":{"matcher":{"id":"byName","options":"a"}},"operator":"*","right":{"fixed":"2"}},"reduce":{"include":["x"]},"alias":"double"}`),
			calc(`{"mode":"binary","binary":{"left":"a","operator":"^^","right":"b"}}`),
			calc(`{"mode":"unary","unary":{"operator":"ln","fieldName":"a"}}`),
			calc(`{"mode":"unary","unary":{"operator":"nope"}}`),
			calc(`{"mode":"unary","unary":{"fieldName":"`+strings.Repeat("n", 201)+`"}}`),
			calc(`{"mode":"index","index":{"asPercentile":true,"other":1}}`),
			calc(`{"mode":"cumulativeFunctions","cumulative":{"reducer":"mean","field":"a"}}`),
			calc(`{"mode":"cumulativeFunctions","cumulative":{"reducer":"max"}}`),
			calc(`{"mode":"strange"}`)),
			lines: []string{"panels[0] table partial: A field name must be between 1 and 200 characters. | This transformation option is not part of SlashObserve. | Some transformations are not supported yet. | Only a row reduction takes a list of fields. [transformations[0].options.reduce.include transformations[0].options.reduce.nullValueMode transformations[0].options.timeSeries transformations[1].options.reduce transformations[2].options.reduce.include transformations[3].options.binary transformations[5].options.unary.operator transformations[6].options.unary.fieldName transformations[7].options.index.other transformations[9].options.cumulative.reducer transformations[10].options.mode]"},
			at:    map[string]string{"/panels/0/transform": `[{"alias":"Mean","include":["a"],"reduceRow":"mean","type":"calculateField"},{"alias":"double","expr":"a * 2","type":"calculateField"},{"alias":"ln(a)","type":"calculateField","unary":{"field":"a","fn":"ln"}},{"alias":"Row","index":{"percentile":true},"type":"calculateField"},{"alias":"Cumulative mean","cumulative":{"field":"a","fn":"mean"},"type":"calculateField"}]`}},
		{name: "window functions", raw: transformPanel(t,
			calc(`{"mode":"windowFunctions","window":{"reducer":"stdDev","windowAlignment":"centered","field":"a","windowSize":5,"windowSizeMode":"fixed"}}`),
			calc(`{"mode":"windowFunctions","window":{"windowSize":0.5}}`),
			calc(`{"mode":"windowFunctions","window":{"reducer":"max"}}`),
			calc(`{"mode":"windowFunctions","window":{"windowAlignment":"leading"}}`),
			calc(`{"mode":"windowFunctions","window":{"field":"`+strings.Repeat("n", 201)+`"}}`),
			calc(`{"mode":"windowFunctions","window":{"windowSizeMode":"rows"}}`),
			calc(`{"mode":"windowFunctions","window":{"windowSizeMode":"fixed"}}`),
			calc(`{"mode":"windowFunctions","window":{"windowSize":2.5,"windowSizeMode":"fixed"}}`)),
			lines: []string{"panels[0] table partial: This transformation option is not part of SlashObserve. | Some transformations are not supported yet. [transformations[2].options.window.reducer transformations[3].options.window.windowAlignment transformations[4].options.window.field transformations[5].options.window.windowSizeMode transformations[6].options.window.windowSizeMode transformations[7].options.window.windowSize]"},
			at:    map[string]string{"/panels/0/transform": `[{"alias":"Centered stdDev","type":"calculateField","window":{"align":"centered","field":"a","fn":"stdDev","size":5}},{"alias":"Trailing mean","type":"calculateField","window":{"share":0.5}}]`}},
	})
}

func tf(id, options string) string {
	return `{"id":"` + id + `","options":` + options + `}`
}

func TestFieldTransformationsAreConvertedOrReported(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("p", 201)
	runImports(t, []importCase{
		{name: "field type conversions", raw: transformPanel(t,
			tf("convertFieldType", `{"fields":{"x":1},"conversions":[{"targetField":"a","destinationType":"time","dateFormat":"YYYY-MM-DD"},{"targetField":"b","destinationType":"blob"},{"targetField":"c","destinationType":"time","dateFormat":"Qo"},{"targetField":"d","destinationType":"string","joinWith":"`+strings.Repeat("j", 11)+`"},{"targetField":"e","destinationType":"string","joinWith":",","extra":1}]}`),
			tf("convertFieldType", `{"conversions":[{"targetField":"","destinationType":"number"}]}`),
			tf("convertFieldType", `{"conversions":`+repeatJSON(`{"targetField":"a","destinationType":"number"}`, 51)+`}`)),
			lines: []string{"panels[0] table partial: Some transformations are not supported yet. | A transformation keeps at most 50 conversions. [transformations[0].options.fields transformations[0].options.conversions[1] transformations[0].options.conversions[2].dateFormat transformations[0].options.conversions[3].joinWith transformations[0].options.conversions[4].extra transformations[1].options.conversions[0] transformations[1] transformations[2].options.conversions[50]]"},
			at:    map[string]string{"/panels/0/transform/0": `{"conversions":[{"dateFormat":"YYYY-MM-DD","field":"a","to":"time"},{"field":"e","joinWith":",","to":"string"}],"type":"convertFieldType"}`}},
		{name: "string and time formats", raw: transformPanel(t,
			tf("formatString", `{"stringField":"a","outputFormat":"Substring","substringStart":-1,"substringEnd":0}`),
			tf("formatString", `{"stringField":"a","outputFormat":"Shout"}`),
			tf("formatString", `{"stringField":"`+long+`"}`),
			tf("formatTime", `{"timeField":"t","outputFormat":"YYYY","timezone":"Europe/Paris"}`),
			tf("formatTime", `{"timeField":"t","outputFormat":"YYYY","timezone":"utc"}`),
			tf("formatTime", `{"timeField":"t","outputFormat":"Qo"}`),
			tf("formatTime", `{"timeField":"`+long+`"}`),
			tf("renameByRegex", `{"regex":"`+long+`"}`),
			tf("renameByRegex", `{"regex":"a","renamePattern":"`+long+`"}`)),
			lines: []string{"panels[0] table partial: Some transformations are not supported yet. [transformations[0].options.substringStart transformations[1].options.outputFormat transformations[2] transformations[3].options.timezone transformations[5].options.outputFormat transformations[6] transformations[7] transformations[8].options.renamePattern]"},
			at:    map[string]string{"/panels/0/transform": `[{"field":"a","format":"substring","type":"formatString"},{"field":"t","format":"YYYY","type":"formatTime"},{"field":"t","format":"YYYY","type":"formatTime","utc":true}]`}},
		{name: "value filters", raw: transformPanel(t,
			tf("filterByValue", `{"type":"keep","match":"some","filters":[{"fieldName":"`+long+`"},{"fieldName":"a","config":{"id":"weird"}},{"fieldName":"a","config":{"id":"notSubstring","options":{"value":"x"}}},
				{"fieldName":"a","config":{"id":"greater","options":{"value":"x"}}},{"fieldName":"a","config":{"id":"equal","options":{"value":"x"}}},{"fieldName":"a","config":{"id":"range","options":{"from":"1","to":"z"}}},{"fieldName":"a","config":{"id":"isNull"}}]}`),
			tf("filterByValue", `{"filters":[{"fieldName":"a","config":{"id":"notSubstring","options":{"value":"a.b"}}}]}`),
			tf("filterByValue", `{"filters":`+repeatJSON(`{"fieldName":"a","config":{"id":"isNull"}}`, 21)+`}`),
			tf("filterByValue", `{"filters":[]}`)),
			lines: []string{"panels[0] table partial: Some transformations are not supported yet. | A filter for text a value lacks is supported only as the single filter of a transformation. | A transformation keeps at most 20 filters. [transformations[0].options.type transformations[0].options.match transformations[0].options.filters[0] transformations[0].options.filters[1].config.id transformations[0].options.filters[2].config.id transformations[0].options.filters[3].config.options transformations[0].options.filters[5].config.options transformations[2].options.filters[20] transformations[3]]"},
			at:    map[string]string{"/panels/0/transform/0": `{"filters":[{"field":"a","op":"eq","value":"x"},{"field":"a","op":"null"}],"type":"filterByValue"}`, "/panels/0/transform/1": `{"filters":[{"field":"a","op":"regex","value":"a\\.b"}],"keep":"exclude","type":"filterByValue"}`}},
		{name: "ref id filters", raw: transformPanel(t,
			tf("filterByRefId", `{"exclude":"/b/i"}`), tf("filterByRefId", `{"exclude":"/(/"}`), tf("filterByRefId", `{"include":"A|Z","exclude":"A"}`)),
			lines: []string{"panels[0] table partial: Some transformations are not supported yet. [transformations[1].options.exclude transformations[1] transformations[2].options.include transformations[2]]"},
			at:    map[string]string{"/panels/0/transform": `[{"include":["A"],"type":"filterByRefId"}]`}},
		{name: "extracted fields", raw: transformPanel(t,
			tf("extractFields", `{"source":"a","format":"xml"}`),
			tf("extractFields", `{"source":"`+long+`"}`),
			tf("extractFields", `{"source":"a","format":"delimiter","delimiter":"`+strings.Repeat(";", 11)+`","regExp":"`+long+`","jsonPaths":[{"path":"`+long+`"},{"path":"x","alias":"y","z":1}]}`),
			tf("extractFields", `{"source":"a","format":"json","jsonPaths":`+repeatJSON(`{"path":"x"}`, 51)+`}`)),
			lines: []string{"panels[0] table partial: Some transformations are not supported yet. | A transformation keeps at most 50 paths. [transformations[0].options.format transformations[1] transformations[2].options.jsonPaths[0] transformations[2].options.jsonPaths[1].z transformations[2].options.delimiter transformations[2].options.regExp transformations[3].options.jsonPaths[50]]"},
			at:    map[string]string{"/panels/0/transform/0": `{"field":"a","format":"delimiter","paths":[{"alias":"y","path":"x"}],"type":"extractFields"}`}},
	})
}

func TestATransformReadsOnlyAVariableTheDashboardKeeps(t *testing.T) {
	t.Parallel()
	raw := dashboardWith(t, `{"templating":{"list":[{"name":"fields","type":"custom","query":"a,b"},{"name":"n","type":"custom","query":"5"}]},
		"panels":[{"id":1,"type":"table","title":"P","gridPos":{"x":0,"y":0,"w":6,"h":4},"datasource":{"type":"prometheus","uid":"p"},"targets":[{"refId":"A","expr":"up"}],"transformations":[
		{"id":"filterFieldsByName","options":{"byVariable":true,"include":{"variable":"$fields"}}},
		{"id":"filterFieldsByName","options":{"byVariable":true,"include":{"variable":"$nope"}}},
		{"id":"limit","options":{"limitField":"$n"}},
		{"id":"limit","options":{"limitField":"$nope"}}]}]}`)
	runImports(t, []importCase{{name: "declared and undeclared variables", raw: raw,
		lines: []string{"panels[0] table partial: Some transformations are not supported yet. [transformations[1].options.byVariable transformations[3].options.limitField]"},
		at:    map[string]string{"/panels/0/transform": `[{"type":"filterFieldsByName","variable":"fields"},{"count":"${n}","type":"limit"}]`}}})
}

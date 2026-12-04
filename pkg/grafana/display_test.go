package grafana

import (
	"fmt"
	"strings"
	"testing"
)

func optionsPanel(t *testing.T, typ, options, defaults string) []byte {
	t.Helper()
	if defaults == "" {
		defaults = "{}"
	}
	return panelWith(t, fmt.Sprintf(`{"type":%q,"options":%s,"fieldConfig":{"defaults":%s,"overrides":[]}}`, typ, options, defaults))
}

func TestChartOptionsAreConvertedOrReported(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("n", 201)
	seriesEntry := `{"x":{"matcher":{"id":"byName","options":"a"}},"y":{"matcher":{"id":"byNames","options":["b","c"]}},"frame":{"matcher":{"id":"byRefId","options":"A"}},"name":{"fixed":"S"},"pointSize":{"field":"s"},"pointColor":{"field":"c"}}`
	runImports(t, []importCase{
		{name: "xy series with matchers", raw: optionsPanel(t, "xychart", `{"mapping":"manual","series":[`+seriesEntry+`,
			{"x":{"matcher":{"id":"byType"}},"y":{"matcher":{"id":"byValue"}},"frame":{"matcher":{"id":"byRefId","options":"Z"}},"name":"`+long+`","size":"`+long+`"},
			{"x":"x","y":"/re/","frame":{"matcher":{"id":"byName","options":"f"}},"color":"col"},
			{"y":{"matcher":{"id":"byRegexp","options":"r.*"}},"frame":{"matcher":{"id":"byRegexp","options":"f.*"}},"name":{"fixed":1}},
			{"y":{"matcher":{"id":"byName","options":"`+strings.Repeat("y", 501)+`"}}}]}`, `{"custom":{"pointSize":{"fixed":0.5,"min":9,"max":3}}}`),
			lines: []string{"panels[0] xychart partial: Only fields chosen by name, and Y fields chosen by name, names or a regular expression, are supported. | A field name must be between 1 and 200 characters. | Only point sizes from 1 to 40 are supported. | The smallest point size must not exceed the largest. | Some Grafana options of this panel are not supported yet. [options.series[1].x options.series[1].size options.series[1].y options.series[1].frame options.series[1].name options.series[4].y fieldConfig.defaults.custom.pointSize.fixed fieldConfig.defaults.custom.pointSize.min fieldConfig.defaults.custom.pointSize.max options.series[3].name.fixed]"},
			at:    map[string]string{"/panels/0/display/series/0": `{"color":"c","name":"S","query":"A","size":"s","x":"a","y":"/^(?:b|c)$/"}`, "/panels/0/display/series/3": `{"frame":"/f.*/","y":"/r.*/"}`}},
		{name: "too many xy series and an excluded-field list that cannot be matched", raw: optionsPanel(t, "xychart", `{"mapping":"manual","series":`+repeatJSON(`{"y":"b"}`, 21)+`}`, ""),
			lines: []string{"panels[0] xychart partial: At most 20 series are supported. [options.series]"}},
		{name: "xy exclusions", raw: optionsPanel(t, "xychart", `{"dims":{"x":"`+long+`","exclude":[5]}}`, ""),
			lines: []string{"panels[0] xychart partial: A field name must be between 1 and 200 characters. | The excluded fields must be a list of names. [options.dims.x options.dims.exclude]"}},
		{name: "candlestick colors", raw: optionsPanel(t, "candlestick", `{"colors":{"up":"nope!","down":"red"},"fields":{"open":"o"},"includeAllFields":true}`, ""),
			lines: []string{"panels[0] candlestick partial: The candle color \"nope!\" is not supported yet. [options.colors.up]"}},
		{name: "node graph units and arcs", raw: optionsPanel(t, "nodeGraph", `{"nodes":{"mainStatUnit":"ms","secondaryStatUnit":"suffix:","arcs":[{"field":"a","color":"red"},{"field":"b","color":"nope!"}]},"edges":{"mainStatUnit":"s"},"zoomMode":"greedy"}`, ""),
			lines: []string{"panels[0] nodeGraph partial: The node and edge units differ, so neither is applied. | Unit suffix: is not supported yet. | This arc needs a field and a color SlashObserve supports. [options.nodes.mainStatUnit options.edges.mainStatUnit options.nodes.secondaryStatUnit options.nodes.arcs[1]]"},
			at:    map[string]string{"/panels/0/overrides": `[{"color":"#F2495C","match":{"field":"a"}}]`}},
		{name: "trace span filters", raw: optionsPanel(t, "traces", `{"spanFilters":{"query":"`+strings.Repeat("q", 501)+`","from":"5 years","to":"2ms","matchesOnly":true,"serviceName":["a"],"serviceNameOperator":"!="}}`, ""),
			lines: []string{"panels[0] traces partial: The span search must be between 1 and 200 characters. | A span duration filter is a number with the unit ns, us, ms, s, m or h, up to 24 hours. [options.spanFilters.query options.spanFilters.from]"},
			at:    map[string]string{"/panels/0/display": `{"excludeServices":true,"matchesOnly":true,"maxSpanDuration":2,"serviceNames":["a"]}`}},
	})
}

func TestPanelOptionsAreConvertedOrReported(t *testing.T) {
	t.Parallel()
	runImports(t, []importCase{
		{name: "stat reducers and row limits", raw: optionsPanel(t, "stat", `{"reduceOptions":{"calcs":["bogus"],"limit":0},"text":{"titleSize":500}}`, ""),
			lines: []string{"panels[0] stat partial: The reducer bogus is not supported yet. | The row limit must be a whole number from 1 to 5000. | The text size must be a whole number from 1 to 200. [options.reduceOptions.calcs options.reduceOptions.limit options.text.titleSize]"}},
		{name: "legend values and tooltip sizes", raw: optionsPanel(t, "timeseries", `{"legend":{"calcs":["mean","mean","bogus","max","min","last","first","sum","count","range","delta","diff"],"asTable":false},"tooltip":{"maxWidth":"wide","maxHeight":2000}}`, ""),
			lines: []string{"panels[0] timeseries partial: The tooltip size must be a number of pixels from 100 to 2000. | Some legend values are not supported yet. [options.tooltip.maxWidth options.legend.calcs]"},
			at:    map[string]string{"/panels/0/display": `{"legendMode":"list","legendValues":["mean","max","min","last","first","sum","count","range"],"tooltipMaxHeight":2000}`}},
		{name: "table footers and size limits", raw: optionsPanel(t, "table", `{"footer":{"show":true,"reducer":["sum","sum","bogus","mean","max","min","last"]},"minVizWidth":-1}`, ""),
			lines: []string{"panels[0] table partial: Some footer values are not supported yet. | Some Grafana options of this panel are not supported yet. [options.footer.reducer options.minVizWidth]"},
			at:    map[string]string{"/panels/0/display": `{"footer":["sum","mean","max","min","last"]}`}},
		{name: "bar gauge size limits", raw: optionsPanel(t, "bargauge", `{"sizing":"manual","minVizWidth":-1,"maxVizHeight":"big"}`, ""),
			lines: []string{"panels[0] bargauge partial: A size limit must be a whole number from 1 to 2000. [options.minVizWidth options.maxVizHeight]"},
			at:    map[string]string{"/panels/0/display": `{"minHeight":16}`}},
		{name: "heatmap colors, axes and cells", raw: optionsPanel(t, "heatmap", `{"calculate":false,"color":{"mode":"opacity","fill":"nope!","scale":"exponential","exponent":5,"min":"x"},
			"yAxis":{"axisLabel":"`+strings.Repeat("a", 101)+`","unit":"suffix:","decimals":20},"cellValues":{"unit":"bytes","decimals":1.5},
			"calculation":{"xBuckets":{"mode":"size","value":"-1","scale":{"type":"log","log":2}},"yBuckets":{"scale":{"type":"log","log":3}}}}`, ""),
			lines: []string{"panels[0] heatmap partial: The heatmap color \"nope!\" is not supported yet. | The color exponent is kept between 0.1 and 2. | This value is not a number. | Decimals are kept as a whole number between 0 and 10. | The bucket size or count must be a positive number. | Only log base 2 and 10 are supported. | Unit suffix: is not supported yet. | The axis label was cut to 100 characters. [options.color.fill options.color.exponent options.color.min options.cellValues.decimals options.calculation.xBuckets.value options.calculation.yBuckets.scale.log options.yAxis.unit options.yAxis.decimals options.yAxis.axisLabel]"},
			at:    map[string]string{"/panels/0/display/xBuckets": `{"mode":"size"}`, "/panels/0/display/xBucketLogBase": "<missing>", "/panels/0/display/cellUnit": `"bytes"`}},
		{name: "heatmap schemes and count buckets", raw: optionsPanel(t, "heatmap", `{"calculate":true,"color":{"mode":"scheme","scheme":"Neon"},"calculation":{"xBuckets":{"mode":"count"},"yBuckets":{"mode":"size","value":"10s"}}}`, ""),
			lines: []string{"panels[0] heatmap partial: The heatmap color scheme Neon is not supported yet. | The bucket size or count must be a positive number. [options.color.scheme options.calculation.yBuckets.value]"},
			at:    map[string]string{"/panels/0/display/xBuckets": "<missing>"}},
		{name: "repeats, times and data points", raw: panelWith(t, `{"repeat":"nope","timeFrom":"yesterday","timeShift":"later","maxDataPoints":5,"interval":"often"}`),
			lines: []string{"panels[0] stat partial: Its repeat variable $nope could not be imported, so the panel is not repeated. | The relative time yesterday is not supported yet. | The time shift later is not supported yet. | Only 10 to 11000 data points are supported. | The min interval often cannot be kept; SlashObserve picks the step. [repeat timeFrom timeShift maxDataPoints interval]"}},
	})
}

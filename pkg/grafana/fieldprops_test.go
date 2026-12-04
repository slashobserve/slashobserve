package grafana

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/slashobserve/slashobserve/pkg/spec"
)

func fieldPanel(t *testing.T, typ, defaults, overrides string) []byte {
	t.Helper()
	if overrides == "" {
		overrides = "[]"
	}
	return panelWith(t, fmt.Sprintf(`{"type":%q,"fieldConfig":{"defaults":%s,"overrides":%s}}`, typ, defaults, overrides))
}

func override(props string) string {
	return `[{"matcher":{"id":"byName","options":"x"},"properties":` + props + `}]`
}

func TestPropGatesDecideWhichPanelsDrawAProperty(t *testing.T) {
	t.Parallel()
	const skipped, notDrawn, converted = "skipped", "not drawn", "converted"
	cases := []struct {
		id   string
		typ  spec.PanelType
		want string
	}{
		{"fieldMinMax", spec.Gauge, converted},
		{"fieldMinMax", spec.Stat, skipped},
		{"actions", spec.Text, skipped},
		{"actions", spec.Table, converted},
		{"filterable", spec.Stat, notDrawn},
		{"custom.width", spec.Stat, skipped},
		{"custom.transform", spec.Timeseries, converted},
		{"custom.transform", spec.Stat, skipped},
		{"custom.pointShape", spec.Timeseries, skipped},
		{"custom.pointShape", spec.XYChart, converted},
		{"custom.lineWidth", spec.XYChart, converted},
		{"custom.lineWidth", spec.BarChart, converted},
		{"custom.stacking", spec.Histogram, converted},
		{"custom.hideFrom", spec.StateTimeline, converted},
		{"color", spec.Heatmap, notDrawn},
		{"custom.thresholdsStyle", spec.Stat, skipped},
		{"custom.neutral", spec.Gauge, converted},
		{"custom.neutral", spec.Stat, skipped},
		{"custom.axisLabel", spec.StateTimeline, notDrawn},
		{"custom.axisLabel", spec.Stat, skipped},
		{"unit", spec.Stat, converted},
		{"not.a.prop", spec.Stat, skipped},
	}
	for _, c := range cases {
		t.Run(fmt.Sprintf("%s on %s", c.id, c.typ), func(t *testing.T) {
			t.Parallel()
			handler, ok := (&panelBuild{typ: c.typ}).propHandler(c.id)
			got := skipped
			switch {
			case ok && reflect.ValueOf(handler).Pointer() == reflect.ValueOf(propNotDrawn).Pointer():
				got = notDrawn
			case ok:
				got = converted
			}
			if got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
		})
	}
}

func TestFieldPropertiesAreConvertedOrReported(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("n", 201)
	steps := `{"mode":"absolute","steps":[{"color":"transparent","value":null},{"color":"red","value":1},{"color":"blue","value":1},{"color":"nope!","value":2},` +
		strings.TrimPrefix(repeatSteps(3, 12), "[")
	runImports(t, []importCase{
		{name: "units, decimals and min above max", raw: fieldPanel(t, "stat", `{"unit":"suffix:","decimals":12.5,"min":5,"max":"1"}`, ""),
			lines: []string{"panels[0] stat partial: Unit suffix: is not supported yet. | Decimals are kept as a whole number between 0 and 10. | The minimum is not below the maximum, so neither is kept. [fieldConfig.defaults.unit fieldConfig.defaults.decimals fieldConfig.defaults.max]"},
			at:    map[string]string{"/panels/0/decimals": "10", "/panels/0/min": "<missing>"}},
		{name: "display names and no-value text", raw: fieldPanel(t, "stat", `{"displayName":"${__cell_0} `+long+`","displayNameFromDS":"x","noValue":0}`, ""),
			lines: []string{"panels[0] stat partial: The display name token ${__cell_0} is not supported yet. | The display name was cut to 200 characters. [fieldConfig.defaults.displayName]"},
			at:    map[string]string{"/panels/0/noValue": `"0"`}},
		{name: "long no-value text", raw: fieldPanel(t, "stat", `{"noValue":"`+long+`"}`, ""),
			lines: []string{"panels[0] stat partial: The no-value text was cut to 100 characters. [fieldConfig.defaults.noValue]"}},
		{name: "thresholds that repeat, have bad colors or are too many", raw: fieldPanel(t, "stat", `{"thresholds":`+steps+`}}`, ""),
			lines: []string{"panels[0] stat partial: Thresholds that repeat a value are not kept. | The threshold color \"nope!\" is not supported yet. | A panel holds at most 10 thresholds. [fieldConfig.defaults.thresholds.steps[2] fieldConfig.defaults.thresholds.steps[3] fieldConfig.defaults.thresholds.steps[13] fieldConfig.defaults.thresholds.steps[14] fieldConfig.defaults.thresholds.steps[15]]"}},
		{name: "unknown and undrawn color modes", raw: fieldPanel(t, "stat", `{"color":{"mode":"weird"}}`, override(`[{"id":"color","value":{"mode":"palette-classic-by-name"}},{"id":"color","value":{"mode":"fixed","fixedColor":"???"}}]`)),
			lines: []string{"panels[0] stat partial: The color mode weird is not supported yet. | The color mode palette-classic-by-name is not drawn on stat panels. | This fixed color is not supported yet. [fieldConfig.defaults.color fieldConfig.overrides[0].properties[0] fieldConfig.overrides[0].properties[1]]"}},
		{name: "series color modes on time series", raw: fieldPanel(t, "timeseries", `{"color":{"mode":"continuous-GrYlRd","seriesBy":"min"}}`, override(`[{"id":"color","value":{"mode":"thresholds","seriesBy":"last"}},{"id":"color","value":{"mode":"palette-classic"}},{"id":"color","value":{"mode":"shades","fixedColor":"red"}}]`)),
			at: map[string]string{"/panels/0/colorMode": `"scheme"`, "/panels/0/colorBy": `"min"`, "/panels/0/overrides/0": `{"color":"#F2495C","colorBy":"last","colorMode":"shades","match":{"series":"x"}}`}},
		{name: "a histogram colored by one threshold uses its color", raw: fieldPanel(t, "histogram", `{"color":{"mode":"thresholds"},"thresholds":{"steps":[{"color":"green","value":null}]}}`, ""),
			at: map[string]string{"/panels/0/color": `"#73BF69"`}},
		{name: "unsupported series styles", raw: fieldPanel(t, "timeseries", `{"custom":{"drawStyle":"area","lineStyle":{"fill":"zigzag"},"lineColor":"nope!","lineInterpolation":"curvy","showPoints":"sometimes","transform":"flip","fillBelowTo":"`+long+`","thresholdsStyle":{"mode":"glow"},"axisLabel":"`+long+`","axisWidth":500,"axisPlacement":"top","scaleDistribution":{"type":"log","log":3}}}`, ""),
			lines: []string{"panels[0] timeseries partial: The draw style area is not supported yet. | The line style zigzag is not supported yet. | The line interpolation curvy is not supported yet. | The point display sometimes is not supported yet. | This line color is not supported yet. | Value axes at the top or bottom and ordinal value scales are not part of SlashObserve. | The axis label was cut to 100 characters. | Only log base 2 and 10 are supported. | The axis width was cut to 400 pixels. | The value transform flip is not supported yet. | The series to fill down to has a name longer than 200 characters. | The threshold style glow is not supported yet. [fieldConfig.defaults.custom.drawStyle fieldConfig.defaults.custom.lineStyle.fill fieldConfig.defaults.custom.lineInterpolation fieldConfig.defaults.custom.showPoints fieldConfig.defaults.custom.lineColor fieldConfig.defaults.custom.axisPlacement fieldConfig.defaults.custom.axisLabel fieldConfig.defaults.custom.scaleDistribution.log fieldConfig.defaults.custom.axisWidth fieldConfig.defaults.custom.transform fieldConfig.defaults.custom.fillBelowTo fieldConfig.defaults.custom.thresholdsStyle.mode]"}},
		{name: "bad dash patterns, symlog thresholds and auto point sizes", raw: fieldPanel(t, "timeseries", `{"custom":{"lineStyle":{"fill":"dash","dash":[0,5]},"showPoints":"auto","pointSize":4,"scaleDistribution":{"type":"symlog","linearThreshold":0},"stacking":{"mode":"normal","group":"`+long+`"}}}`, ""),
			lines: []string{"panels[0] timeseries partial: A dash pattern is drawn as one dash length and one gap length, each from 1 to 100 pixels. | A point size of 4 on automatic points is not kept, because the Spec cannot tell it from no size. | The stacking group name is kept up to 50 characters. | The linear threshold must be above zero. [fieldConfig.defaults.custom.lineStyle.dash fieldConfig.defaults.custom.pointSize fieldConfig.defaults.custom.stacking.group fieldConfig.defaults.custom.scaleDistribution.linearThreshold]"}},
		{name: "overrides write defaults explicitly", raw: fieldPanel(t, "timeseries", `{"custom":{"lineStyle":{"fill":"dash","dash":[4,4]},"insertNulls":1000,"drawStyle":"bars","barAlignment":0.5}}`, override(`[
			{"id":"custom.lineInterpolation","value":"linear"},{"id":"custom.showPoints","value":"auto"},
			{"id":"custom.spanNulls","value":0},{"id":"custom.scaleDistribution","value":{"type":"linear"}},{"id":"custom.lineStyle","value":{"fill":"dash","dash":[10,10]}},
			{"id":"custom.insertNulls","value":false},{"id":"custom.barAlignment","value":0},{"id":"custom.stacking","value":{"mode":"none","group":"B"}}]`)),
			lines: []string{"panels[0] timeseries partial: Bars align before, on or after their sample. | An override cannot turn off the nulls a panel inserts. [fieldConfig.defaults.custom.barAlignment fieldConfig.overrides[0].properties[5]]"},
			at:    map[string]string{"/panels/0/overrides/0": `{"barAlignment":"center","lineDash":[10,10],"lineInterpolation":"linear","lineStyle":"dashed","match":{"series":"x"},"points":"auto","scale":"linear","spanNulls":false,"stack":"none"}`}},
		{name: "xy point shapes", raw: fieldPanel(t, "xychart", `{"custom":{"pointShape":"star"}}`, override(`[{"id":"custom.pointShape","value":"circle"}]`)),
			lines: []string{"panels[0] xychart partial: The point shape star is not supported yet. [fieldConfig.defaults.custom.pointShape]"}},
		{name: "an override log base of ten is explicit", raw: fieldPanel(t, "timeseries", `{}`, override(`[{"id":"custom.scaleDistribution","value":{"type":"log","log":10}}]`)),
			at: map[string]string{"/panels/0/overrides/0": `{"logBase":10,"match":{"series":"x"},"scale":"log"}`}},
		{name: "a transparent fill on bars is drawn opaque", raw: fieldPanel(t, "barchart", `{"custom":{"fillOpacity":0}}`, ""),
			lines: []string{"panels[0] barchart partial: A fully transparent fill is drawn opaque. [fieldConfig.defaults.custom.fillOpacity]"}},
		{name: "histogram stacking in an override", raw: fieldPanel(t, "histogram", `{}`, override(`[{"id":"custom.stacking","value":{"mode":"normal"}}]`)),
			lines: []string{"panels[0] histogram partial: Stacking applies to the whole histogram, not to one series. [fieldConfig.overrides[0].properties[0]]"}},
		{name: "hiding from the legend on a stat", raw: fieldPanel(t, "stat", `{"custom":{"hideFrom":{"legend":true,"tooltip":true,"viz":false}}}`, ""),
			lines: []string{"panels[0] stat partial: Hiding series from the legend works on time series, trend, bar chart, histogram, pie chart and XY chart panels only. | Hiding series from the tooltip works on time series, trend, bar chart, histogram, pie chart, XY chart, state timeline and status history panels only. [fieldConfig.defaults.custom.hideFrom.legend fieldConfig.defaults.custom.hideFrom.tooltip]"}},
		{name: "links on a text panel and one-click links", raw: panelWith(t, `{"type":"text","options":{"content":"x"},"links":[{"title":"a","url":"https://a"}]}`),
			lines: []string{"panels[0] text partial: Links on text panels are not supported yet. [links]"}},
		{name: "one-click links on a time series", raw: fieldPanel(t, "timeseries", `{"links":[{"title":"a","url":"https://a","oneClick":true}]}`, ""),
			lines: []string{"panels[0] timeseries partial: One click links are drawn on stat, gauge, bar gauge and table panels only. [fieldConfig.defaults.links[0].oneClick]"}},
	})
}

func repeatSteps(from, n int) string {
	steps := make([]string, n)
	for i := range steps {
		steps[i] = fmt.Sprintf(`{"color":"green","value":%d}`, from+i)
	}
	return "[" + strings.Join(steps, ",") + "]"
}

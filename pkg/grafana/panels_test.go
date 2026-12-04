package grafana

import (
	"fmt"
	"strings"
	"testing"
)

func unknownOptions(n int) string {
	items := make([]string, n)
	for i := range items {
		items[i] = fmt.Sprintf(`"o%03d":1`, i)
	}
	return "{" + strings.Join(items, ",") + "}"
}

func TestPanelsAreBuiltPlacedOrPlaceheld(t *testing.T) {
	t.Parallel()
	pos := `"gridPos":{"x":0,"y":0,"w":6,"h":4}`
	optionPaths := make([]string, 100)
	for i := range optionPaths {
		optionPaths[i] = fmt.Sprintf("options.o%03d", i)
	}
	runImports(t, []importCase{
		{name: "a library panel without its definition", raw: dashboardWith(t, `{"panels":[{"id":1,`+pos+`,"libraryPanel":{"uid":"u1"}},{"id":2,"gridPos":{"x":6,"y":0,"w":6,"h":4},"libraryPanel":{"uid":"u2","name":"Shared"}}]}`),
			lines: []string{
				"panels[0] placeholder placeholder: Library panels are not supported, and the definition of library panel u1 was not included in the JSON. Export the dashboard for sharing externally to bring it in as a normal panel.",
				"panels[1] placeholder placeholder: Library panels are not supported, and the definition of library panel Shared was not included in the JSON. Export the dashboard for sharing externally to bring it in as a normal panel.",
			}},
		{name: "a library panel defined in the export is inlined", raw: dashboardWith(t, `{"__elements":{"u1":{"model":{"id":9,"type":"stat","title":"Lib","targets":[{"refId":"A","expr":"up"}]}}},
			"panels":[{"id":1,`+pos+`,"libraryPanel":{"uid":"u1"}},{"type":"row","id":2,"gridPos":{"x":0,"y":4,"w":24,"h":1},"title":"R","collapsed":true,"panels":[{"id":3,"title":"Own","gridPos":{"x":0,"y":5,"w":6,"h":4},"libraryPanel":{"uid":"u1"}}]}]}`),
			lines: []string{"panels[0] stat imported", "panels[1].panels[0] stat imported"},
			at:    map[string]string{"/panels/0/title": `"Lib"`, "/panels/1/panels/0/title": `"Own"`}},
		{name: "panels too wide for the grid are moved", raw: dashboardWith(t, `{"panels":[{"id":1,"type":"stat","gridPos":{"x":20,"y":0,"w":10,"h":4},"targets":[{"refId":"A","expr":"up"}]},{"id":2,"type":"mystery","gridPos":{"x":20,"y":4,"w":10,"h":4}}]}`),
			lines: []string{"panels[0] stat partial: Moved or resized to fit the grid. [gridPos]", "panels[1] placeholder placeholder: Grafana panel type mystery is not supported yet. | Moved or resized to fit the grid. [gridPos]"}},
		{name: "a placeholder lists at most a hundred queries", raw: panelWith(t, `{"type":"mystery","targets":`+repeatJSON(`{"refId":"A","expr":"up"}`, 103)+`}`),
			lines: []string{"panels[0] placeholder placeholder: Grafana panel type mystery is not supported yet. | 3 more queries were not imported. [targets]"}},
		{name: "past a hundred reported options the rest are counted", raw: panelWith(t, `{"options":`+unknownOptions(102)+`}`),
			lines: []string{"panels[0] stat partial: Some Grafana options of this panel are not supported yet. | 2 more options were not imported. [" + strings.Join(optionPaths, " ") + "]"}},
		{name: "long titles and descriptions are cut and untitled panels named", raw: dashboardWith(t, `{"panels":[{"type":"stat",`+pos+`,"title":"`+strings.Repeat("t", 201)+`","description":"`+strings.Repeat("d", 2001)+`","targets":[{"refId":"A","expr":"up"}]},{"type":"stat","gridPos":{"x":6,"y":0,"w":6,"h":4},"targets":[{"refId":"A","expr":"up"}]}]}`),
			lines: []string{"panels[0] stat partial: The title was cut to 200 characters. | The description was cut to 2000 characters. [title description]", "panels[1] stat imported"},
			at:    map[string]string{"/panels/1/title": `"Panel pn2"`, "/panels/1/titleHidden": "true"}},
		{name: "panel time zones", raw: dashboardWith(t, `{"panels":[
			{"id":1,"type":"timeseries",`+pos+`,"targets":[{"refId":"A","expr":"up"}],"options":{"timezone":["UTC","utc"]}},
			{"id":2,"type":"timeseries","gridPos":{"x":6,"y":0,"w":6,"h":4},"targets":[{"refId":"A","expr":"up"}],"options":{"timezone":["utc","Europe/Paris"]}},
			{"id":3,"type":"timeseries","gridPos":{"x":12,"y":0,"w":6,"h":4},"targets":[{"refId":"A","expr":"up"}],"options":{"timezone":[1]}},
			{"id":4,"type":"timeseries","gridPos":{"x":18,"y":0,"w":6,"h":4},"targets":[{"refId":"A","expr":"up"}],"options":{"timezone":{"zone":"utc"}}}]}`),
			lines: []string{
				"panels[0] timeseries imported",
				"panels[1] timeseries partial: A panel draws its times in one time zone, and Grafana's list of zones must hold a single supported one. [options.timezone]",
				"panels[2] timeseries partial: A panel draws its times in one time zone, and Grafana's list of zones must hold a single supported one. [options.timezone]",
				"panels[3] timeseries partial: A panel draws its times in one time zone, and Grafana's list of zones must hold a single supported one. [options.timezone]",
			},
			at: map[string]string{"/panels/0/timezone": `"utc"`}},
		{name: "text panels", raw: dashboardWith(t, `{"templating":{"list":[{"name":"v","type":"custom","query":"a"}]},"panels":[
			{"id":1,"type":"text",`+pos+`,"repeat":"v","options":{"mode":"code","content":"`+strings.Repeat("c", 20001)+`","code":{"language":"rust","showLineNumbers":true}}},
			{"id":2,"type":"text","gridPos":{"x":6,"y":0,"w":6,"h":4},"mode":"markdown","content":"# hi","options":{"code":{"language":"go"}}}]}`),
			lines: []string{"panels[0] text partial: This language is shown as plain text. | The text was cut to 20000 characters. | Repeating text panels is not supported yet. [options.code.language options.content repeat]", "panels[1] text imported"},
			at:    map[string]string{"/panels/0/code": `{"lineNumbers":true}`, "/panels/1/content": `"# hi"`, "/panels/1/code": "<missing>"}},
	})
}

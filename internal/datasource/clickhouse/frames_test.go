package clickhouse

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/datasource"
)

func logRows(n int) *resultSet {
	rs := &resultSet{columns: []column{{name: "Timestamp", typ: datasource.FieldTime}, {name: "Body", typ: datasource.FieldString}}}
	start := time.Date(2026, 11, 6, 12, 0, 0, 0, time.UTC)
	for i := range n {
		rs.rows = append(rs.rows, []any{start.Add(time.Duration(i) * time.Second), "line"})
	}
	return rs
}

func TestRawFramesNeverMarkACompleteResultTruncated(t *testing.T) {
	cases := []struct {
		name      string
		rows      int
		unapplied []string
		want      *datasource.FrameMeta
	}{
		{"exactly the row limit", 3, nil, nil},
		{"fewer rows than the limit", 2, nil, nil},
		{"no rows", 0, nil, nil},
		{"unapplied filters are named", 3, []string{"service"}, &datasource.FrameMeta{UnappliedFilters: []string{"service"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			frames, err := rawFrames(logRows(tc.rows), datasource.Limits{MaxRows: 3, MaxPoints: 100}, tc.unapplied)
			if err != nil {
				t.Fatal(err)
			}
			if len(frames) != 1 || frames[0].Rows() != tc.rows {
				t.Fatalf("frames = %+v, want one frame of %d rows", frames, tc.rows)
			}
			if !reflect.DeepEqual(frames[0].Meta, tc.want) {
				t.Fatalf("meta = %+v, want %+v", frames[0].Meta, tc.want)
			}
		})
	}
}

func TestCutFrameMarksTruncationOnlyPastTheLimit(t *testing.T) {
	cases := []struct {
		name      string
		rows      int
		wantRows  int
		truncated bool
	}{
		{"one row past the limit is cut", 4, 3, true},
		{"exactly the limit is complete", 3, 3, false},
		{"fewer rows than the limit", 2, 2, false},
		{"no rows", 0, 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			frame := cutFrame(logRows(tc.rows), 3)
			if frame.Rows() != tc.wantRows {
				t.Fatalf("rows = %d, want %d", frame.Rows(), tc.wantRows)
			}
			if got := frame.Meta != nil && frame.Meta.Truncated; got != tc.truncated {
				t.Fatalf("truncated = %v, want %v (meta %+v)", got, tc.truncated, frame.Meta)
			}
		})
	}
}

func TestTableFrameAddsNanosecondTimesForADateTime64_9Timestamp(t *testing.T) {
	at := time.Date(2026, 11, 6, 12, 0, 0, 123456789, time.UTC)
	cases := []struct {
		name   string
		column column
		want   []string
	}{
		{"DateTime64(9)", column{name: "Timestamp", typ: datasource.FieldTime, dbType: "DateTime64(9)"}, []string{"time:Timestamp", "string:Body", "string:TimeNs"}},
		{"Nullable DateTime64(9)", column{name: "Timestamp", typ: datasource.FieldTime, dbType: "Nullable(DateTime64(9))"}, []string{"time:Timestamp", "string:Body", "string:TimeNs"}},
		{"DateTime64(3)", column{name: "Timestamp", typ: datasource.FieldTime, dbType: "DateTime64(3)"}, []string{"time:Timestamp", "string:Body"}},
		{"DateTime", column{name: "Timestamp", typ: datasource.FieldTime, dbType: "DateTime"}, []string{"time:Timestamp", "string:Body"}},
		{"another column name", column{name: "At", typ: datasource.FieldTime, dbType: "DateTime64(9)"}, []string{"time:At", "string:Body"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rs := &resultSet{columns: []column{tc.column, {name: "Body", typ: datasource.FieldString}}, rows: [][]any{{at, "line"}, {nil, "gap"}}}
			f := rs.tableFrame()
			var names []string
			for _, field := range f.Fields {
				names = append(names, string(field.Type)+":"+field.Name)
			}
			if fmt.Sprint(names) != fmt.Sprint(tc.want) {
				t.Fatalf("fields = %v, want %v", names, tc.want)
			}
			if len(tc.want) != 3 {
				return
			}
			if got := f.Fields[2].Values; len(got) != 2 || got[0] != "1793966400123456789" || got[1] != nil {
				t.Fatalf("TimeNs = %v", got)
			}
			if ns, ok := datasource.TimeNsOf(f, 0); !ok || ns != 1793966400123456789 {
				t.Fatalf("TimeNsOf = %d, %v", ns, ok)
			}
			if _, ok := datasource.TimeNsOf(f, 1); ok {
				t.Fatal("TimeNsOf found a value in a null row")
			}
		})
	}
}

func TestSeriesFramesSortEachGroupByTimeKeepingTheGroupOrder(t *testing.T) {
	at := func(s int) time.Time { return time.Date(2026, 11, 6, 12, 0, s, 0, time.UTC) }
	rs := &resultSet{
		columns: []column{{name: "Time", typ: datasource.FieldTime}, {name: "svc", typ: datasource.FieldString}, {name: "n", typ: datasource.FieldNumber}},
		rows: [][]any{
			{at(3), "b", int64(30)},
			{at(2), "a", int64(20)},
			{at(1), "b", int64(10)},
			{at(1), "a", int64(1)},
			{at(2), "b", int64(11)},
		},
	}

	frames := rs.seriesFrames()

	if len(frames) != 2 || frames[0].Labels["svc"] != "b" || frames[1].Labels["svc"] != "a" {
		t.Fatalf("frames = %+v, want groups b then a", frames)
	}
	wantTimes := [][]time.Time{{at(1), at(2), at(3)}, {at(1), at(2)}}
	wantValues := [][]float64{{10, 11, 30}, {1, 20}}
	for i, f := range frames {
		for j, v := range f.Fields[0].Values {
			if !v.(time.Time).Equal(wantTimes[i][j]) || f.Fields[1].Values[j] != datasource.Number(wantValues[i][j]) {
				t.Fatalf("frame %d row %d = %v, %v; want %v, %v", i, j, v, f.Fields[1].Values[j], wantTimes[i][j], wantValues[i][j])
			}
		}
	}
}

package datasource

import (
	"reflect"
	"testing"
)

func TestMergeMetaSumsCounts(t *testing.T) {
	frames := []Frame{
		{Meta: &FrameMeta{Partial: true, RowsTotal: 10, JobsDone: 1, JobsTotal: 6, InspectedBytes: 100, Bytes: 7}},
		{},
		{Meta: &FrameMeta{Truncated: true, RowsTotal: 20, JobsDone: 2, JobsTotal: 3, InspectedBytes: 50, Bytes: 8}},
	}
	got := MergeMeta(frames)
	want := FrameMeta{Truncated: true, Partial: true, RowsTotal: 10, JobsDone: 3, JobsTotal: 9, InspectedBytes: 150, Bytes: 15}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("merged = %+v, want %+v", got, want)
	}
	if got := MergeMeta(nil); !reflect.DeepEqual(got, FrameMeta{}) {
		t.Fatalf("merged nothing = %+v, want zero", got)
	}
}

func TestMarkPartialGivesAnEmptyResultAFrameToCarryTheFlag(t *testing.T) {
	frames := MarkPartial(nil, "store a is down")

	got := MergeMeta(frames)
	if len(frames) != 1 || len(frames[0].Fields) != 0 || !got.Partial || got.Warning != "store a is down" {
		t.Fatalf("frames = %+v, merged = %+v", frames, got)
	}
}

func TestMarkUnapplied(t *testing.T) {
	tests := []struct {
		name   string
		frames []Frame
		keys   []string
		want   []Frame
	}{
		{"no keys leaves the frames alone", []Frame{{Name: "a"}}, nil, []Frame{{Name: "a"}}},
		{"no frames gets one to carry the keys", nil, []string{"service"}, []Frame{{Fields: []Field{}, Meta: &FrameMeta{UnappliedFilters: []string{"service"}}}}},
		{"keys go on the first frame and keep its meta", []Frame{{Name: "a", Meta: &FrameMeta{Truncated: true, UnappliedFilters: []string{"host"}}}, {Name: "b"}}, []string{"service", "host"}, []Frame{{Name: "a", Meta: &FrameMeta{Truncated: true, UnappliedFilters: []string{"host", "service"}}}, {Name: "b"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := MarkUnapplied(tt.frames, tt.keys); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("frames = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestMergeMetaJoinsEachWarningOnce(t *testing.T) {
	frames := []Frame{
		{Meta: &FrameMeta{Partial: true, Warning: "store a is down"}},
		{Meta: &FrameMeta{Partial: true, Warning: "store b is slow"}},
		{Meta: &FrameMeta{Partial: true, Warning: "store a is down"}},
	}

	if got := MergeMeta(frames).Warning; got != "store a is down; store b is slow" {
		t.Fatalf("warning = %q", got)
	}
}

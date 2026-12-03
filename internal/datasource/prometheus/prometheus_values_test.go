package prometheus_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/slashobserve/slashobserve/internal/datasource"
)

func TestQueryRangeKeepsNaNAndInfiniteSamples(t *testing.T) {
	ds, _ := matrixServer(t, 0, 0, `{"metric":{"__name__":"q"},"values":[[1700000000,"NaN"],[1700000060,"+Inf"],[1700000120,"-Inf"],[1700000180,"0.5"]]}`)
	now := time.Unix(1_700_000_200, 0)
	frames, err := ds.QueryRange(context.Background(), datasource.Query{Text: "q"}, datasource.TimeRange{From: now.Add(-5 * time.Minute), To: now}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 1 {
		t.Fatalf("frames = %+v", frames)
	}
	values := frames[0].Fields[1].Values
	nan, isNaN := values[0].(datasource.NonFinite)
	if !isNaN || !math.IsNaN(float64(nan)) {
		t.Errorf("first value = %#v, want a non-finite NaN", values[0])
	}
	if values[1] != datasource.NonFinite(math.Inf(1)) || values[2] != datasource.NonFinite(math.Inf(-1)) || values[3] != 0.5 {
		t.Errorf("values = %#v", values)
	}
}

package queryproxy

import (
	"encoding/json"
	"fmt"
	"math"
	"time"

	"github.com/slashobserve/slashobserve/internal/datasource"
)

type wireFrame struct {
	Ref    string            `json:"ref"`
	Name   string            `json:"name,omitempty"`
	Labels map[string]string `json:"labels,omitempty"`
	Fields []wireField       `json:"fields"`
}

type wireField struct {
	Name     string               `json:"name"`
	Type     datasource.FieldType `json:"type"`
	Values   []any                `json:"values"`
	Entities *wireEntities        `json:"entities,omitempty"`
}

type wireEntities struct {
	NaN    []int `json:"nan,omitempty"`
	Inf    []int `json:"inf,omitempty"`
	NegInf []int `json:"neg_inf,omitempty"`
}

func (e *wireEntities) add(i int, v float64) *wireEntities {
	if e == nil {
		e = &wireEntities{}
	}
	switch {
	case math.IsNaN(v):
		e.NaN = append(e.NaN, i)
	case v > 0:
		e.Inf = append(e.Inf, i)
	default:
		e.NegInf = append(e.NegInf, i)
	}
	return e
}

func MarshalFrames(queries []QueryResult) ([]byte, error) {
	out := []wireFrame{}
	for _, q := range queries {
		var err error
		if out, err = appendWireFrames(out, q.Ref, q.Frames); err != nil {
			return nil, err
		}
	}
	return json.Marshal(out)
}

func appendWireFrames(out []wireFrame, ref string, frames []datasource.Frame) ([]wireFrame, error) {
	for _, f := range frames {
		wf := wireFrame{Ref: ref, Name: f.Name, Labels: f.Labels, Fields: make([]wireField, len(f.Fields))}
		for j, field := range f.Fields {
			values, entities, err := wireValues(field)
			if err != nil {
				return nil, err
			}
			wf.Fields[j] = wireField{Name: field.Name, Type: field.Type, Values: values, Entities: entities}
		}
		out = append(out, wf)
	}
	return out, nil
}

func wireValues(field datasource.Field) ([]any, *wireEntities, error) {
	values := make([]any, len(field.Values))
	var entities *wireEntities
	for i, v := range field.Values {
		if _, isTime := v.(time.Time); field.Type == datasource.FieldTime && v != nil && !isTime {
			return nil, nil, fmt.Errorf("time field %q holds a %T value", field.Name, v)
		}
		switch x := v.(type) {
		case time.Time:
			if field.Type != datasource.FieldTime {
				return nil, nil, fmt.Errorf("%s field %q holds a time value", field.Type, field.Name)
			}
			values[i] = x.UnixMilli()
		case float32:
			values[i], entities = wireNumber(i, float64(x), entities)
		case float64, datasource.NonFinite:
			n, _ := datasource.Float(x)
			values[i], entities = wireNumber(i, n, entities)
		case nil:
			values[i] = nil
		default:
			values[i] = v
		}
	}
	return values, entities, nil
}

func wireNumber(i int, v float64, entities *wireEntities) (any, *wireEntities) {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return nil, entities.add(i, v)
	}
	return v, entities
}

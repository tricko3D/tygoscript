//go:build !minimal && !tygo_no_json

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"tygo/internal/jsondata"
	"unicode/utf8"
)

const maxJSONDepth = jsondata.MaxDepth

func init() {
	const module = "std/json"
	provide(module, "quote(s:string):string", func(_ *task, _ []string, a []val) val {
		return stringValue(string(must(json.Marshal(a[0].ref.(string)))))
	})
	provide(module, "encodeJson<T>(value:T):Result<string,string>", func(m *task, ts []string, a []val) val {
		x, err := m.jsonValue(ts[0], a[0], 0, map[*array]bool{})
		if err != nil {
			return errorValue(err)
		}
		data, err := json.Marshal(x)
		return checked(stringValue(string(data)), err)
	}).validate = checkJSON
	provide(module, "decodeJson<T>(s:string):Result<T,string>", func(m *task, ts []string, a []val) val {
		data, err := parseJSON(a[0].ref.(string))
		if err != nil {
			return errorValue(err)
		}
		v, err := m.fromJSON(ts[0], data, 0)
		return checked(v, err)
	}).validate = func(m *program, types []string) error { return validateJSON(m, types, true) }
}
func checkJSON(m *program, types []string) error { return validateJSON(m, types, false) }
func validateJSON(m *program, types []string, decoding bool) error {
	seen := map[string]bool{}
	var visit func(string) error
	visit = func(t string) error {
		if strings.HasPrefix(t, "$") || seen[t] || t == "string" || t == "bool" || numeric(t) {
			return nil
		}
		seen[t] = true
		if is(t, "Option") || is(t, "Result") || is(t, "Union") || sequence(t) {
			for _, child := range typeArgs(t) {
				if err := visit(child); err != nil {
					return err
				}
			}
			return nil
		}
		r := m.records[t]
		if r.kind != "struct" {
			return fmt.Errorf("unsupported JSON type %s", t)
		}
		if _, custom := m.defs[t+".constructor"]; decoding && custom {
			return fmt.Errorf("JSON cannot bypass the constructor of %s", t)
		}
		for _, f := range r.fields {
			if r.visibility[f.name].access != "public" {
				return fmt.Errorf("non-public field %s.%s", t, f.name)
			}
			if err := visit(f.t); err != nil {
				return err
			}
		}
		return nil
	}
	return visit(types[0])
}
func parseJSON(text string) (any, error) { return jsondata.Parse(text) }
func (m *program) jsonValue(t string, v val, depth int, seen map[*array]bool) (any, error) {
	if depth > maxJSONDepth {
		return nil, fmt.Errorf("JSON nesting exceeds %d", maxJSONDepth)
	}
	switch {
	case t == "string":
		if !utf8.ValidString(v.ref.(string)) {
			return nil, fmt.Errorf("invalid UTF-8")
		}
		return v.ref, nil
	case t == "bool":
		return v.bits != 0, nil
	case integer(t):
		if t[0] == 'u' {
			return v.bits, nil
		}
		return int64(v.bits), nil
	case t == "number":
		if n, ok := v.ref.(int64); ok {
			return n, nil
		}
		f := v.ref.(float64)
		if math.IsInf(f, 0) || math.IsNaN(f) {
			return nil, fmt.Errorf("nonfinite JSON number")
		}
		text := strconv.FormatFloat(f, 'g', -1, 64)
		if !strings.ContainsAny(text, ".eE") {
			text += ".0"
		}
		return json.Number(text), nil
	case t == "f32":
		return math.Float32frombits(uint32(v.bits)), nil
	case t == "f64":
		return math.Float64frombits(v.bits), nil
	case is(t, "Option"), is(t, "Union"), is(t, "Result"):
		x := unpack(t, v)
		if x.tag == "None" {
			return nil, nil
		}
		for _, arm := range alternatives(t) {
			if x.tag == arm.name {
				payload, err := m.jsonValue(arm.payload, x.v, depth+1, seen)
				if err != nil {
					return nil, err
				}
				if arm.name == "Some" && !is(arm.payload, "Option") {
					return payload, nil
				}
				return map[string]any{x.tag: payload}, nil
			}
		}
	case sequence(t):
		items := v.ref.(*array)
		if seen[items] {
			return nil, fmt.Errorf("cyclic JSON value")
		}
		seen[items] = true
		defer delete(seen, items)
		saved := items.snapshot()
		out := make([]any, saved.count)
		for i := range out {
			x, err := m.jsonValue(inner(t), saved.loadValue(uint64(i)), depth+1, seen)
			if err != nil {
				return nil, fmt.Errorf("[%d]: %w", i, err)
			}
			out[i] = x
		}
		return out, nil
	case m.records[t].kind == "struct":
		record := v.ref.(*obj)
		out := map[string]any{}
		for i, field := range m.records[t].fields {
			x, err := m.jsonValue(field.t, record.fields[i], depth+1, seen)
			if err != nil {
				return nil, fmt.Errorf("%s: %w", field.name, err)
			}
			out[field.name] = x
		}
		return out, nil
	}
	return nil, fmt.Errorf("unsupported JSON type %s", t)
}
func jsonNumeric(t string, raw json.Number) (val, error) {
	text := string(raw)
	if t == "number" {
		if i, err := raw.Int64(); err == nil {
			return val{ref: i}, nil
		}
		f, err := raw.Float64()
		return val{ref: f}, err
	}
	width, _ := strconv.Atoi(t[1:])
	if floating(t) {
		f, err := strconv.ParseFloat(text, width)
		return val{bits: floatBits(t, f)}, err
	}
	if t[0] == 'i' {
		i, err := strconv.ParseInt(text, 10, width)
		return val{bits: uint64(i)}, err
	}
	i, err := strconv.ParseUint(text, 10, width)
	return val{bits: i}, err
}
func (m *program) fromJSON(t string, raw any, depth int) (val, error) {
	if depth > maxJSONDepth {
		return val{}, fmt.Errorf("JSON nesting exceeds %d", maxJSONDepth)
	}
	switch {
	case t == "bool":
		if x, ok := raw.(bool); ok {
			return boolean(x), nil
		}
	case t == "string":
		if x, ok := raw.(string); ok {
			return stringValue(x), nil
		}
	case numeric(t):
		if x, ok := raw.(json.Number); ok {
			return jsonNumeric(t, x)
		}
	case is(t, "Option"):
		if raw == nil {
			return val{}, nil
		}
		if is(inner(t), "Option") {
			obj, _ := raw.(map[string]any)
			payload, ok := obj["Some"]
			if !ok || len(obj) != 1 {
				return val{}, fmt.Errorf("expected nested Some")
			}
			raw = payload
		}
		v, err := m.fromJSON(inner(t), raw, depth+1)
		if err != nil {
			return val{}, err
		}
		return some(v), nil
	case is(t, "Union"), is(t, "Result"):
		obj, _ := raw.(map[string]any)
		for _, alt := range alternatives(t) {
			if payload, ok := obj[alt.name]; ok && len(obj) == 1 {
				v, err := m.fromJSON(alt.payload, payload, depth+1)
				if err != nil {
					return val{}, err
				}
				return val{ref: variant{alt.name, v}}, nil
			}
		}
	case sequence(t):
		if list, ok := raw.([]any); ok {
			items := m.reserveArray(inner(t), uint64(len(list)))
			for i, x := range list {
				v, err := m.fromJSON(inner(t), x, depth+1)
				if err != nil {
					return val{}, fmt.Errorf("[%d]: %w", i, err)
				}
				items.storeValue(uint64(i), v)
			}
			return val{ref: items}, nil
		}
	case m.records[t].kind == "struct":
		if record, ok := raw.(map[string]any); ok {
			r := m.records[t]
			fields := make([]val, len(r.fields))
			for i, f := range r.fields {
				x, present := record[f.name]
				if !present && !is(f.t, "Option") {
					return val{}, fmt.Errorf("missing field %s", f.name)
				}
				v, err := m.fromJSON(f.t, x, depth+1)
				if err != nil {
					return val{}, fmt.Errorf("%s: %w", f.name, err)
				}
				fields[i] = v
				delete(record, f.name)
			}
			if len(record) > 0 {
				return val{}, fmt.Errorf("unknown JSON field")
			}
			return val{ref: &obj{kind: t, fields: fields, value: true}}, nil
		}
	}
	return val{}, fmt.Errorf("expected JSON value of type %s", t)
}

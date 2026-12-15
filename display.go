package main

import (
	"fmt"
	"strconv"
	"strings"
)

func (p *program) display(t string, v val) string {
	var text strings.Builder
	seen := map[any]bool{}
	var write func(string, val, int)
	write = func(t string, v val, depth int) {
		if depth > 64 {
			text.WriteString("…")
			return
		}
		switch {
		case integer(t) && t[0] == 'i':
			text.WriteString(strconv.FormatInt(int64(v.bits), 10))
		case integer(t):
			text.WriteString(strconv.FormatUint(v.bits, 10))
		case t == "bool":
			text.WriteString(strconv.FormatBool(v.bits != 0))
		case floating(t):
			width := 64
			if t == "f32" {
				width = 32
			}
			text.WriteString(strconv.FormatFloat(real(num(t, v)), 'g', -1, width))
		case t == "string":
			if depth == 0 {
				text.WriteString(v.ref.(string))
			} else {
				text.WriteString(strconv.Quote(v.ref.(string)))
			}
		case t == "number":
			fmt.Fprint(&text, v.ref)
		case is(t, "Option") || is(t, "Result") || is(t, "Union"):
			variant := unpack(t, v)
			text.WriteString(variant.tag)
			for _, arm := range alternatives(t) {
				if arm.name == variant.tag && arm.payload != "" {
					text.WriteByte('(')
					write(arm.payload, variant.v, depth+1)
					text.WriteByte(')')
				}
			}
		case sequence(t) || p.records[t].kind != "":
			if seen[v.ref] {
				text.WriteString("<cycle>")
				return
			}
			seen[v.ref] = true
			defer delete(seen, v.ref)
			if a, ok := v.ref.(*array); ok {
				a = a.snapshot()
				text.WriteByte('[')
				for i := range a.count {
					if i > 0 {
						text.WriteString(", ")
					}
					write(inner(t), a.loadValue(uint64(i)), depth+1)
				}
				text.WriteByte(']')
				return
			}
			x := v.ref.(*obj)
			text.WriteString(x.kind)
			text.WriteByte('{')
			first := true
			info := p.records[x.kind]
			for i, f := range info.fields {
				if info.visibility[f.name].access != "public" {
					continue
				}
				if !first {
					text.WriteString(", ")
				}
				first = false
				text.WriteString(f.name)
				text.WriteString(": ")
				write(f.t, x.get(i), depth+1)
			}
			text.WriteByte('}')
		default:
			text.WriteString("<" + t + ">")
		}
	}
	write(t, v, 0)
	return text.String()
}

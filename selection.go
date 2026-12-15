package main

import (
	"maps"
	"strings"
	"tygo/internal/syntax"
)

func (b *builder) selection(x syntax.Select, h string) int {
	var args []int
	var kinds strings.Builder
	types := make([]string, len(x.Arms))
	hasDefault := false
	for i, a := range x.Arms {
		if a.Op == "default" {
			if hasDefault {
				a.Fail("duplicate default")
			}
			hasDefault = true
			kinds.WriteByte('d')
			continue
		}
		if a.Op != "send" && a.Op != "recv" && a.Op != "receive" {
			a.Fail("expected send, recv or receive")
		}
		n := 1
		if a.Op == "send" {
			n = 2
		}
		if len(a.Args) != n {
			a.Fail("incorrect channel operation arity")
		}
		ch := b.expr(a.Args[0], "")
		t := b.types[ch]
		if !is(t, "Channel") {
			a.Fail("channel required")
		}
		args = append(args, ch)
		payload := inner(t)
		switch a.Op {
		case "send":
			if a.Binding != "" {
				a.Fail("send cannot bind a value")
			}
			v := b.argument(a.Args[1], payload, i+1 < len(x.Arms))
			v = b.fit(v, payload)
			args = append(args, v)
			kinds.WriteByte('s')
		case "recv":
			types[i] = payload
			kinds.WriteByte('r')
		case "receive":
			types[i] = "Option<" + payload + ">"
			kinds.WriteByte('o')
		}
	}
	if len(args) == 0 {
		b.bad("select requires communication")
	}
	choice := b.value("$choice", op{k: "choose", args: args, name: kinds.String()})
	result := -1
	var ends []int
	for i, a := range x.Arms {
		test := b.value("bool", op{k: "chosen", a: choice, imm: uint64(i)})
		j := b.emit(op{k: "jz", a: test})
		old := b.vars
		b.vars = maps.Clone(old)
		if a.Binding != "" {
			b.bind(a.Binding, b.value(types[i], op{k: "received", a: choice, imm: uint64(i)}))
		}
		ends = append(ends, b.armValue(a.Body, h, &result))
		h = b.types[result]
		b.vars = old
		b.ops[j].d = len(b.ops)
	}
	b.emit(op{k: "unreachable"})
	for _, i := range ends {
		b.ops[i].d = len(b.ops)
	}
	return result
}
func (e *execution) selectArms(kinds string, args []int, get func(int) val) delivery {
	var arms []transfer
	var indices []int
	fallback := -1
	for i, k := range kinds {
		if k == 'd' {
			fallback = i
			continue
		}
		t := transfer{ch: get(args[0]).ref.(*channel)}
		args = args[1:]
		if k == 's' {
			t.send = true
			t.value = get(args[0]).clone()
			args = args[1:]
		}
		arms = append(arms, t)
		indices = append(indices, i)
	}
	d := e.communicate(arms, fallback >= 0)
	if d.index < 0 {
		return delivery{index: fallback}
	}
	d.index = indices[d.index]
	switch kinds[d.index] {
	case 'o':
		d.value = d.optional()
	case 'r':
		d.value = d.mustReceive()
	}
	return d
}

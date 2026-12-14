package main

import (
	"fmt"
	"tygo/internal/syntax"
)

func (b *builder) builtin(n string, types []string, inputs []syntax.Expr, h string) int {
	g := ""
	if len(types) > 0 {
		if len(types) != 1 || n != "channel" && n != "array" && n != "typeName" && n != "sizeOf" {
			b.bad("unexpected type argument for " + n)
		}
		g = types[0]
	}
	if n == "typeName" || n == "sizeOf" {
		if g == "" || len(inputs) != 0 {
			b.bad(n + " requires a type argument and no value arguments")
		}
		if n == "typeName" {
			return b.value("string", op{k: "string", name: g})
		}
		return b.value("i64", op{k: "const", imm: uint64(b.layout(g).stride)})
	}
	if n == "Some" || n == "Ok" || n == "Err" || n == "Left" || n == "Right" {
		return b.injection(n, inputs, h)
	}
	var args []int
	for _, x := range inputs {
		hint := b.operandType(n, args)
		if n == "array" && len(args) == 1 {
			hint = g
		}
		if lib, ok := library[n]; ok {
			hint = lib.arg
		}
		v := b.expr(x, hint)
		if b.types[v] == "void" {
			b.bad("void argument")
		}
		args = append(args, v)
	}
	arity := func(want int) {
		if len(args) != want {
			b.bad(fmt.Sprintf("%s expects %d arguments", n, want))
		}
	}
	o := op{k: opcode(n), args: args}
	t := "void"
	a := ""
	if len(args) > 0 {
		o.a = args[0]
		a = b.types[o.a]
	}
	if len(args) > 1 {
		o.b = args[1]
	}
	switch {
	case integer(n) || floating(n) || n == "number":
		arity(1)
		if !integer(a) && !floating(a) && a != "number" {
			b.bad("expected numeric argument")
		}
		if integer(n) && !integer(a) {
			b.bad("integer conversion requires integer input")
		}
		t = n
		o.k = "convert"
	case n == "length":
		arity(1)
		if !is(a, "Array") {
			b.bad("expected Array")
		}
		t = "i64"
	case n == "channel" || n == "array":
		if n != "array" || len(args) != 2 {
			arity(1)
		}
		b.want(o.a, "i64")
		if g == "" {
			b.bad("type argument required")
		}
		t = "Channel<" + g + ">"
		if n == "array" {
			if len(args) == 2 {
				b.want(o.b, g)
			} else if !b.defaultable(g) {
				b.bad("array element " + g + " requires an initializer")
			}
			t = "Array<" + g + ">"
		}
	case n == "send" || n == "trySend" || n == "recv" || n == "receive" || n == "tryRecv" || n == "select" || n == "close":
		if !is(a, "Channel") {
			b.bad("channel required")
		}
		switch n {
		case "send", "trySend":
			arity(2)
			b.want(o.b, inner(a))
			if n == "trySend" {
				t = "bool"
			}
		case "select":
			if len(args) < 2 {
				b.bad("select requires at least two channels")
			}
			for _, slot := range args[1:] {
				b.want(slot, a)
			}
			t = inner(a)
		case "close":
			arity(1)
		case "recv":
			arity(1)
			t = inner(a)
		default:
			arity(1)
			t = "Option<" + inner(a) + ">"
		}
	case n == "at" || n == "put":
		if !is(a, "Array") {
			b.bad("array required")
		}
		if n == "put" {
			arity(3)
			b.want(args[2], inner(a))
		} else {
			arity(2)
			t = inner(a)
		}
		b.want(o.b, "i64")
	case n == "print":
		arity(1)
	case n == "assert":
		arity(1)
		b.want(o.a, "bool")
	case n == "gc":
		arity(0)
	case n == "mutex":
		arity(0)
		t = "Mutex"
	case n == "atomic":
		arity(0)
		t = "Atomic"
	case n == "lock" || n == "unlock":
		arity(1)
		b.want(o.a, "Mutex")
	case n == "load" || n == "add" || n == "store" || n == "swap" || n == "compareExchange":
		arity(map[string]int{"load": 1, "store": 2, "add": 2, "swap": 2, "compareExchange": 3}[n])
		b.want(o.a, "Atomic")
		for _, slot := range args[1:] {
			b.want(slot, "i64")
		}
		if n == "compareExchange" {
			t = "bool"
		} else if n != "store" {
			t = "i64"
		}
	case library[n].run != nil:
		arity(1)
		lib := library[n]
		b.want(o.a, lib.arg)
		t = lib.result
		o.k = "library"
		o.name = n
	default:
		b.bad("unknown function " + n)
	}
	return b.value(t, o)
}

func (b *builder) injection(n string, inputs []syntax.Expr, h string) int {
	if len(inputs) != 1 {
		b.bad(n + " expects one argument")
	}
	var want string
	switch n {
	case "Some":
		if is(h, "Option") {
			want = inner(h)
		}
	case "Ok", "Err":
		if !is(h, "Result") {
			b.bad("expected Result context")
		}
		yes, no := parts(h)
		want = yes
		if n == "Err" {
			want = no
		}
	case "Left", "Right":
		if !is(h, "Union") {
			b.bad("expected union context")
		}
		yes, no := parts(h)
		want = yes
		if n == "Right" {
			want = no
		}
	}
	v := b.expr(inputs[0], want)
	if b.types[v] == "void" {
		b.bad("void payload")
	}
	if want != "" {
		b.want(v, want)
	} else {
		h = "Option<" + b.types[v] + ">"
	}
	return b.value(h, op{k: opcode(n), a: v})
}

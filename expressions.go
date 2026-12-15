package main

import (
	"strconv"
	"strings"
	"tygo/internal/syntax"
)

func (b *builder) expr(node syntax.Expr, h string) int {
	prev := b.at
	b.at = node.At()
	defer func() { b.at = prev }()
	switch x := node.(type) {
	case syntax.Literal:
		switch x.Text {
		case "true":
			return b.value("bool", op{k: "const", imm: 1})
		case "false":
			return b.value("bool", op{k: "const"})
		case "None":
			h = unionHint(h, func(t string) bool { return is(t, "Option") })
			if !is(h, "Option") {
				b.bad("None needs optional context")
			}
			return b.value(h, op{k: "None"})
		}
		if x.Text[0] == '"' {
			return b.value("string", op{k: "string", name: must(strconv.Unquote(x.Text))})
		}
		return b.literal(x.Text, h)
	case syntax.Name:
		if i, ok := b.vars[x.Text]; ok {
			if x.Text == "this" {
				b.checkReceiverUse()
			}
			return i
		}
		key := b.resolveName(b.module, x.Text, x.At())
		if d, ok := b.defs[key]; ok && (d.body != nil || d.native || d.intrinsic) {
			return b.functionValue(key, d, h)
		}
		b.bad("unknown binding " + x.Text)
	case syntax.Unary:
		return b.unary(x, h)
	case syntax.Binary:
		return b.binary(x, h)
	case syntax.Member:
		v := b.receiver(x.Object, x.Field, false)
		if x.Optional {
			return b.chain(v, func(v int) int { return b.readMember(v, x.Field) })
		}
		return b.readMember(v, x.Field)
	case syntax.Index:
		obj := b.expr(x.Object, "")
		if x.Optional {
			return b.chain(obj, func(v int) int { return b.index(v, x.Key) })
		}
		return b.index(obj, x.Key)
	case syntax.Call:
		return b.call(x, h, false)
	case syntax.Lambda:
		return b.lambda(x.Fn, unionHint(h, func(t string) bool { return is(t, "Fn") }))
	case syntax.Match:
		return b.match(x, h)
	case syntax.Select:
		return b.selection(x, h)
	}
	b.bad("unsupported expression")
	return -1
}
func (b *builder) unary(x syntax.Unary, h string) int {
	if x.Op == "-" {
		h = unionHint(h, numeric)
		if v, ok := x.Value.(syntax.Literal); ok && isNumericLiteral(v.Text) && !floatLiteral(v.Text) && (h == "" || h == "number" || integer(h) && h[0] == 'i') {
			return b.literal("-"+v.Text, h)
		}
	}
	if x.Op == "!" {
		h = "bool"
	}
	if x.Op == "?" {
		h = ""
	}
	v := b.expr(x.Value, h)
	t := b.types[v]
	switch x.Op {
	case "!":
		b.want(v, "bool")
		z := b.value("bool", op{k: "const"})
		return b.value("bool", op{k: "==", a: v, b: z})
	case "-":
		if !numeric(t) {
			b.bad("numeric operand required")
		}
		return b.value(t, op{k: "negative", a: v})
	case "~":
		if !integer(t) {
			b.bad("integer operand required")
		}
		ones := b.value(t, op{k: "const", imm: ^uint64(0)})
		return b.value(t, op{k: "^", a: v, b: ones})
	case "?":
		if is(t, "Option") && is(b.result, "Option") {
			return b.value(inner(t), op{k: "try", a: v})
		}
		if is(t, "Result") && is(b.result, "Result") {
			u, e := parts(t)
			_, want := parts(b.result)
			if e == want {
				return b.value(u, op{k: "try", a: v})
			}
		}
		b.bad("incompatible propagation")
	}
	b.bad("invalid unary operator")
	return -1
}
func (b *builder) binary(x syntax.Binary, h string) int {
	k := x.Op
	if k == "??" && h != "" && h != "void" {
		h = "Option<" + h + ">"
	}
	a := b.expr(x.Left, h)
	t := b.types[a]
	switch k {
	case "&&", "||":
		b.want(a, "bool")
		d := b.slot("bool")
		b.move(d, a)
		j := b.emit(op{k: "jz", a: a})
		if k == "||" {
			j = b.emit(op{k: "jmp"})
			b.ops[j-1].d = len(b.ops)
		}
		b.move(d, b.expr(x.Right, "bool"))
		b.ops[j].d = len(b.ops)
		return d
	case "??":
		if !is(t, "Option") {
			b.bad("expected Option")
		}
		d := b.slot(inner(t))
		j := b.emit(op{k: "unwrap", a: a, d: d})
		b.move(d, b.expr(x.Right, inner(t)))
		b.ops[j].b = len(b.ops)
		return d
	}
	return b.combine(k, a, b.expr(x.Right, t))
}

func (b *builder) combine(k string, a, c int) int {
	t := b.types[a]
	b.want(c, t)
	comparison := k == "==" || k == "!=" || k == "<" || k == ">" || k == "<=" || k == ">="
	result := t
	if comparison {
		result = "bool"
	}
	switch {
	case floating(t) || t == "number":
		if k == "&" || k == "|" || k == "^" {
			b.bad("integer required")
		}
		k = "math" + k
	case t == "string" && (comparison || k == "+"):
		k = "str" + k
	case integer(t), t == "bool" && (k == "==" || k == "!="):
	default:
		b.bad("invalid operator " + k + " on " + t)
	}
	return b.value(result, op{k: opcode(k), a: a, b: c})
}
func (b *builder) chain(v int, access func(int) int) int {
	if !is(b.types[v], "Option") {
		b.bad("expected optional")
	}
	test := b.value("bool", op{k: "tag", a: v, name: "Some"})
	j := b.emit(op{k: "jz", a: test})
	payload := b.value(inner(b.types[v]), op{k: "payload", a: v, name: "Some"})
	value := access(payload)
	result := b.types[value]
	if result == "void" {
		b.ops[j].d = len(b.ops)
		return value
	}
	if !is(result, "Option") {
		result = "Option<" + result + ">"
		value = b.value(result, op{k: "Some", a: value})
	}
	out := b.slot(result)
	b.move(out, value)
	end := b.emit(op{k: "jmp"})
	b.ops[j].d = len(b.ops)
	b.emit(op{k: "None", d: out})
	b.ops[end].d = len(b.ops)
	return out
}
func (b *builder) operandType(n string, args []int) string {
	if len(args) == 0 {
		return ""
	}
	t := b.types[args[0]]
	if (n == "send" || n == "trySend") && len(args) == 1 && is(t, "Channel") {
		return inner(t)
	}
	if n == "put" && len(args) == 2 && sequence(t) {
		return inner(t)
	}
	return ""
}
func (b *builder) assignment(s syntax.Assign) {
	place := b.place(s.Target)
	var prior int
	if s.Op != "=" {
		prior = place.read()
	}
	x := b.expr(s.Value, place.typ)
	if s.Op != "=" {
		x = b.combine(strings.TrimSuffix(s.Op, "="), prior, x)
	}
	place.write(b.fit(x, place.typ))
}

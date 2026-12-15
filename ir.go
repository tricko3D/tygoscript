package main

import (
	"fmt"
	"slices"
	"strings"

	"tygo/internal/syntax"
)

type opcode string
type op struct {
	k        opcode
	d, a, b  int
	imm      uint64
	args     []int
	typeArgs []string
	name     string
}
type fn struct {
	argumentsOfType []string
	access          *memoryAccess
	context         *program
	loopBudget      uint32
	origins         []int
	scratch         []string
	inline          map[int]expansion
	direct          map[int]string
	verified        bool
	params          int
	result          string
	locations       []syntax.Pos
	name            string
	types           []string
	live            []slots
	references      []int
	reachable       []bool
	ops             []op
	machine         *machine
	family          string
}
type slots []uint64

func (s slots) add(v int)      { s[v/64] |= 1 << (v % 64) }
func (s slots) remove(v int)   { s[v/64] &^= 1 << (v % 64) }
func (s slots) has(v int) bool { return s[v/64]&(1<<(v%64)) != 0 }
func (s slots) join(other slots) {
	for i, x := range other {
		s[i] |= x
	}
}

func (o op) inputs() []int {
	switch o.k {
	case "view", "nop", "const", "number", "string", "jmp", "unreachable", "None", "mutex", "atomic", "gc":
		return nil
	case "return":
		if o.a < 0 {
			return nil
		}
		return []int{o.a}
	case "mov", "copy", "negative", "convert", "jz", "tag", "try", "payload", "unwrap", "get", "changed", "chosen", "received", "Some", "Left", "Right", "Ok", "Err":
		return []int{o.a}
	case "project", "set", "+", "-", "*", "/", "%", "^", "&", "|", "==", "!=", "<", ">", "<=", ">=",
		"math+", "math-", "math*", "math/", "math%", "math==", "math!=", "math<", "math>", "math<=", "math>=",
		"str+", "str==", "str!=", "str<", "str>", "str<=", "str>=":
		return []int{o.a, o.b}
	case "apply", "spawnClosure":
		return append([]int{o.a}, o.args...)
	default:
		return o.args
	}
}
func (o op) written() (int, int) {
	switch o.k {
	case "jmp", "jz", "nop", "set", "return", "unreachable":
		return 0, 0
	case "pack":
		return o.d, o.d + len(o.args)
	case "readRow":
		return o.d, o.d + int(o.imm)
	default:
		return o.d, o.d + 1
	}
}
func (o op) successors(pc int) []int {
	switch o.k {
	case "return", "unreachable":
		return nil
	case "jmp":
		return []int{o.d}
	case "jz":
		return []int{pc + 1, o.d}
	case "unwrap":
		return []int{o.b, pc + 1}
	default:
		return []int{pc + 1}
	}
}
func (f *fn) invalid(pc int, format string, args ...any) {
	message := fmt.Sprintf("invalid IR in %s at %d: %s", f.name, pc, fmt.Sprintf(format, args...))
	if pc >= 0 && pc < len(f.locations) {
		f.locations[pc].Fail(message)
	}
	panic(message)
}

func (f *fn) verify(p *program) {
	if f.params < 0 || f.params > len(f.types) || len(f.types) > 4096 || len(f.ops) == 0 {
		f.invalid(-1, "invalid frame")
	}
	f.verified = false
	choices := map[int][]string{}
	f.references = nil
	for i, t := range f.types {
		if t == "" || i < f.params && t == "void" {
			f.invalid(-1, "invalid type for slot %d", i)
		}
		if t != "number" && p.managed(t) {
			f.references = append(f.references, i)
		}
	}
	for i, o := range f.ops {
		for _, input := range o.inputs() {
			if input < 0 || input >= len(f.types) {
				f.invalid(i, "bad operand %d", input)
			}
		}
		low, high := o.written()
		if low < 0 || high < low || high > len(f.types) {
			f.invalid(i, "bad destination %d", low)
		}
		for _, target := range o.successors(i) {
			if target < 0 || target >= len(f.ops) {
				f.invalid(i, "branch outside function to %d", target)
			}
		}
		if o.k == "jz" && o.d <= i || o.k == "unwrap" && o.b <= i {
			f.invalid(i, "unpolled backedge")
		}
		f.checkOperation(p, i, o, choices)
	}
	f.analyzeFlow(false)
	f.verified = true
}

func (f *fn) checkOperation(p *program, pc int, o op, choices map[int][]string) {
	expect := func(ok bool) {
		if !ok {
			f.invalid(pc, "bad %s operands", o.k)
		}
	}
	typ := func(i int) string {
		if i < 0 || i >= len(f.types) {
			f.invalid(pc, "invalid slot %d", i)
		}
		return f.types[i]
	}
	out := ""
	if lo, hi := o.written(); lo != hi {
		out = typ(lo)
	}
	args := func(formal []field) {
		expect(len(o.args) == len(formal))
		for i, t := range formal {
			expect(p.assignable(typ(o.args[i]), t.t))
		}
	}
	arity := func(n int) {
		expect(len(o.args) == n)
		if n > 0 {
			expect(o.a == o.args[0])
		}
		if n > 1 {
			expect(o.b == o.args[1])
		}
	}
	a := func() string { return typ(o.a) }
	b := func() string { return typ(o.b) }
	expect(len(o.typeArgs) == 0 || o.k == "method" || o.k == "spawnMethod")
	switch o.k {
	case "nop", "jmp", "unreachable":
		return
	case "jz":
		expect(a() == "bool")
	case "return":
		if f.result == "void" {
			expect(o.a == -1)
		} else {
			expect(o.a >= 0 && p.assignable(a(), f.result))
		}
	case "const":
		expect(integer(out) || floating(out) || out == "bool" && o.imm <= 1)
	case "number":
		expect(out == "number" && (o.name == "" || o.name == "float"))
	case "string":
		expect(out == "string")
	case "mov", "copy":
		expect(p.assignable(a(), out) && p.managed(out) == (o.k == "copy"))
	case "negative":
		expect(a() == out && numeric(out))
	case "convert":
		expect(numeric(a()) && numeric(out) && (!integer(out) || integer(a())))
	case "tryInt":
		arity(1)
		expect(numeric(a()) && is(out, "Option") && integer(inner(out)))
	case "+", "-", "*", "/", "%", "^", "&", "|":
		expect(integer(out) && out == a() && a() == b())
	case "==", "!=", "<", ">", "<=", ">=":
		expect(out == "bool" && a() == b() && (integer(a()) || a() == "bool" && (o.k == "==" || o.k == "!=")))
	case "math+", "math-", "math*", "math/", "math%":
		expect(a() == b() && out == a() && (out == "number" || floating(out)))
	case "math==", "math!=", "math<", "math>", "math<=", "math>=":
		expect(out == "bool" && a() == b() && (a() == "number" || floating(a())))
	case "str+":
		expect(a() == "string" && b() == "string" && out == "string")
	case "str==", "str!=", "str<", "str>", "str<=", "str>=":
		expect(out == "bool" && a() == "string" && b() == "string")
	case "pack":
		for j, slot := range o.args {
			expect(!p.managed(typ(slot)) && typ(o.d+j) == typ(slot))
		}
	case "readRow", "writeRow":
		expect(len(o.args) >= 2 && o.args[0] == o.a && o.args[1] == o.b)
		expect(is(a(), "Array") && b() == "i64" && inner(a()) == o.name)
		record := p.records[o.name]
		n := len(record.fields)
		expect(record.kind == "struct" && n > 0 && n <= maxScalarFields && uint64(n) == o.imm)
		if o.k == "readRow" {
			arity(2)
			expect(o.d > o.a && o.d > o.b)
		} else {
			expect(len(o.args) == 2+n && out == "void")
		}
		for i, field := range record.fields {
			expect(!p.managed(field.t) && field.t != "void")
			if o.k == "readRow" {
				expect(typ(o.d+i) == field.t)
			} else {
				expect(typ(o.args[i+2]) == field.t)
			}
		}
	case "changed":
		expect(out == "bool" && p.valueReceiver(a()))
	case "view":
		expect(out == "$pattern")
	case "get", "set", "project":
		r := p.records[p.underlying(a())]
		expect(o.imm < uint64(len(r.fields)))
		field := r.fields[o.imm]
		if o.k == "project" {
			expect(field.name == projectionField(o.name) && b() == "$pattern" && out == field.t)
			return
		}
		expect(field.name == o.name)
		if o.k == "get" {
			expect(out == field.t)
		} else {
			expect(p.assignable(b(), field.t))
		}
	case "record":
		r := p.records[out]
		expect(r.kind == "class" || r.kind == "struct")
		if d, ok := p.defs[out+".constructor"]; ok {
			args(d.params[1:])
		} else {
			args(r.fields)
		}
	case "method", "spawnMethod":
		expect(len(o.args) > 0 && o.args[0] == o.a)
		d, ok := p.defs[p.method(a(), o.name)]
		expect(ok && len(d.generics) == len(o.typeArgs))
		sub := p.bindTypes(d, o.typeArgs, d.at, false)
		expect(substitute(d.ret, sub, d.at) == out && len(o.args) == len(d.params))
		for i, formal := range d.params {
			expect(p.assignable(typ(o.args[i]), substitute(formal.t, sub, d.at)))
		}
		if o.k == "spawnMethod" {
			expect(out == "void")
		}
	case "call", "spawn", "closure":
		target := p.funcs[o.name]
		expect(target != nil && target.params >= len(o.args))
		for i, input := range o.args {
			expect(p.assignable(typ(input), target.types[i]))
		}
		if o.k == "closure" {
			signature := slices.Clone(target.types[len(o.args):target.params])
			expect(out == typeKey("Fn", append(signature, target.result)))
		} else {
			expect(target.params == len(o.args) && out == target.result)
			if o.k == "spawn" {
				expect(out == "void")
			}
		}
	case "native":
		d, ok := p.defs[o.name]
		expect(ok && d.native && out == d.ret)
		args(d.params)
	case "apply", "spawnClosure":
		expect(is(a(), "Fn"))
		sig := typeArgs(a())
		expect(len(sig) == len(o.args)+1 && out == sig[len(sig)-1])
		for i, x := range o.args {
			expect(p.assignable(typ(x), sig[i]))
		}
		if o.k == "spawnClosure" {
			expect(out == "void")
		}
	case "choose":
		expect(out == "$choice" && choices[o.d] == nil && len(o.args) > 0)
		kinds := make([]string, len(o.name))
		choices[o.d] = kinds
		pos := 0
		fallback := false
		for i, k := range o.name {
			if k == 'd' {
				expect(!fallback)
				fallback = true
				continue
			}
			expect(pos < len(o.args))
			t := typ(o.args[pos])
			pos++
			expect(is(t, "Channel"))
			if k == 's' {
				expect(pos < len(o.args) && p.assignable(typ(o.args[pos]), inner(t)))
				pos++
			} else {
				expect(k == 'r' || k == 'o')
				kinds[i] = inner(t)
				if k == 'o' {
					kinds[i] = "Option<" + kinds[i] + ">"
				}
			}
		}
		expect(pos == len(o.args))
	case "chosen":
		expect(a() == "$choice" && out == "bool" && o.imm < uint64(len(choices[o.a])))
	case "received":
		expect(a() == "$choice" && o.imm < uint64(len(choices[o.a])) && choices[o.a][o.imm] == out)
	case "tag", "payload":
		found := false
		for _, arm := range alternatives(a()) {
			if o.k == "tag" && arm.name == o.name && out == "bool" || o.k == "payload" && arm.payload == out && o.name == arm.name {
				found = true
			}
		}
		expect(found)
	case "Left", "Right", "Some", "None", "Ok", "Err":
		found := false
		for _, arm := range alternatives(out) {
			if arm.name == string(o.k) && (arm.payload == "" || p.assignable(a(), arm.payload)) {
				found = true
			}
		}
		expect(found)
	case "try", "unwrap":
		if is(a(), "Option") {
			expect(out == inner(a()) && (o.k == "unwrap" || is(f.result, "Option")))
		} else {
			expect(o.k == "try" && is(a(), "Result") && is(f.result, "Result"))
			value, err := parts(a())
			_, required := parts(f.result)
			expect(value == out && err == required)
		}
	case "library":
		target := p.funcs[o.name]
		expect(target != nil && library[target.family] != nil && target.params == len(o.args) && target.result == out)
		for i, slot := range o.args {
			expect(p.assignable(typ(slot), target.types[i]))
		}
	case "mutex", "atomic", "gc":
		arity(0)
		expect(out == map[opcode]string{"mutex": "Mutex", "atomic": "Atomic", "gc": "void"}[o.k])
	case "assert":
		arity(1)
		expect(a() == "bool" && out == "void")
	case "print":
		arity(1)
		expect(out == "void" && a() != "void")
	case "lock", "unlock":
		arity(1)
		expect(a() == "Mutex" && out == "void")
	case "load", "store", "swap", "compareExchange", "add":
		arity(map[opcode]int{"load": 1, "store": 2, "swap": 2, "add": 2, "compareExchange": 3}[o.k])
		expect(a() == "Atomic")
		for _, slot := range o.args[1:] {
			expect(typ(slot) == "i64")
		}
		expect(out == map[opcode]string{"load": "i64", "store": "void", "swap": "i64", "add": "i64", "compareExchange": "bool"}[o.k])
	case "len":
		arity(1)
		expect(a() == "string" && out == "i64")
	case "length":
		arity(1)
		expect(sequence(a()) && out == "i64")
	case "channel", "array":
		if o.k == "array" && len(o.args) == 2 {
			arity(2)
			expect(is(out, "Array") && p.assignable(b(), inner(out)))
		} else {
			arity(1)
		}
		expect(a() == "i64" && (o.k == "channel" && is(out, "Channel") || o.k == "array" && is(out, "Array")))
	case "send", "trySend":
		arity(2)
		expect(is(a(), "Channel") && p.assignable(b(), inner(a())) && (o.k == "send" && out == "void" || o.k == "trySend" && out == "bool"))
	case "close", "receive", "tryRecv", "recv":
		arity(1)
		expect(is(a(), "Channel"))
		switch o.k {
		case "close":
			expect(out == "void")
		case "recv":
			expect(out == inner(a()))
		default:
			expect(out == "Option<"+inner(a())+">")
		}
	case "select":
		expect(len(o.args) >= 2)
		for _, slot := range o.args {
			expect(typ(slot) == "Channel<"+out+">")
		}
	case "at", "put":
		if o.k == "at" {
			arity(2)
			expect(sequence(a()) && inner(a()) == out)
		} else {
			arity(3)
			expect(sequence(a()) && p.assignable(typ(o.args[2]), inner(a())) && out == "void")
		}
		expect(b() == "i64")
	default:
		f.invalid(pc, "unknown opcode %q", o.k)
	}
}

func (f *fn) analyzeFlow(discardPure bool) {
	n := len(f.ops)
	f.reachable = make([]bool, n)
	pending := []int{0}
	for len(pending) > 0 {
		i := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if f.reachable[i] {
			continue
		}
		f.reachable[i] = true
		pending = append(pending, f.ops[i].successors(i)...)
	}
	size := (len(f.types) + 63) / 64
	storage := make(slots, n*size)
	f.live = make([]slots, n)
	for i := range f.live {
		f.live[i] = storage[i*size : (i+1)*size]
	}
	current := make(slots, size)
	for changed := true; changed; {
		changed = false
		for pc := n - 1; pc >= 0; pc-- {
			if !f.reachable[pc] {
				continue
			}
			o := f.ops[pc]
			clear(current)
			next := o.successors(pc)
			if len(next) > 0 {
				copy(current, f.live[next[0]])
			}
			low, high := o.written()
			for v := low; v < high; v++ {
				current.remove(v)
			}
			if len(next) > 1 {
				current.join(f.live[next[1]])
			}
			if !discardPure || !f.pure(o) || f.live[pc+1].has(o.d) {
				for _, slot := range o.inputs() {
					current.add(slot)
				}
			}
			if !slices.Equal(current, f.live[pc]) {
				copy(f.live[pc], current)
				changed = true
			}
		}
	}
	for i := f.params; i < len(f.types); i++ {
		if f.live[0].has(i) {
			f.invalid(0, "slot %d can be read before initialization", i)
		}
	}
}

func (f *fn) formatIR() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "function %s / %d -> %s\n", f.name, f.params, f.result)
	for i, t := range f.types {
		fmt.Fprintf(&sb, "  %%%d %s\n", i, t)
	}
	for pc, o := range f.ops {
		if !f.reachable[pc] {
			continue
		}
		fmt.Fprintf(&sb, "  %04d ", pc)
		lo, hi := o.written()
		for i := lo; i < hi; i++ {
			fmt.Fprintf(&sb, "%%%d ", i)
		}
		if lo < hi {
			sb.WriteString("= ")
		}
		sb.WriteString(string(o.k))
		for _, i := range o.inputs() {
			fmt.Fprintf(&sb, " %%%d", i)
		}
		if o.name != "" {
			fmt.Fprintf(&sb, " %q", typeKey(o.name, o.typeArgs))
		}
		if o.imm != 0 || o.k == "const" {
			fmt.Fprintf(&sb, " #%d", o.imm)
		}
		if o.k == "jmp" || o.k == "jz" || o.k == "unwrap" {
			fmt.Fprintf(&sb, " -> %v", o.successors(pc))
		}
		sb.WriteByte('\n')
	}
	return sb.String()
}

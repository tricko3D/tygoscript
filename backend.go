package main

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	arm "tygo/internal/arm64"
)

type lowering struct {
	arm.Assembler
	f         *fn
	optimized bool
	regs      []arm.Register
	constants map[int]uint64
	labels    []arm.Label
	targets   []bool
	resume    []bool
}

func (f *fn) generate(tier int) artifact {
	if !f.verified {
		panic("unverified function " + f.name)
	}
	if tier == 1 {
		f = f.optimize()
	}
	n := len(f.ops)
	e := lowering{f: f, optimized: tier == 1, labels: make([]arm.Label, n), targets: make([]bool, n), resume: make([]bool, n), regs: make([]arm.Register, len(f.types)), constants: map[int]uint64{}}
	for i, o := range f.ops {
		if !f.reachable[i] {
			continue
		}
		switch o.k {
		case "jmp", "jz":
			e.targets[o.d] = true
			if o.d <= i {
				e.resume[o.d] = true
			}
		case "unwrap":
			e.targets[o.b] = true
			e.resume[o.b] = true
		}
	}
	if e.optimized {
		e.allocate()
	}
	e.prologue(0)
	for pc := 0; pc < n; pc++ {
		if !f.reachable[pc] {
			continue
		}
		e.Bind(&e.labels[pc])
		if e.lower(pc, f.ops[pc]) {
			pc++
		}
	}
	entries := map[int]int{0: 0}
	for pc := 1; pc < n; pc++ {
		if e.resume[pc] {
			entries[f.origin(pc)] = e.Offset()
			e.prologue(pc)
			e.Jump(&e.labels[pc])
		}
	}
	return artifact{code: e.Bytes(), entries: entries}
}

func (e *lowering) allocate() {
	f := e.f
	ranks := make([]int, len(f.types))
	writes := make([]int, len(f.types))
	depth := make([]int, len(f.ops)+1)
	for pc, o := range f.ops {
		if f.reachable[pc] && o.k == "jmp" && o.d <= pc {
			depth[o.d]++
			depth[pc+1]--
		}
	}
	loops := 0
	for pc, o := range f.ops {
		loops += depth[pc]
		if !f.reachable[pc] {
			continue
		}
		weight := 1 << min(loops*3, 15)
		for _, i := range o.inputs() {
			ranks[i] += weight
		}
		lo, hi := o.written()
		for i := lo; i < hi; i++ {
			ranks[i] += weight
			writes[i]++
		}
	}
	slots := make([]int, 0, len(f.types))
	for i, t := range f.types {
		if ranks[i] > 0 && (numeric(t) || t == "bool") {
			slots = append(slots, i)
		}
	}
	slices.SortStableFunc(slots, func(a, b int) int { return cmp.Compare(ranks[b], ranks[a]) })
	regs := []arm.Register{3, 4, 5, 6, 7, 9, 10, 11, 12, 13, 14, 15}
	for i, slot := range slots[:min(len(regs), len(slots))] {
		e.regs[slot] = regs[i]
	}
	for pc, o := range f.ops {
		if f.reachable[pc] && o.k == "const" && o.d >= f.params && writes[o.d] == 1 && e.regs[o.d] != 0 {
			e.constants[o.d] = o.imm
		}
	}
}
func (e *lowering) prologue(pc int) {
	e.Move(arm.Counter, arm.LHS)
	for i, r := range e.regs {
		if r == 0 {
			continue
		}
		if x, ok := e.constants[i]; ok {
			e.Constant(r, x)
			e.narrow(r, r, e.f.types[i])
		} else if e.f.live[pc].has(i) {
			e.Load(r, i)
		}
	}
}
func (e *lowering) suspend(pc int) {
	for i, r := range e.regs {
		if r != 0 && e.f.live[pc].has(i) {
			e.Store(r, i)
		}
	}
	e.Constant(arm.Frame, uint64(e.f.origin(pc)))
	e.PackCounter()
	e.Return()
}
func (e *lowering) runtime(pc int) {
	e.suspend(pc)
	if pc+1 < len(e.f.ops) {
		e.resume[pc+1] = true
	}
}
func (e *lowering) read(slot int, tmp arm.Register) arm.Register {
	if r := e.regs[slot]; r != 0 {
		return r
	}
	e.Load(tmp, slot)
	return tmp
}
func (e *lowering) dest(slot int) arm.Register {
	if r := e.regs[slot]; r != 0 {
		return r
	}
	return arm.Scratch
}
func (e *lowering) narrow(d, x arm.Register, t string) {
	if integer(t) {
		w, _ := strconv.Atoi(t[1:])
		e.Extend(d, x, w, t[0] == 'i')
	} else {
		e.Move(d, x)
	}
}
func (e *lowering) write(slot int, x arm.Register) {
	d := e.dest(slot)
	e.narrow(d, x, e.f.types[slot])
	if e.regs[slot] == 0 {
		e.Store(d, slot)
	}
}

var intOps = map[opcode]arm.IntegerOp{"+": arm.Add, "-": arm.Sub, "*": arm.Mul, "&": arm.And, "|": arm.Or, "^": arm.Xor}
var signedConditions = map[opcode]arm.Condition{"==": arm.Equal, "!=": arm.NotEqual, "<": arm.Less, ">": arm.Greater, "<=": arm.LessEqual, ">=": arm.GreaterEqual}
var unsignedConditions = map[opcode]arm.Condition{"==": arm.Equal, "!=": arm.NotEqual, "<": arm.Below, ">": arm.Above, "<=": arm.BelowEqual, ">=": arm.Carry}
var floatConditions = map[opcode]arm.Condition{"math==": arm.Equal, "math!=": arm.NotEqual, "math<": arm.Minus, "math>": arm.Greater, "math<=": arm.BelowEqual, "math>=": arm.GreaterEqual}
var floatOps = map[opcode]arm.FloatOp{"math+": arm.FAdd, "math-": arm.FSub, "math*": arm.FMul, "math/": arm.FDiv}

func precision(t string) arm.Precision {
	if t == "f32" {
		return arm.Single
	}
	return arm.Double
}

func (e *lowering) foldMove(pc int, o op) (op, bool) {
	if !e.optimized || pc+2 >= len(e.f.ops) || e.targets[pc+1] {
		return o, false
	}
	next := e.f.ops[pc+1]
	if next.k != "mov" || next.a != o.d || e.f.live[pc+2].has(o.d) {
		return o, false
	}
	_, integerOp := intOps[o.k]
	_, fp := floatOps[o.k]
	if integerOp || fp && floating(e.f.types[o.d]) || o.k == "negative" && e.f.types[o.a] != "number" {
		o.d = next.d
		return o, true
	}
	return o, false
}
func (e *lowering) compare(pc int, o op, c arm.Condition) bool {
	if e.optimized && pc+2 < len(e.f.ops) && !e.targets[pc+1] {
		j := e.f.ops[pc+1]
		if j.k == "jz" && j.a == o.d && !e.f.live[pc+2].has(o.d) && !e.f.live[j.d].has(o.d) {
			var yes arm.Label
			e.When(c, &yes)
			e.Jump(&e.labels[j.d])
			e.Bind(&yes)
			return true
		}
	}
	d := e.dest(o.d)
	e.Flag(d, c)
	e.write(o.d, d)
	return false
}

func (e *lowering) lower(pc int, source op) bool {
	o, folded := e.foldMove(pc, source)
	f := e.f
	switch o.k {
	case "nop":
		return false
	case "jmp":
		if o.d <= pc {
			var proceed arm.Label
			e.Tick()
			e.When(arm.NotEqual, &proceed)
			e.suspend(pc)
			e.Bind(&proceed)
		}
		e.Jump(&e.labels[o.d])
	case "jz":
		var yes arm.Label
		e.WhenNonzero(e.read(o.a, arm.LHS), &yes)
		e.Jump(&e.labels[o.d])
		e.Bind(&yes)
	case "const":
		if _, ok := e.constants[o.d]; !ok {
			r := e.dest(o.d)
			e.Constant(r, o.imm)
			e.write(o.d, r)
		}
	case "mov":
		e.write(o.d, e.read(o.a, arm.LHS))
	case "pack":
		for j, slot := range o.args {
			e.write(o.d+j, e.read(slot, arm.LHS))
		}
	case "return", "unreachable":
		e.suspend(pc)
	case "negative":
		if f.types[o.a] == "number" {
			e.runtime(pc)
			break
		}
		d, x := e.dest(o.d), e.read(o.a, arm.LHS)
		if integer(f.types[o.a]) {
			e.Int(arm.Sub, d, arm.Zero, x)
		} else {
			e.FloatNegate(precision(f.types[o.a]), d, x)
		}
		e.write(o.d, d)
	case "convert":
		in, out := f.types[o.a], f.types[o.d]
		if in == "number" || out == "number" {
			e.runtime(pc)
			break
		}
		x := e.read(o.a, arm.LHS)
		if integer(out) || in == out {
			e.write(o.d, x)
			break
		}
		if integer(in) {
			e.IntToFloat(precision(out), 0, x, in[0] == 'i')
		} else {
			e.FloatInput(precision(in), 0, x)
			e.FloatConvert(precision(out))
		}
		e.FloatResult(precision(out), arm.Scratch)
		e.write(o.d, arm.Scratch)
	case "/", "%":
		x, y := e.read(o.a, arm.LHS), e.read(o.b, arm.RHS)
		var valid arm.Label
		e.WhenNonzero(y, &valid)
		e.runtime(pc)
		e.Bind(&valid)
		k := arm.SignedDivide
		if f.types[o.a][0] == 'u' {
			k = arm.UnsignedDivide
		}
		e.Int(k, arm.Scratch, x, y)
		if o.k == "%" {
			e.Remainder(arm.Scratch, x, arm.Scratch, y)
		}
		e.write(o.d, arm.Scratch)
	default:
		if k, ok := intOps[o.k]; ok {
			x, y, d := e.read(o.a, arm.LHS), e.read(o.b, arm.RHS), e.dest(o.d)
			e.Int(k, d, x, y)
			e.write(o.d, d)
		} else if c, ok := signedConditions[o.k]; ok {
			e.Compare(e.read(o.a, arm.LHS), e.read(o.b, arm.RHS))
			if f.types[o.a][0] == 'u' {
				c = unsignedConditions[o.k]
			}
			return e.compare(pc, o, c)
		} else if strings.HasPrefix(string(o.k), "math") && o.k != "math%" && floating(f.types[o.a]) {
			w := precision(f.types[o.a])
			e.FloatInput(w, 0, e.read(o.a, arm.LHS))
			e.FloatInput(w, 1, e.read(o.b, arm.RHS))
			if c, ok := floatConditions[o.k]; ok {
				e.FloatCompare(w)
				return e.compare(pc, o, c)
			}
			e.Float(w, floatOps[o.k])
			e.FloatResult(w, arm.Scratch)
			e.write(o.d, arm.Scratch)
		} else if !e.optimized || len(f.types) > 2048 || !e.adaptive(pc, o) {
			e.runtime(pc)
		}
	}
	return folded
}

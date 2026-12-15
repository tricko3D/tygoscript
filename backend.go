package main

import (
	"cmp"
	"slices"
	"strconv"
	"strings"
	isa "tygo/internal/machine"
)

type lowering struct {
	isa.Assembler
	f         *fn
	optimized bool
	regs      []isa.Register
	constants map[int]uint64
	labels    []isa.Label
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
	e := lowering{f: f, optimized: tier == 1, labels: make([]isa.Label, n), targets: make([]bool, n), resume: make([]bool, n), regs: make([]isa.Register, len(f.types)), constants: map[int]uint64{}}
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

func (f *fn) loopDepth() []int {
	depth := make([]int, len(f.ops)+1)
	for pc, o := range f.ops {
		if f.reachable[pc] && o.k == "jmp" && o.d <= pc {
			depth[o.d]++
			depth[pc+1]--
		}
	}
	for pc := 1; pc < len(f.ops); pc++ {
		depth[pc] += depth[pc-1]
	}
	return depth
}
func (e *lowering) allocate() {
	f := e.f
	ranks := make([]int, len(f.types))
	writes := make([]int, len(f.types))
	depth := f.loopDepth()
	for pc, o := range f.ops {
		if !f.reachable[pc] {
			continue
		}
		weight := 1 << min(depth[pc]*3, 15)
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
	regs := isa.Registers()
	if f.access != nil {
		regs = regs[:len(regs)-2]
	}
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
	e.Begin()
	e.Move(isa.Counter, isa.LHS)
	if e.optimized && e.f.access != nil {
		e.Move(bufferData, 2)
		e.Move(bufferLength, 3)
	}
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
	e.Constant(isa.Frame, uint64(e.f.origin(pc)))
	e.PackCounter()
	e.Return()
}
func (e *lowering) runtime(pc int) {
	e.suspend(pc)
	if pc+1 < len(e.f.ops) {
		e.resume[pc+1] = true
	}
}
func (e *lowering) read(slot int, tmp isa.Register) isa.Register {
	if r := e.regs[slot]; r != 0 {
		return r
	}
	e.Load(tmp, slot)
	return tmp
}
func (e *lowering) dest(slot int) isa.Register {
	if r := e.regs[slot]; r != 0 {
		return r
	}
	return isa.Scratch
}
func (e *lowering) narrow(d, x isa.Register, t string) {
	if integer(t) {
		w, _ := strconv.Atoi(t[1:])
		e.Extend(d, x, w, t[0] == 'i')
	} else {
		e.Move(d, x)
	}
}
func (e *lowering) write(slot int, x isa.Register) {
	d := e.dest(slot)
	e.narrow(d, x, e.f.types[slot])
	if e.regs[slot] == 0 {
		e.Store(d, slot)
	}
}

var intOps = map[opcode]isa.IntegerOp{"+": isa.Add, "-": isa.Sub, "*": isa.Mul, "&": isa.And, "|": isa.Or, "^": isa.Xor}
var signedConditions = map[opcode]isa.Condition{"==": isa.Equal, "!=": isa.NotEqual, "<": isa.Less, ">": isa.Greater, "<=": isa.LessEqual, ">=": isa.GreaterEqual}
var unsignedConditions = map[opcode]isa.Condition{"==": isa.Equal, "!=": isa.NotEqual, "<": isa.Below, ">": isa.Above, "<=": isa.BelowEqual, ">=": isa.Carry}
var floatConditions = map[opcode]isa.Condition{"math==": isa.FEqual, "math!=": isa.FNotEqual, "math<": isa.FLess, "math>": isa.FGreater, "math<=": isa.FLessEqual, "math>=": isa.FGreaterEqual}
var floatOps = map[opcode]isa.FloatOp{"math+": isa.FAdd, "math-": isa.FSub, "math*": isa.FMul, "math/": isa.FDiv}

func precision(t string) isa.Precision {
	if t == "f32" {
		return isa.Single
	}
	return isa.Double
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
func (e *lowering) compare(pc int, o op, c isa.Condition) bool {
	if e.optimized && pc+2 < len(e.f.ops) && !e.targets[pc+1] {
		j := e.f.ops[pc+1]
		if j.k == "jz" && j.a == o.d && !e.f.live[pc+2].has(o.d) && !e.f.live[j.d].has(o.d) {
			var yes isa.Label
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
	case "at", "put", "length", "readRow", "writeRow", "get", "set":
		if !e.optimized || !e.memoryOp(pc, o) {
			e.runtime(pc)
		}
	case "jmp":
		if o.d <= pc {
			var proceed isa.Label
			e.Tick()
			e.When(isa.NotEqual, &proceed)
			e.suspend(pc)
			e.Bind(&proceed)
		}
		e.Jump(&e.labels[o.d])
	case "jz":
		var yes isa.Label
		e.WhenNonzero(e.read(o.a, isa.LHS), &yes)
		e.Jump(&e.labels[o.d])
		e.Bind(&yes)
	case "const":
		if _, ok := e.constants[o.d]; !ok {
			r := e.dest(o.d)
			e.Constant(r, o.imm)
			e.write(o.d, r)
		}
	case "mov":
		e.write(o.d, e.read(o.a, isa.LHS))
	case "pack":
		for j, slot := range o.args {
			e.write(o.d+j, e.read(slot, isa.LHS))
		}
	case "return", "unreachable":
		e.suspend(pc)
	case "negative":
		if f.types[o.a] == "number" {
			e.runtime(pc)
			break
		}
		d, x := e.dest(o.d), e.read(o.a, isa.LHS)
		if integer(f.types[o.a]) {
			e.Int(isa.Sub, d, isa.Zero, x)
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
		x := e.read(o.a, isa.LHS)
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
		e.FloatResult(precision(out), isa.Scratch)
		e.write(o.d, isa.Scratch)
	case "/", "%":
		x, y := e.read(o.a, isa.LHS), e.read(o.b, isa.RHS)
		var valid isa.Label
		e.WhenNonzero(y, &valid)
		e.runtime(pc)
		e.Bind(&valid)
		e.Divide(f.types[o.a][0] == 'i', x, y, o.k == "%")
		if o.k == "%" {
			e.write(o.d, isa.Extra)
		} else {
			e.write(o.d, isa.Scratch)
		}
	default:
		if k, ok := intOps[o.k]; ok {
			x, y, d := e.read(o.a, isa.LHS), e.read(o.b, isa.RHS), e.dest(o.d)
			e.Int(k, d, x, y)
			e.write(o.d, d)
		} else if c, ok := signedConditions[o.k]; ok {
			e.Compare(e.read(o.a, isa.LHS), e.read(o.b, isa.RHS))
			if f.types[o.a][0] == 'u' {
				c = unsignedConditions[o.k]
			}
			return e.compare(pc, o, c)
		} else if strings.HasPrefix(string(o.k), "math") && o.k != "math%" && floating(f.types[o.a]) {
			w := precision(f.types[o.a])
			e.FloatInput(w, 0, e.read(o.a, isa.LHS))
			e.FloatInput(w, 1, e.read(o.b, isa.RHS))
			if c, ok := floatConditions[o.k]; ok {
				e.FloatCompare(w)
				return e.compare(pc, o, c)
			}
			e.Float(w, floatOps[o.k])
			e.FloatResult(w, isa.Scratch)
			e.write(o.d, isa.Scratch)
		} else if !e.optimized || !e.adaptive(pc, o) {
			e.runtime(pc)
		}
	}
	return folded
}

package main

import (
	"fmt"
	"math"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
)

type val struct {
	bits uint64
	ref  any
}
type obj struct {
	mu      sync.RWMutex
	kind    string
	fields  []val
	value   bool
	changed bool
}
type variant struct {
	tag string
	v   val
}

func (v val) clone() val {
	switch x := v.ref.(type) {
	case *obj:
		if x.value {
			v.ref = &obj{kind: x.kind, fields: clone(x.fields), value: true}
		}
	case variant:
		x.v = x.v.clone()
		v.ref = x
	}
	return v
}
func clone(a []val) []val {
	r := make([]val, len(a))
	for i, v := range a {
		r[i] = v.clone()
	}
	return r
}
func boolean(x bool) val {
	if x {
		return val{bits: 1}
	}
	return val{}
}
func (m *task) run(n string, args []val) val {
	f := m.funcs[n]
	if f == nil {
		panic("missing function " + n)
	}
	location := 0
	m.depth++
	defer m.leave(f, &location)
	if m.depth > maxCallDepth {
		panic("call depth exceeded")
	}
	image := f.compile(false)
	width := f.frameSize()
	var local [64]uint64
	var handles [32]any
	v := local[:]
	refs := handles[:]
	if width > 32 {
		v = make([]uint64, width*2)
		refs = make([]any, width)
	}

	get := func(i int) val {
		if i < len(f.types) && f.types[i] == "number" {
			if v[width+i] == 0 {
				return val{ref: int64(v[i])}
			}
			return val{ref: math.Float64frombits(v[i])}
		}
		return val{v[i], refs[i]}
	}
	put := func(i int, x val) {
		if f.types[i] == "number" {
			if z, ok := x.ref.(int64); ok {
				v[i] = uint64(z)
				v[width+i] = 0
			} else {
				v[i] = math.Float64bits(x.ref.(float64))
				v[width+i] = 1
			}
			return
		}
		v[i] = x.bits
		refs[i] = x.ref
	}
	for i, x := range args {
		put(i, x)
	}
	pc := 0
	ticks := uint32(pollInterval)
	if image.tier == 0 && f.machine.policy == automatic {
		ticks = f.loopBudget
	}
	for {
		m.poll()
		off, ok := image.entries[pc]
		if !ok {
			panic("invalid continuation")
		}
		var plan *memoryAccess
		if image.tier == 1 {
			plan = f.access
			if plan != nil && refs[plan.slot] == nil && f.live[pc].has(plan.slot) {
				panic("missing native memory receiver")
			}
		}
		pc, ticks = step(image.base, off, v, ticks, plan, refs)
		location = pc
		for _, slot := range f.references {
			if !f.live[pc].has(slot) {
				refs[slot] = nil
			}
		}
		o := f.ops[pc]
		pc++
		if o.k == "jmp" {
			pc = o.d
			ticks = pollInterval
			if image.tier == 0 && f.machine.policy == automatic {
				image = f.compile(true)
			}
			runtime.Gosched()
			continue
		}
		if o.k == "return" {
			if o.a < 0 {
				return val{}
			}
			return get(o.a).clone()
		}
		a := get(o.a)
		var b val
		if o.k != "unwrap" {
			b = get(o.b)
		}
		var r val
		t := f.types[o.d]
		switch o.k {
		case "convert":
			r = convert(f.types[o.a], t, a)
		case "tryInt":
			r = checkedInteger(f.types[o.a], inner(t), a)
		case "copy":
			r = a.clone()
		case "negative":
			r = negate(t, a)
		case "string":
			r.ref = o.name
		case "number":
			if o.name == "float" {
				r.ref = math.Float64frombits(o.imm)
			} else {
				r.ref = int64(o.imm)
			}
		case "Some":
			r = some(a.clone())
		case "None":
			r = val{}
		case "Left", "Right", "Ok", "Err":
			r.ref = variant{string(o.k), a.clone()}
		case "tag":
			r = boolean(unpack(f.types[o.a], a).tag == o.name)
		case "payload", "try", "unwrap":
			x := unpack(f.types[o.a], a)
			if o.k == "payload" && o.name != x.tag {
				panic("invalid variant projection")
			}
			if o.k != "payload" && (x.tag == "None" || x.tag == "Err") {
				if o.k == "try" {
					return a
				}
				continue
			}
			r = x.v.clone()
			if o.k == "unwrap" {
				pc = o.b
			}
		case "choose":
			r.ref = m.selectArms(o.name, o.args, get)
		case "chosen":
			r = boolean(a.ref.(delivery).index == int(o.imm))
		case "received":
			d := a.ref.(delivery)
			if d.index != int(o.imm) {
				panic("invalid selected arm")
			}
			r = d.value
		case "unreachable":
			panic("invalid match state")
		case "library", "apply", "spawnClosure", "method", "spawnMethod", "closure", "call", "spawn", "record", "native":
			xs := make([]val, len(o.args))
			for i, j := range o.args {
				if i == 0 && o.k == "method" && !strings.HasPrefix(o.name, "get#") {
					xs[i] = get(j)
				} else {
					xs[i] = get(j).clone()
				}
			}
			for _, slot := range o.args {
				if !f.live[pc].has(slot) {
					refs[slot] = nil
				}
			}
			if (o.k == "apply" || o.k == "spawnClosure") && !f.live[pc].has(o.a) {
				refs[o.a] = nil
			}
			switch o.k {
			case "closure":
				r.ref = closure{o.name, xs}
			case "record":
				if _, constructor := m.defs[t+".constructor"]; !constructor {
					r.ref = &obj{kind: t, fields: xs, value: true}
				} else {
					r = m.construct(t, xs)
				}
			case "library":
				target := m.funcs[o.name]
				r = library[target.family].run(m, target.argumentsOfType, xs)
			case "native":
				r = m.native[o.name].call(xs)
			default:
				key := o.name
				if o.k == "apply" || o.k == "spawnClosure" {
					c := a.ref.(closure)
					key = c.name
					xs = append(clone(c.env), xs...)
				}
				if o.k == "method" || o.k == "spawnMethod" {
					key = ""
					if image.tier == 1 {
						key = f.direct[location]
					}
					if key == "" {
						key = typeKey(m.method(a.ref.(*obj).kind, o.name), o.typeArgs)
					}
				}
				if o.k == "spawn" || o.k == "spawnMethod" || o.k == "spawnClosure" {
					m.launch(key, xs)
				} else {
					r = m.run(key, xs)
				}
			}
		case "changed":
			x := a.ref.(*obj)
			r = boolean(x.value && x.changed)
		case "set":
			x := a.ref.(*obj)
			x.set(m.member(x, o), b)
			continue
		case "view":
			r.ref = map[string]val{}
		case "project":
			cache := b.ref.(map[string]val)
			var ok bool
			if r, ok = cache[o.name]; !ok {
				x := a.ref.(*obj)
				field := o
				field.name = projectionField(o.name)
				r = x.get(m.member(x, field))
				cache[o.name] = r
			}
		case "get":
			x := a.ref.(*obj)
			r = x.get(m.member(x, o))
		case "assert":
			if a.bits == 0 {
				panic("assertion failed in " + n)
			}
		case "print":
			fmt.Println(m.display(f.types[o.a], a))
		case "channel":
			r.ref = newChannel(a.bits)
		case "close":
			m.closeChannel(a.ref.(*channel))
		case "send", "trySend":
			d := m.communicate([]transfer{{ch: a.ref.(*channel), send: true, value: b.clone()}}, o.k == "trySend")
			if o.k == "trySend" {
				r = boolean(d.index >= 0)
			}
		case "recv", "receive", "tryRecv":
			d := m.communicate([]transfer{{ch: a.ref.(*channel)}}, o.k == "tryRecv")
			if o.k == "recv" {
				r = d.mustReceive()
			} else {
				r = d.optional()
			}
		case "select":
			arms := make([]transfer, len(o.args))
			for i, slot := range o.args {
				arms[i].ch = get(slot).ref.(*channel)
			}
			r = m.communicate(arms, false).mustReceive()
		case "gc":
			runtime.GC()
		case "mutex":
			r.ref = newChannel(1)
		case "lock":
			m.communicate([]transfer{{ch: a.ref.(*channel), send: true}}, false)
		case "unlock":
			if m.communicate([]transfer{{ch: a.ref.(*channel)}}, true).index < 0 {
				panic("unlock of unlocked mutex")
			}
		case "atomic":
			r.ref = new(atomic.Int64)
		case "add":
			r.bits = uint64(a.ref.(*atomic.Int64).Add(int64(b.bits)))
		case "load":
			r.bits = uint64(a.ref.(*atomic.Int64).Load())
		case "store":
			a.ref.(*atomic.Int64).Store(int64(b.bits))
		case "swap":
			r.bits = uint64(a.ref.(*atomic.Int64).Swap(int64(b.bits)))
		case "compareExchange":
			r = boolean(a.ref.(*atomic.Int64).CompareAndSwap(int64(b.bits), int64(v[o.args[2]])))
		case "array":
			var initial *val
			if len(o.args) == 2 {
				initial = &b
			}
			r.ref = m.allocateArray(inner(t), a.bits, initial)
		case "length":
			r.bits = uint64(a.ref.(*array).length())
		case "put":
			a.ref.(*array).store(b.bits, get(o.args[2]))
		case "at":
			r = a.ref.(*array).load(b.bits)
		case "readRow":
			a.ref.(*array).readRow(b.bits, v[o.d:o.d+int(o.imm)])
			continue
		case "writeRow":
			a.ref.(*array).writeRow(b.bits, v, o.args[2:])
		case "len":
			r = intValue(len(a.ref.(string)))
		case "/", "%":
			if b.bits == 0 {
				panic("division by zero")
			}
			if t[0] == 'u' {
				if o.k == "/" {
					r.bits = a.bits / b.bits
				} else {
					r.bits = a.bits % b.bits
				}
			} else if o.k == "/" {
				r.bits = uint64(int64(a.bits) / int64(b.bits))
			} else {
				r.bits = uint64(int64(a.bits) % int64(b.bits))
			}
			bits, _ := strconv.Atoi(t[1:])
			shift := 64 - bits
			if t[0] == 'i' {
				r.bits = uint64(int64(r.bits<<shift) >> shift)
			} else {
				r.bits = r.bits << shift >> shift
			}
		default:
			if strings.HasPrefix(string(o.k), "math") {
				r = arithmetic(f.types[o.a], string(o.k[4:]), a, b)
			} else if o.k == "str+" {
				r.ref = a.ref.(string) + b.ref.(string)
			} else if strings.HasPrefix(string(o.k), "str") {
				r = compare(string(o.k[3:]), strings.Compare(a.ref.(string), b.ref.(string)))
			} else {
				panic(o.k)
			}
		}
		put(o.d, r)
	}
}
func (m *program) execute(n string) val {
	d, ok := m.defs[n]
	if !ok || len(d.params) != 0 || m.funcs[n] == nil {
		panic("expected parameterless function " + n)
	}
	return m.run(n, nil)
}
func (m *task) construct(t string, args []val) val {
	x := val{ref: &obj{kind: t, fields: make([]val, len(m.records[t].fields)), value: m.records[t].kind == "struct"}}
	m.run(t+".constructor", append([]val{x}, args...))
	return x
}

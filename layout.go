package main

import (
	"encoding/binary"
	"math"
	"slices"
	"strconv"
	"sync"
)

type column struct {
	offset int
	value  layout
}
type layout struct {
	typ               string
	stride, alignment int
	columns           []column
	native, exposed   bool
	nodes, depth      int
}
type array struct {
	mu     sync.RWMutex
	format layout
	count  int
	data   []byte
	values []val
}

func align(n, a int) int { return (n + a - 1) & -a }
func (p *program) layout(t string) layout {
	l, ok := p.packedLayout(t, map[string]bool{})
	if !ok {
		panic("type " + t + " has no fixed value layout")
	}
	return l
}
func (p *program) packedLayout(t string, active map[string]bool) (layout, bool) {
	if saved, ok := p.layouts.Load(t); ok {
		l := saved.(layout)
		return l, l.stride != 0
	}
	l, fixed := p.computeLayout(t, active)
	p.layouts.Store(t, l)
	return l, fixed
}
func (p *program) computeLayout(t string, active map[string]bool) (layout, bool) {
	l := layout{typ: t, alignment: 1, native: true, exposed: true, nodes: 1, depth: 1}
	switch {
	case t == "bool":
		l.stride = 1
	case t == "number":
		l.native, l.exposed = false, false
		l.stride = 16
		l.alignment = 8
	case integer(t) || floating(t):
		width, _ := strconv.Atoi(t[1:])
		l.stride = width / 8
		l.alignment = l.stride
	case p.records[t].kind == "struct" || is(t, "Option"):
		if active[t] {
			return layout{}, false
		}
		active[t] = true
		defer delete(active, t)
		fields := p.records[t].fields
		_, custom := p.defs[t+".constructor"]
		l.native = len(fields) > 0
		l.exposed = l.native && !custom
		if is(t, "Option") {
			fields = []field{{"payload", inner(t)}}
			l.stride = 1
		}
		for _, f := range fields {
			child, ok := p.packedLayout(f.t, active)
			if !ok {
				return layout{}, false
			}
			l.nodes = min(maxABINodes+1, l.nodes+child.nodes)
			l.depth = max(l.depth, child.depth+1)
			l.native = l.native && child.native
			l.exposed = l.exposed && child.exposed && p.records[t].visibility[f.name].access == "public"
			l.alignment = max(l.alignment, child.alignment)
			offset := align(l.stride, child.alignment)
			if offset < 0 || child.stride > math.MaxInt-offset {
				p.records[t].at.Fail("record size overflow")
			}
			l.columns = append(l.columns, column{offset, child})
			l.stride = offset + child.stride
		}
		l.stride = align(max(1, l.stride), l.alignment)
		if l.stride < 0 {
			p.records[t].at.Fail("record size overflow")
		}
	default:
		return layout{}, false
	}
	return l, true
}
func (l layout) store(row []byte, x val) {
	switch {
	case l.typ == "number":
		if i, ok := x.ref.(int64); ok {
			binary.LittleEndian.PutUint64(row, uint64(i))
			row[8] = 0
		} else {
			binary.LittleEndian.PutUint64(row, math.Float64bits(x.ref.(float64)))
			row[8] = 1
		}
	case is(l.typ, "Option"):
		opt := unpack(l.typ, x)
		if opt.tag == "None" {
			clear(row[:l.stride])
			return
		}
		row[0] = 1
		c := l.columns[0]
		c.value.store(row[c.offset:], opt.v)
	case l.typ == "bool" || integer(l.typ) || floating(l.typ):
		switch l.stride {
		case 1:
			row[0] = byte(x.bits)
		case 2:
			binary.LittleEndian.PutUint16(row, uint16(x.bits))
		case 4:
			binary.LittleEndian.PutUint32(row, uint32(x.bits))
		case 8:
			binary.LittleEndian.PutUint64(row, x.bits)
		}
	default:
		fields := x.ref.(*obj).fields
		for i, c := range l.columns {
			c.value.store(row[c.offset:], fields[i])
		}
	}
}
func (l layout) load(row []byte) val {
	switch {
	case l.typ == "number":
		bits := binary.LittleEndian.Uint64(row)
		if row[8] == 0 {
			return val{ref: int64(bits)}
		}
		return val{ref: math.Float64frombits(bits)}
	case is(l.typ, "Option"):
		if row[0] == 0 {
			return val{}
		}
		c := l.columns[0]
		return some(c.value.load(row[c.offset:]))
	case l.typ == "bool" || integer(l.typ) || floating(l.typ):
		var v uint64
		switch l.stride {
		case 1:
			v = uint64(row[0])
		case 2:
			v = uint64(binary.LittleEndian.Uint16(row))
		case 4:
			v = uint64(binary.LittleEndian.Uint32(row))
		case 8:
			v = binary.LittleEndian.Uint64(row)
		}
		if l.typ[0] == 'i' {
			s := 64 - 8*l.stride
			v = uint64(int64(v<<s) >> s)
		}
		if l.typ == "bool" && v > 1 {
			panic("invalid boolean bit pattern")
		}
		return val{bits: v}
	default:
		fields := make([]val, len(l.columns))
		for i, c := range l.columns {
			fields[i] = c.value.load(row[c.offset:])
		}
		return val{ref: &obj{kind: l.typ, fields: fields, value: true}}
	}
}
func (p *program) defaultable(t string) bool { return p.zeroAllowed(t, map[string]bool{}) }
func (p *program) zeroAllowed(t string, seen map[string]bool) bool {
	if seen[t] || numeric(t) || t == "bool" || t == "string" || is(t, "Option") {
		return true
	}
	if _, ctor := p.defs[t+".constructor"]; p.records[t].kind != "struct" || ctor {
		return false
	}
	seen[t] = true
	for _, f := range p.records[t].fields {
		if !p.zeroAllowed(f.t, seen) {
			return false
		}
	}
	return true
}
func (p *program) zero(t string) val {
	switch t {
	case "string":
		return val{ref: ""}
	case "number":
		return val{ref: int64(0)}
	}
	if r := p.records[t]; r.kind == "struct" {
		fields := make([]val, len(r.fields))
		for i, f := range r.fields {
			fields[i] = p.zero(f.t)
		}
		return val{ref: &obj{kind: t, fields: fields, value: true}}
	}
	return val{}
}
func (p *program) reserveArray(t string, n uint64) *array {
	if int(n) < 0 {
		panic("negative array length")
	}
	a := &array{count: int(n)}
	l, packed := p.packedLayout(t, map[string]bool{})
	if packed {
		if n > uint64(math.MaxInt/l.stride) {
			panic("invalid array length")
		}
		a.format = l
		a.data = make([]byte, int(n)*l.stride)
	} else {
		a.values = make([]val, int(n))
	}
	return a
}
func (p *program) allocateArray(t string, n uint64, initial *val) *array {
	a := p.reserveArray(t, n)
	if a.format.stride == 0 && initial == nil && n != 0 {
		if !p.defaultable(t) {
			panic("array requires initializer")
		}
		v := p.zero(t)
		initial = &v
	}
	if initial != nil {
		for i := range n {
			a.storeValue(i, *initial)
		}
	}
	return a
}
func (a *array) store(i uint64, x val) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.storeValue(i, x)
}
func (a *array) storeValue(i uint64, x val) {
	if i >= uint64(a.count) {
		panic("array index out of bounds")
	}
	if a.format.stride == 0 {
		a.values[i] = x.clone()
		return
	}
	a.format.store(a.data[int(i)*a.format.stride:], x)
}
func (a *array) load(i uint64) val {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.loadValue(i)
}
func (a *array) row(i uint64, columns int) []byte {
	if i >= uint64(a.count) {
		panic("array index out of bounds")
	}
	if a.format.stride == 0 || len(a.format.columns) != columns {
		panic("array layout mismatch")
	}
	start := int(i) * a.format.stride
	return a.data[start : start+a.format.stride]
}
func (a *array) readRow(i uint64, dst []uint64) {
	a.mu.RLock()
	defer a.mu.RUnlock()
	row := a.row(i, len(dst))
	for j, field := range a.format.columns {
		dst[j] = field.value.load(row[field.offset:]).bits
	}
}
func (a *array) writeRow(i uint64, words []uint64, slots []int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	row := a.row(i, len(slots))
	for j, field := range a.format.columns {
		field.value.store(row[field.offset:], val{bits: words[slots[j]]})
	}
}
func (a *array) loadValue(i uint64) val {
	if i >= uint64(a.count) {
		panic("array index out of bounds")
	}
	if a.format.stride == 0 {
		return a.values[i].clone()
	}
	return a.format.load(a.data[int(i)*a.format.stride:])
}

func (a *array) length() int {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.count
}

func (p *program) stringsArray(values []string) val {
	a := p.allocateArray("string", uint64(len(values)), nil)
	for i, s := range values {
		a.values[i] = stringValue(s)
	}
	return val{ref: a}
}
func (a *array) strings() []string {
	a.mu.RLock()
	defer a.mu.RUnlock()
	out := make([]string, len(a.values))
	for i, x := range a.values {
		out[i] = x.ref.(string)
	}
	return out
}
func (a *array) snapshot() *array {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return &array{format: a.format, count: a.count, data: slices.Clone(a.data), values: clone(a.values)}
}

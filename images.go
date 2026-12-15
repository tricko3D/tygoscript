package main

import (
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"sync"
	"sync/atomic"
	isa "tygo/internal/machine"
	"unsafe"
)

const (
	compilerVersion      = "0.2.0"
	cacheSchema          = "darwin-leaf-v18"
	hotThreshold         = 8
	serviceLoopThreshold = 256
	pollInterval         = 65535
)

type policy uint8

const (
	automatic policy = iota
	baseline
	optimized
)

type artifact struct {
	code    []byte
	entries map[int]int
}
type executable struct {
	artifact
	base   unsafe.Pointer
	tier   int
	cached bool
}
type machine struct {
	mu     sync.Mutex
	key    [32]byte
	cache  *codeCache
	policy policy
	calls  atomic.Uint32
	prior  uint32
	images [2]atomic.Pointer[executable]
}

func compilerIdentity() string {
	id := compilerVersion + "/rows=" + os.Getenv("TYGO_PACKED_ROWS") + "/loop=" + os.Getenv("TYGO_HOT_LOOP") + "/" + cacheSchema + "/" + runtime.Version() + "/" + runtime.GOOS + "/" + runtime.GOARCH + fmt.Sprintf("/%s/%x", isa.Features, imageIdentity())
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, setting := range info.Settings {
			switch setting.Key {
			case "GOARM64", "GOAMD64", "GOEXPERIMENT", "-tags", "-race", "-asan", "-msan", "vcs.revision", "vcs.modified":
				id += "/" + setting.Key + "=" + setting.Value
			}
		}
	}
	return id
}

func (p *program) shape(t string) string {
	if p.records[t].kind == "class" || t == "string" || t == "Atomic" || t == "Mutex" || sequence(t) || is(t, "Map") || is(t, "Channel") || is(t, "Fn") {
		return "@ref"
	}
	return t
}
func (p *program) machineKey(f *fn) [32]byte {
	data := make([]byte, 0, len(f.ops)*32)
	add := func(i int) { data = binary.LittleEndian.AppendUint32(data, uint32(i)) }
	text := func(s string) { add(len(s)); data = append(data, s...) }
	text(f.family)
	if a := f.access; a != nil {
		add(a.slot + 1)
		add(a.width)
		add(int(boolean(a.write).bits))
		add(int(a.fields))
		add(int(a.mutable))
	} else {
		add(0)
	}
	add(f.params)
	text(p.shape(f.result))
	add(len(f.types))
	for _, t := range f.types {
		text(p.shape(t))
	}
	add(len(f.scratch))
	for _, t := range f.scratch {
		text(t)
	}
	add(len(f.ops))
	for pc, o := range f.ops {
		text(f.direct[pc])
		if site, ok := f.inline[pc]; ok {
			text(site.callee.name)
			add(site.first)
		} else {
			text("")
		}
		text(string(o.k))
		add(o.d)
		add(o.a)
		add(o.b)
		data = binary.LittleEndian.AppendUint64(data, o.imm)
		text(o.name)
		add(len(o.typeArgs))
		for _, t := range o.typeArgs {
			text(t)
		}
		add(len(o.args))
		for _, slot := range o.args {
			add(slot)
		}
	}
	return sha256.Sum256(data)
}

func (p *program) link() {
	var mode policy
	switch os.Getenv("TYGO_TIER") {
	case "", "auto":
		mode = automatic
	case "0":
		mode = baseline
	case "1":
		mode = optimized
	default:
		panic("TYGO_TIER must be auto, 0 or 1")
	}
	c := &codeCache{machines: map[[32]byte]*machine{}, trace: os.Getenv("TYGO_TRACE") != ""}
	var hotLoop uint32
	if limit := os.Getenv("TYGO_HOT_LOOP"); limit != "" {
		value, err := strconv.ParseUint(limit, 10, 16)
		if err != nil || value == 0 {
			panic("TYGO_HOT_LOOP must be an integer from 1 to 65535")
		}
		hotLoop = uint32(value)
	}
	root := os.Getenv("TYGO_CACHE")
	if root == "" {
		if dir, err := os.UserCacheDir(); err == nil {
			root = filepath.Join(dir, "tygo")
		}
	}
	if root != "" && root != "off" && imageIdentity() != ([16]byte{}) {
		identity := sha256.Sum256(append(p.sourceHash.Sum(nil), compilerIdentity()...))
		c.path = filepath.Join(root, fmt.Sprintf("%x.tgc", identity))
	}
	p.images = c
	for _, f := range p.funcs {
		if !f.verified {
			panic("unverified function " + f.name)
		}
		p.plan(f)
		f.loopBudget = hotLoop
		if f.loopBudget == 0 {
			f.loopBudget = f.promotionBudget()
		}
		key := p.machineKey(f)
		m := c.machines[key]
		if m == nil {
			m = &machine{key: key, cache: c, policy: mode}
			c.machines[key] = m
		}
		f.machine = m
	}
}

func (f *fn) compile(backedge bool) *executable {
	if !f.verified || f.machine == nil {
		panic("unlinked function " + f.name)
	}
	m := f.machine
	if m.policy != baseline {
		if img := m.images[1].Load(); img != nil {
			return img
		}
	} else if img := m.images[0].Load(); img != nil {
		return img
	}
	c := m.cache
	c.once.Do(c.load)
	tier := 0
	if m.policy == optimized {
		tier = 1
	}
	if m.policy == automatic {
		if backedge {
			m.calls.Store(hotThreshold)
		}
		if m.calls.Add(1)+m.prior >= hotThreshold {
			tier = 1
		}
	}
	if img := m.images[tier].Load(); img != nil {
		return img
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if img := m.images[tier].Load(); img != nil {
		return img
	}
	record := c.saved[m.key].tiers[tier]
	hit := record.supports(len(f.ops))
	if !hit {
		record = f.generate(tier)
	}
	img := &executable{record, c.arena.install(record.code), tier, hit}
	m.images[tier].Store(img)
	if c.trace {
		fmt.Fprintf(os.Stderr, "%s tier=%d bytes=%d cache=%v key=%x sha256=%x\n", f.name, tier, len(record.code), hit, m.key, sha256.Sum256(record.code))
	}
	return img
}
func (a artifact) supports(count int) bool {
	if len(a.code) == 0 {
		return false
	}
	for pc := range a.entries {
		if pc >= count {
			return false
		}
	}
	return true
}

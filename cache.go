package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"syscall"
	isa "tygo/internal/machine"
)

const bundleHeader = isa.BundleHeader

type storedFunction struct {
	score uint32
	tiers [2]artifact
}
type bundle map[[32]byte]storedFunction
type codeCache struct {
	arena    codeArena
	once     sync.Once
	machines map[[32]byte]*machine
	saved    bundle
	path     string
	trace    bool
}

func (c *codeCache) load() {
	if c.path == "" {
		return
	}
	c.saved = readBundle(c.path)
	for key, r := range c.saved {
		if m := c.machines[key]; m != nil {
			m.prior = r.score
		}
	}
}

func (c *codeCache) close() {
	defer func() {
		for _, m := range c.machines {
			for i := range m.images {
				m.images[i].Store(nil)
			}
		}
		c.arena.close()
	}()
	if c.path == "" {
		return
	}
	dirty := false
	for _, m := range c.machines {
		if m.calls.Load() != 0 && m.prior < hotThreshold {
			dirty = true
			break
		}
		for i := range m.images {
			if img := m.images[i].Load(); img != nil && !img.cached {
				dirty = true
				break
			}
		}
	}
	if !dirty {
		return
	}
	dir := filepath.Dir(c.path)
	if os.MkdirAll(dir, 0700) != nil {
		return
	}
	lock, err := os.OpenFile(filepath.Join(dir, "write.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return
	}
	defer lock.Close()
	if syscall.Flock(int(lock.Fd()), syscall.LOCK_EX) != nil {
		return
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	current := readBundle(c.path)
	if current == nil {
		current = bundle{}
	}
	for key, m := range c.machines {
		if m.images[0].Load() == nil && m.images[1].Load() == nil {
			continue
		}
		r := current[key]
		r.score = min(hotThreshold, max(m.prior, r.score)+min(hotThreshold, m.calls.Load()))
		for tier := range m.images {
			if img := m.images[tier].Load(); img != nil {
				r.tiers[tier] = img.artifact
			}
		}
		current[key] = r
	}
	_ = atomicWrite(c.path, encodeBundle(current, c.path), 0600)
}

func atomicWrite(path string, b []byte, mode os.FileMode) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tygo-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err = tmp.Chmod(mode); err == nil {
		_, err = tmp.Write(b)
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}
func checksum(path string, b []byte) [32]byte {
	h := sha256.New()
	h.Write([]byte(filepath.Base(path)))
	h.Write(b)
	var sum [32]byte
	h.Sum(sum[:0])
	return sum
}
func encodeBundle(records bundle, path string) []byte {
	data := make([]byte, 32)
	data = append(data, bundleHeader...)
	write := func(v int) { data = binary.LittleEndian.AppendUint32(data, uint32(v)) }
	write(len(records))
	keys := slices.Collect(maps.Keys(records))
	slices.SortFunc(keys, func(a, b [32]byte) int { return bytes.Compare(a[:], b[:]) })
	for _, key := range keys {
		r := records[key]
		data = append(data, key[:]...)
		write(int(r.score))
		for _, a := range r.tiers {
			write(len(a.code))
			write(len(a.entries))
			for _, pc := range slices.Sorted(maps.Keys(a.entries)) {
				write(pc)
				write(a.entries[pc])
			}
			data = append(data, a.code...)
		}
	}
	digest := checksum(path, data[32:])
	copy(data, digest[:])
	return data
}
func readBundle(path string) bundle {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return decodeBundle(b, path)
}
func decodeBundle(b []byte, path string) bundle {
	if len(b) < 44 || string(b[32:40]) != bundleHeader {
		return nil
	}
	digest := checksum(path, b[32:])
	if !bytes.Equal(b[:32], digest[:]) {
		return nil
	}
	b = b[40:]
	read := func() int { v := binary.LittleEndian.Uint32(b); b = b[4:]; return int(v) }
	n := read()
	if n > len(b)/52 {
		return nil
	}
	records := make(bundle, n)
	for range n {
		if len(b) < 36 {
			return nil
		}
		key := [32]byte(b[:32])
		b = b[32:]
		if _, ok := records[key]; ok {
			return nil
		}
		r := storedFunction{score: uint32(read())}
		if r.score > hotThreshold {
			return nil
		}
		for i := range r.tiers {
			if len(b) < 8 {
				return nil
			}
			size, count := read(), read()
			if count*8+size > len(b) || size%isa.Alignment != 0 {
				return nil
			}
			if size == 0 && count == 0 {
				continue
			}
			entries := make(map[int]int, count)
			for range count {
				pc, offset := read(), read()
				if _, dup := entries[pc]; dup || offset%isa.Alignment != 0 || offset >= size {
					return nil
				}
				entries[pc] = offset
			}
			if first, ok := entries[0]; !ok || first != 0 {
				return nil
			}
			r.tiers[i] = artifact{b[:size:size], entries}
			b = b[size:]
		}
		records[key] = r
	}
	if len(b) != 0 {
		return nil
	}
	return records
}

package main

import (
	"bytes"
	"debug/macho"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"unsafe"
)

func TestCompilerImageIdentity(t *testing.T) {
	exe := must(os.Executable())
	m := must(macho.Open(exe))
	defer m.Close()
	id := imageIdentity()
	if id == ([16]byte{}) || !strings.Contains(compilerIdentity(), fmt.Sprintf("%x", id)) {
		t.Fatal("missing image identity")
	}
	for _, load := range m.Loads {
		raw := load.Raw()
		if m.ByteOrder.Uint32(raw) == 0x1b {
			if len(raw) != 24 || !bytes.Equal(raw[8:], id[:]) {
				t.Fatal("wrong Mach-O identity")
			}
			return
		}
	}
	t.Fatal("no LC_UUID")
}

func TestArenaPublication(t *testing.T) {
	isolate(t)
	const count = 256
	var src strings.Builder
	for i := range count {
		fmt.Fprintf(&src, "function unit%d(x:i64):i64{return x*%d+1;}\n", i, i)
	}
	for _, warm := range []bool{false, true} {
		m := compileSource(t, src.String())
		var group sync.WaitGroup
		for i := range count {
			group.Add(1)
			go func() {
				defer group.Done()
				name := fmt.Sprintf("unit%d", i)
				for x := range 15 {
					if got := m.run(name, []val{intValue(x)}).bits; got != uint64(i*x+1) {
						t.Error("wrong calculation", name, got)
					}
				}
			}()
		}
		group.Wait()
		arena := &m.images.arena
		mapped, total, countImages := 0, 0, 0
		for _, r := range arena.regions {
			mapped += r.size
		}
		for _, f := range m.funcs {
			for i := range f.machine.images {
				image := f.machine.images[i].Load()
				if warm && i == 0 && image == nil {
					continue
				}
				if image == nil || image.cached != warm || !bytes.Equal(unsafe.Slice((*byte)(image.base), len(image.code)), image.code) {
					t.Fatal("invalid mapped image", f.name, i)
				}
				total += len(image.code)
				countImages++
			}
		}
		if mapped < total || mapped >= countImages*os.Getpagesize()/8 {
			t.Fatalf("wasted code space %d %d", mapped, total)
		}
		t.Logf("warm=%v images=%d codeBytes=%d regions=%d mappedBytes=%d perImagePagesBytes=%d", warm, countImages, total, len(arena.regions), mapped, countImages*os.Getpagesize())
		m.close()
		if len(arena.regions) != 0 {
			t.Fatal("arena survived close")
		}
	}
}

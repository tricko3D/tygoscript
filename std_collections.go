//go:build !minimal && !tygo_no_collections

package main

import (
	"cmp"
	"maps"
	"slices"
	"sync"
)

type dictionary struct {
	mu      sync.RWMutex
	entries map[val]val
}

func (a *array) push(v val) int {
	a.mu.Lock()
	defer a.mu.Unlock()
	if stride := a.format.stride; stride == 0 {
		a.values = append(a.values, v.clone())
	} else {
		a.data = append(a.data, make([]byte, stride)...)
		a.format.store(a.data[len(a.data)-stride:], v)
	}
	a.count++
	return a.count
}
func (a *array) pop() val {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.count == 0 {
		return val{}
	}
	v := a.loadValue(uint64(a.count - 1))
	a.count--
	if a.format.stride == 0 {
		a.values[a.count] = val{}
		a.values = a.values[:a.count]
	} else {
		a.data = a.data[:a.count*a.format.stride]
	}
	return some(v)
}

func (d *dictionary) insert(k, v val) val {
	d.mu.Lock()
	defer d.mu.Unlock()
	prev, found := d.entries[k]
	d.entries[k] = v.clone()
	if !found {
		return val{}
	}
	return some(prev.clone())
}
func (d *dictionary) lookup(k val) val {
	d.mu.RLock()
	defer d.mu.RUnlock()
	if x, ok := d.entries[k]; ok {
		return some(x.clone())
	}
	return val{}
}
func (d *dictionary) remove(k val) val {
	d.mu.Lock()
	defer d.mu.Unlock()
	if x, ok := d.entries[k]; ok {
		delete(d.entries, k)
		return some(x.clone())
	}
	return val{}
}
func (d *dictionary) keys(t string) []val {
	d.mu.RLock()
	keys := slices.Collect(maps.Keys(d.entries))
	d.mu.RUnlock()
	slices.SortFunc(keys, func(a, b val) int {
		if t == "string" {
			return cmp.Compare(a.ref.(string), b.ref.(string))
		}
		if t[0] == 'i' {
			return cmp.Compare(int64(a.bits), int64(b.bits))
		}
		return cmp.Compare(a.bits, b.bits)
	})
	return keys
}
func init() {
	const module = "std/collections"
	libraryTypes["List"] = 1
	libraryTypes["Map"] = 2
	provide(module, "list<T>():List<T>", func(m *task, ts []string, _ []val) val {
		return val{ref: m.allocateArray(ts[0], 0, nil)}
	})
	provide(module, "push<T>(items:List<T>,value:T):i64", func(_ *task, _ []string, a []val) val {
		return intValue(a[0].ref.(*array).push(a[1]))
	})
	provide(module, "pop<T>(items:List<T>):T?", func(_ *task, _ []string, a []val) val {
		return a[0].ref.(*array).pop()
	})
	provide(module, "toArray<T>(items:List<T>):Array<T>", func(_ *task, _ []string, a []val) val {
		return val{ref: a[0].ref.(*array).snapshot()}
	})
	provide(module, "map<K,V>():Map<K,V>", func(*task, []string, []val) val {
		return val{ref: &dictionary{entries: map[val]val{}}}
	})
	provide(module, "insert<K,V>(m:Map<K,V>,k:K,v:V):V?", func(_ *task, _ []string, a []val) val {
		return a[0].ref.(*dictionary).insert(a[1], a[2])
	})
	provide(module, "lookup<K,V>(m:Map<K,V>,k:K):V?", func(_ *task, _ []string, a []val) val {
		return a[0].ref.(*dictionary).lookup(a[1])
	})
	provide(module, "remove<K,V>(m:Map<K,V>,k:K):V?", func(_ *task, _ []string, a []val) val {
		return a[0].ref.(*dictionary).remove(a[1])
	})
	provide(module, "mapSize<K,V>(m:Map<K,V>):i64", func(_ *task, _ []string, a []val) val {
		d := a[0].ref.(*dictionary)
		d.mu.RLock()
		defer d.mu.RUnlock()
		return intValue(len(d.entries))
	})
	provide(module, "keys<K,V>(m:Map<K,V>):Array<K>", func(m *task, ts []string, a []val) val {
		keys := a[0].ref.(*dictionary).keys(ts[0])
		out := m.allocateArray(ts[0], uint64(len(keys)), nil)
		for i, k := range keys {
			out.storeValue(uint64(i), k)
		}
		return val{ref: out}
	})
}

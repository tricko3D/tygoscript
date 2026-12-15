//go:build !minimal && !tygo_no_fs

package main

import (
	"os"
	"path/filepath"
	"slices"
)

func init() {
	const module = "std/fs"
	provide(module, "readFile(path:string):Result<string,string>", func(_ *task, _ []string, a []val) val {
		data, err := os.ReadFile(a[0].ref.(string))
		return checked(stringValue(string(data)), err)
	})
	provide(module, "readBytes(path:string):Result<Array<u8>,string>", func(m *task, _ []string, a []val) val {
		data, err := os.ReadFile(a[0].ref.(string))
		if err != nil {
			return errorValue(err)
		}
		return okValue(val{ref: &array{count: len(data), format: m.layout("u8"), data: data}})
	})
	provide(module, "writeFile(path:string,text:string):Result<bool,string>", func(_ *task, _ []string, a []val) val {
		return checked(boolean(true), os.WriteFile(a[0].ref.(string), []byte(a[1].ref.(string)), 0644))
	})
	provide(module, "writeBytes(path:string,bytes:Array<u8>):Result<bool,string>", func(_ *task, _ []string, a []val) val {
		x := a[1].ref.(*array)
		x.mu.RLock()
		data := slices.Clone(x.data)
		x.mu.RUnlock()
		return checked(boolean(true), os.WriteFile(a[0].ref.(string), data, 0644))
	})
	provide(module, "fileSize(path:string):Result<i64,string>", func(_ *task, _ []string, a []val) val {
		info, err := os.Stat(a[0].ref.(string))
		if err != nil {
			return errorValue(err)
		}
		return okValue(val{bits: uint64(info.Size())})
	})
	provide(module, "entries(dir:string):Result<Array<string>,string>", func(m *task, _ []string, a []val) val {
		files, err := os.ReadDir(a[0].ref.(string))
		if err != nil {
			return errorValue(err)
		}
		names := make([]string, len(files))
		for i, entry := range files {
			names[i] = entry.Name()
		}
		return okValue(m.stringsArray(names))
	})
	provide(module, "joinPath(dir:string,part:string):string", func(_ *task, _ []string, a []val) val {
		return stringValue(filepath.Join(a[0].ref.(string), a[1].ref.(string)))
	})
}

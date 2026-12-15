//go:build !minimal && !tygo_no_string

package main

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

func init() {
	const module = "std/string"
	provide(module, "len(s:string):i64", func(_ *task, _ []string, a []val) val { return intValue(len(a[0].ref.(string))) })
	provide(module, "runeCount(s:string):i64", func(_ *task, _ []string, a []val) val { return intValue(utf8.RuneCountInString(a[0].ref.(string))) })
	for name, f := range map[string]func(string) string{"trim": strings.TrimSpace, "toUpper": strings.ToUpper, "toLower": strings.ToLower} {
		provide(module, name+"(s:string):string", func(_ *task, _ []string, a []val) val { return stringValue(f(a[0].ref.(string))) })
	}
	for name, f := range map[string]func(string, string) bool{"contains": strings.Contains, "startsWith": strings.HasPrefix, "endsWith": strings.HasSuffix} {
		provide(module, name+"(s:string,part:string):bool", func(_ *task, _ []string, a []val) val { return boolean(f(a[0].ref.(string), a[1].ref.(string))) })
	}
	provide(module, "slice(s:string,start:i64,end:i64):string?", func(_ *task, _ []string, a []val) val {
		s := a[0].ref.(string)
		l, r := a[1].bits, a[2].bits
		if l > r || r > uint64(len(s)) {
			return val{}
		}
		return some(stringValue(s[l:r]))
	})
	provide(module, "split(s:string,separator:string):Array<string>", func(m *task, _ []string, a []val) val {
		return m.stringsArray(strings.Split(a[0].ref.(string), a[1].ref.(string)))
	})
	provide(module, "join(items:Array<string>,separator:string):string", func(_ *task, _ []string, a []val) val {
		return stringValue(strings.Join(a[0].ref.(*array).strings(), a[1].ref.(string)))
	})
	provide(module, "replace(s:string,part:string,by:string):string", func(_ *task, _ []string, a []val) val {
		return stringValue(strings.ReplaceAll(a[0].ref.(string), a[1].ref.(string), a[2].ref.(string)))
	})
	provide(module, "parseI64(s:string):Result<i64,string>", func(_ *task, _ []string, a []val) val {
		n, err := strconv.ParseInt(a[0].ref.(string), 10, 64)
		return checked(val{bits: uint64(n)}, err)
	})
	provide(module, "parseF64(s:string):Result<f64,string>", func(_ *task, _ []string, a []val) val {
		n, err := strconv.ParseFloat(a[0].ref.(string), 64)
		return checked(val{bits: math.Float64bits(n)}, err)
	})
	provide(module, "format<T>(v:T):string", func(m *task, types []string, a []val) val { return stringValue(m.display(types[0], a[0])) })
}

//go:build !minimal

package main

import (
	"encoding/json"
	"math"
	"os"
)

func init() {
	library["sqrt"] = operation{"std/math", "f64", "f64", func(a val) val { return val{bits: math.Float64bits(math.Sqrt(math.Float64frombits(a.bits)))} }}
	library["len"] = operation{"std/string", "string", "i64", func(a val) val { return val{bits: uint64(len(a.ref.(string)))} }}
	library["quote"] = operation{"std/json", "string", "string", func(a val) val { s, _ := json.Marshal(a.ref); return val{ref: string(s)} }}
	library["readFile"] = operation{"std/fs", "string", "Result<string,string>", func(a val) val {
		s, e := os.ReadFile(a.ref.(string))
		if e != nil {
			return val{ref: variant{"Err", val{ref: e.Error()}}}
		}
		return val{ref: variant{"Ok", val{ref: string(s)}}}
	}}
}

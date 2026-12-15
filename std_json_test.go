//go:build !minimal && !tygo_no_json

package main

import (
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
)

func TestJSON(t *testing.T) {
	isolate(t)
	p := compileSource(t, string(must(os.ReadFile("examples/serialization.tg"))))
	for range 20 {
		p.execute("testTypedJSON")
	}
	q := compileSource(t, `
 import {encodeJson, decodeJson} from "std/json";
 struct Row { n:i8; name:string; status:bool?; }
 struct Tree { children:Array<Tree>; }
 function cycle():Result<string,string>{
   let empty=decodeJson<Array<Tree>>("[]")?;let children=array<Tree>(1,Tree(empty));
   let root=Tree(children);
   children[0]=root;
   return encodeJson(root);
 }
 function parse(s:string):Result<Row,string>{return decodeJson<Row>(s);}
 function nested():Result<bool,string>{
   let x:Option<i64?>=Some(None);
   let text=encodeJson(x)?;
   let y=decodeJson<Option<i64?>>(text)?;
   return Ok(match(y){Some(None)=>true,_=>false});
 }
 function variant():Result<bool,string>{
   let item:Result<i64,string>=Err("problem");
   let text=encodeJson(item)?;
   let r=decodeJson<Result<i64,string>>(text)?;
   return Ok(match(r){Err(e)=>e=="problem",Ok(_)=>false});
 }`)
	for _, raw := range []string{
		"", "null", "{}", "[]", "[] []", "{", "{]", "1e9999", string([]byte{255}),
		`{"n":1,"name":null}`, `{"n":128,"name":"x"}`, `{"n":1.0,"name":"x"}`,
		`{"n":0,"n":1,"name":"x"}`, `{"n":1,"name":"x","extra":3}`, `{"n":1,"name":"x"}x`,
	} {
		if x := q.run("parse", []val{stringValue(raw)}).ref.(variant); x.tag != "Err" {
			t.Errorf("accepted %q", raw)
		}
	}
	for _, raw := range []string{`{"n":-128,"name":"x"}`, `{"n":127,"name":"x","status":null}`, `{"n":127,"status":true,"name":""}`} {
		if x := q.run("parse", []val{stringValue(raw)}).ref.(variant); x.tag != "Ok" {
			t.Errorf("rejected %s: %v", raw, x)
		}
	}
	for _, name := range []string{"nested", "variant"} {
		if result := q.execute(name).ref.(variant); result.tag != "Ok" || result.v.bits != 1 {
			t.Fatal(name, result)
		}
	}
	if x := q.execute("cycle").ref.(variant); x.tag != "Err" || !strings.Contains(x.v.ref.(string), "cyclic") {
		t.Fatal(x)
	}
	for _, src := range []string{"struct Record { private value:i64; }", "class Record{value:i64;}"} {
		rejects(t, func() {
			compileSource(t, "import {decodeJson} from \"std/json\";"+src+"function main(){decodeJson<Record>(\"{}\");}")
		}, "std/json")
	}
}
func TestJSONRepresentations(t *testing.T) {
	p := newProgram()
	for _, x := range []any{int64(math.MinInt64), int64(math.MaxInt64), float64(1), float64(1 << 53), math.SmallestNonzeroFloat64, math.Copysign(0, -1), math.MaxFloat64} {
		data := must(p.jsonValue("number", val{ref: x}, 0, map[*array]bool{}))
		raw := must(parseJSON(fmt.Sprint(data)))
		got := must(p.fromJSON("number", raw, 0)).ref
		if x != got || math.Signbit(real(x)) != math.Signbit(real(got)) {
			t.Fatalf("%T %v became %T %v", x, x, got, got)
		}
	}
}

func TestJSONPreservesConstructors(t *testing.T) {
	rejects(t, func() {
		compileSource(t, `import {decodeJson} from "std/json"; struct S{x:i64;constructor(n:i64){this.x=n+1;}} function f(){decodeJson<Array<S>>("[]");}`)
	}, "cannot bypass")
}

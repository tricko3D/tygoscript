package syntax

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFormatting(t *testing.T) {
	for _, src := range []string{
		"function f(x:i64):i64{return - -x;}",
		"function nested(){let x:i64? ?=Some(None);}",
		"function advance(x:Value?):i64?{return Some(x? .field);}",
		"function f(a:i64,b:i64){ if(a>=b){ print(\"ok\");}else if(a<b){print(\"no\");}}",
		"function f(){let x=// initializer\n42;/* multi\n  } */ print(x);}",
		"function f(x:Option<Option<i64>>){let x:Option<i64>=None;}",
		"import{x as y}from\"m\";class A<T>{x:T;value():T{return this.x;}}",
		"function f(x:i64):i64{return match(x>0){true=>-1,false=>1}}",
		"function f(){for(;;){break;}}",
		"function f(){let s=\"{ not a block }\"; // }\nprint(s);}",
	} {
		out := Format("example.tg", src)
		if other := Format("example.tg", out); other != out {
			t.Fatalf("not stable: %q -> %q", out, other)
		}
	}
	files, err := filepath.Glob("../../examples/*.tg")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		out := Format(path, string(data))
		if Format(path, out) != out {
			t.Fatalf("%s not stable", path)
		}
	}
}
func TestGenericSpacing(t *testing.T) {
	text := Format("value.tg", "function f<T>(x:T){let v:Option<T>=Some(x);if(3>=2){print(v);}}")
	for _, want := range []string{"function f<T>(x: T) {", "  let v: Option<T> = Some(x);", "  if (3 >= 2) {", "    print(v);"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in %s", want, text)
		}
	}
}

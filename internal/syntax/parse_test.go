package syntax

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseExamples(t *testing.T) {
	files, err := filepath.Glob("../../examples/*.tg")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		t.Run(file, func(t *testing.T) {
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			unit := Parse(file, string(src))
			if len(unit.Functions) == 0 {
				t.Fatal("empty unit")
			}
		})
	}
}
func TestTypeAdjacency(t *testing.T) {
	u := Parse("test.tg", "function f<T>(x:T){let a:Option<T>=Some(x);let b=2>=1}")
	body := u.Functions[0].Body
	if body[0].(Let).Type.String() != "Option<T>" || body[1].(Let).Value.(Binary).Op != ">=" {
		t.Fatal(body)
	}
}
func TestPosition(t *testing.T) {
	defer func() {
		d, ok := recover().(Diagnostic)
		if !ok || d.File != "path.tg" || d.Line != 2 || d.Column != 6 {
			t.Fatalf("%v", d)
		}
	}()
	Parse("path.tg", "function f(){\n  a=1= =2;\n}")
}

func FuzzParse(f *testing.F) {
	for _, s := range []string{"", "type A=Option<i64>;", "class C<T> { get value(): T { return this.value; } }", "function main(){let a:Option<i64>=Some(2);print(a??0)}", "function f(){ select {case recv(x)=>3, default=>1}}", "function main(){let x=match(a){Some({x:v})=>v,None=>0};}"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		if len(src) > 16384 {
			t.Skip()
		}
		defer func() {
			if failure := recover(); failure != nil {
				if _, ok := failure.(Diagnostic); !ok {
					t.Fatalf("internal parse error: %v", failure)
				}
			}
		}()
		Parse("input.tg", src)
	})
}

func TestCompoundAtEndOfInput(t *testing.T) {
	for _, op := range []string{"==", "!=", "<=", "??", "?.", "=>", "&&", "||", "+=", "-=", "*=", "/=", "%=", "++", "--"} {
		tokens := Tokens("unfinished.tg", "x"+op, false)
		if len(tokens) != 3 || tokens[1].Text != op || tokens[2].Text != "" {
			t.Fatalf("trailing %s produced %v", op, tokens)
		}
	}
}

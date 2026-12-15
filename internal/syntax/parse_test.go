package syntax

import (
	"os"
	"path/filepath"
	"strings"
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
	f.Add("function main(){let x=1;x++")
	f.Add("function main(){return " + strings.Repeat("!", 1100) + "false;}")
	f.Add("function main(){let f:(a:i32,b:i32)=>i32=(x,y)=>x+y;}")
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

func TestNestingLimits(t *testing.T) {
	const n = 4096
	for name, src := range map[string]string{
		"unary":       "function f(){" + strings.Repeat("!", n) + "true;}",
		"parentheses": "function f(){" + strings.Repeat("(", n) + "1" + strings.Repeat(")", n) + ";}",
		"binary":      "function f(){" + strings.Repeat("x+", n) + "x;}",
		"members":     "function f(){x" + strings.Repeat(".v", n) + ";}",
		"type":        "type F=" + strings.Repeat("Array<", n) + "i64" + strings.Repeat(">", n) + ";",
		"suffix":      "type F=i64" + strings.Repeat("?", n) + ";",
		"patterns":    "function f(){match(x){" + strings.Repeat("Some(", n) + "x" + strings.Repeat(")", n) + "=>1}}",
		"statements":  "function f(){" + strings.Repeat("if(x){}else ", n) + "if(y){}}",
	} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				d, ok := recover().(Diagnostic)
				if !ok || d.File != "large.tg" || d.Message != "syntax nesting limit" || d.Column < 2 {
					t.Errorf("missing nesting diagnostic: %v", d)
				}
			}()
			Parse("large.tg", src)
		})
	}
	Parse("wide.tg", "function f(){"+strings.Repeat("x();", n)+"}")
}

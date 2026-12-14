package syntax

import (
	"strconv"
	"text/scanner"
)

type parser struct {
	tokens []Token
	cursor int
}

func (p *parser) ahead(n int) Token { return p.tokens[min(p.cursor+n, len(p.tokens)-1)] }
func (p *parser) here() Token       { return p.tokens[p.cursor] }
func (p *parser) text() string      { return p.here().Text }
func (p *parser) take() Token {
	tok := p.here()
	if tok.Kind == scanner.EOF {
		tok.Fail("unexpected end of source")
	}
	p.cursor++
	return tok
}
func (p *parser) eat(text string) bool {
	if p.text() != text {
		return false
	}
	p.take()
	return true
}
func (p *parser) expect(s string) {
	if !p.eat(s) {
		p.here().Fail("expected " + s + ", got " + strconv.Quote(p.text()))
	}
}
func (p *parser) id() string {
	tok := p.take()
	if tok.Kind != scanner.Ident || IsReserved(tok.Text) {
		tok.Fail("invalid identifier " + strconv.Quote(tok.Text))
	}
	return tok.Text
}
func (p *parser) stringValue() string {
	t := p.take()
	if t.Kind != scanner.String {
		t.Fail("expected string")
	}
	value, err := strconv.Unquote(t.Text)
	if err != nil {
		t.Fail(err.Error())
	}
	return value
}
func (p *parser) typeList() []Type {
	p.expect("<")
	var types []Type
	for {
		types = append(types, p.typ())
		if p.eat(">") {
			return types
		}
		p.expect(",")
	}
}
func (p *parser) typ() Type {
	at := p.here().Pos
	var t Type
	if p.eat("(") {
		var args []Type
		if !p.eat(")") {
			for {
				if p.ahead(1).Text == ":" {
					p.id()
					p.take()
				}
				args = append(args, p.typ())
				if p.eat(")") {
					break
				}
				p.expect(",")
			}
		}
		p.expect("=>")
		t = Type{at, "Fn", append(args, p.typ())}
	} else {
		t = Type{Pos: at, Name: p.id()}
		if p.text() == "<" {
			t.Args = p.typeList()
		}
	}
	for p.text() == "?" || p.text() == "??" {
		suffix := p.take().Text
		for range len(suffix) {
			t = Type{at, "Option", []Type{t}}
		}
	}
	if p.eat("|") {
		t = Type{at, "Union", []Type{t, p.typ()}}
	}
	return t
}
func (p *parser) generics() []Param {
	if !p.eat("<") {
		return nil
	}
	var list []Param
	for {
		v := Param{Pos: p.here().Pos, Name: p.id()}
		if p.eat("extends") {
			v.Type = p.typ()
		}
		list = append(list, v)
		if p.eat(">") {
			return list
		}
		p.expect(",")
	}
}
func (p *parser) param() Param {
	v := Param{Pos: p.here().Pos, Name: p.id()}
	p.expect(":")
	v.Type = p.typ()
	return v
}

func (p *parser) signature(f *Function) {
	p.expect("(")
	if !p.eat(")") {
		for {
			f.Params = append(f.Params, p.param())
			if p.eat(")") {
				break
			}
			p.expect(",")
		}
	}
	f.Result = Type{Pos: f.Pos, Name: "void"}
	if p.eat(":") {
		f.Result = p.typ()
	}
}

func (p *parser) record(at Pos, name, kind, access string) Record {
	r := Record{Pos: at, Name: name, Kind: kind, Access: access, Generics: p.generics()}
	if p.eat("extends") {
		r.Base = p.typ()
	}
	if p.eat("implements") {
		for {
			r.Interfaces = append(r.Interfaces, p.typ())
			if !p.eat(",") {
				break
			}
		}
	}
	p.expect("{")
	for !p.eat("}") {
		start := p.here().Pos
		access := "public"
		switch p.text() {
		case "private", "public", "protected":
			access = p.take().Text
		}
		accessor := ""
		if (p.text() == "get" || p.text() == "set") && p.ahead(1).Kind == scanner.Ident {
			accessor = p.take().Text
		}
		id := p.id()
		if p.text() == "(" || p.text() == "<" {
			method := Function{Pos: start, Name: id, Access: access, Accessor: accessor, Generics: p.generics()}
			p.signature(&method)
			if kind == "interface" {
				p.eat(";")
			} else {
				method.Body = p.block()
			}
			r.Methods = append(r.Methods, method)
		} else {
			if accessor != "" {
				start.Fail("expected property accessor")
			}
			p.expect(":")
			r.Fields = append(r.Fields, Field{Param{start, id, p.typ()}, access})
			p.eat(";")
		}
	}
	return r
}

func (p *parser) imports() []Import {
	var imports []Import
	p.expect("{")
	for {
		at := p.here().Pos
		n := p.id()
		alias := n
		if p.eat("as") {
			alias = p.id()
		}
		imports = append(imports, Import{at, "", n, alias})
		if p.eat("}") {
			break
		}
		p.expect(",")
	}
	p.expect("from")
	mod := p.stringValue()
	for i := range imports {
		imports[i].Module = mod
	}
	p.eat(";")
	return imports
}

func Parse(file, src string) Unit {
	p := parser{tokens: Tokens(file, src, false)}
	var u Unit
	for p.text() != "" {
		if p.eat("import") {
			u.Imports = append(u.Imports, p.imports()...)
			continue
		}
		access := "internal"
		if p.eat("export") {
			access = "export"
		}
		tok := p.take()
		name := p.id()
		switch tok.Text {
		case "function", "native":
			f := Function{Pos: tok.Pos, Name: name, Access: access, Generics: p.generics(), Native: tok.Text == "native"}
			p.signature(&f)
			if f.Native {
				if p.eat("from") {
					f.Library = p.stringValue()
					f.Symbol = p.stringValue()
				}
				p.eat(";")
			} else {
				f.Body = p.block()
			}
			u.Functions = append(u.Functions, f)
		case "struct", "interface", "class":
			u.Records = append(u.Records, p.record(tok.Pos, name, tok.Text, access))
		case "type":
			p.expect("=")
			u.Aliases = append(u.Aliases, Alias{tok.Pos, name, access, p.typ()})
			p.eat(";")
		default:
			tok.Fail("unexpected declaration " + tok.Text)
		}
	}
	return u
}

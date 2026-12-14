package syntax

import "text/scanner"

func precedence(op string) int {
	switch op {
	case "??":
		return 1
	case "||":
		return 2
	case "&&":
		return 3
	case "==", "!=", "<", ">", "<=", ">=":
		return 4
	case "|", "&", "^":
		return 5
	case "+", "-":
		return 6
	case "*", "/", "%":
		return 7
	}
	return 0
}
func (p *parser) expr() Expr { return p.binary(0) }
func (p *parser) binary(level int) Expr {
	left := p.prefix()
	for {
		op := p.here()
		rank := precedence(op.Text)
		if rank <= level {
			return left
		}
		p.take()
		if op.Text == ">" && op.Offset+1 == p.here().Offset && p.eat("=") {
			op.Text = ">="
		}
		left = Binary{ExprBase{op.Pos}, op.Text, left, p.binary(rank)}
	}
}

func (p *parser) typedCall() bool {
	if p.text() != "<" {
		return false
	}
	depth := 0
	for n := 0; p.cursor+n < len(p.tokens); n++ {
		t := p.ahead(n)
		switch t.Text {
		case "<":
			depth++
		case ">":
			depth--
			if depth == 0 {
				return p.ahead(n+1).Text == "("
			}
		case "?", "??", ",", "|", "(", ")", "=>", ":":
		default:
			if t.Kind != scanner.Ident {
				return false
			}
		}
	}
	return false
}

func (p *parser) args() []Expr {
	p.expect("(")
	var args []Expr
	if !p.eat(")") {
		for {
			args = append(args, p.expr())
			if p.eat(")") {
				break
			}
			p.expect(",")
		}
	}
	return args
}
func (p *parser) prefix() Expr {
	at := ExprBase{p.here().Pos}
	var x Expr
	switch p.text() {
	case "-", "!", "~":
		return Unary{at, p.take().Text, p.prefix()}
	case "(":
		p.take()
		if p.text() == ")" || p.ahead(1).Text == ":" {
			p.cursor--
			f := Function{Pos: at.Pos}
			p.signature(&f)
			p.expect("=>")
			if p.text() == "{" {
				f.Body = p.block()
			} else {
				value := p.expr()
				f.Body = Block{Return{StmtBase{value.At()}, value}}
				if f.Result.Name == "void" {
					f.Result = Type{}
				}
			}
			x = Lambda{at, f}
		} else {
			x = p.expr()
			p.expect(")")
		}
	case "new":
		p.take()
		target := Name{ExprBase{p.here().Pos}, p.id()}
		var types []Type
		if p.text() == "<" {
			types = p.typeList()
		}
		x = Call{at, target, types, p.args(), true}
	case "fn":
		p.take()
		f := Function{Pos: at.Pos}
		p.signature(&f)
		f.Body = p.block()
		x = Lambda{at, f}
	case "match":
		x = p.match()
	case "true", "false", "None":
		x = Literal{at, p.take().Text}
	default:
		if p.text() == "select" && p.ahead(1).Text == "{" {
			x = p.selection()
			break
		}
		tok := p.take()
		switch tok.Kind {
		case scanner.Ident:
			x = Name{at, tok.Text}
		case scanner.String, scanner.Int, scanner.Float:
			x = Literal{at, tok.Text}
		default:
			tok.Fail("expected expression, got " + tok.Text)
		}
	}
	for {
		here := ExprBase{p.here().Pos}
		switch {
		case p.eat("?"):
			x = Unary{here, "?", x}
		case p.text() == "." || p.text() == "?.":
			opt := p.take().Text == "?."
			x = Member{here, x, p.id(), opt}
		case p.eat("["):
			key := p.expr()
			p.expect("]")
			x = Index{here, x, key}
		case p.text() == "(":
			x = Call{ExprBase{x.At()}, x, nil, p.args(), false}
		case p.typedCall():
			args := p.typeList()
			x = Call{ExprBase{x.At()}, x, args, p.args(), false}
		default:
			return x
		}
	}
}

func (p *parser) pattern() Pattern {
	pat := Pattern{Pos: p.here().Pos}
	if p.eat("{") {
		pat.Name = "{}"
		for !p.eat("}") {
			pos := p.here().Pos
			field := p.id()
			child := Pattern{Pos: pos, Name: field}
			if p.eat(":") {
				child = p.pattern()
			}
			pat.Fields = append(pat.Fields, PatternField{field, child})
			if p.eat("}") {
				break
			}
			p.expect(",")
		}
		return pat
	}
	t := p.take()
	if t.Kind != scanner.Ident {
		t.Fail("expected pattern")
	}
	pat.Name = t.Text
	if p.eat("(") {
		body := p.pattern()
		pat.Inner = &body
		p.expect(")")
	}
	return pat
}
func (p *parser) match() Expr {
	x := Match{ExprBase: ExprBase{p.take().Pos}}
	p.expect("(")
	x.Subject = p.expr()
	p.expect(")")
	p.expect("{")
	for !p.eat("}") {
		arm := MatchArm{Pattern: p.pattern()}
		if p.eat("if") {
			arm.Guard = p.expr()
		}
		p.expect("=>")
		arm.Body = p.expr()
		x.Arms = append(x.Arms, arm)
		p.eat(",")
	}
	return x
}
func (p *parser) selection() Expr {
	x := Select{ExprBase: ExprBase{p.take().Pos}}
	p.expect("{")
	for !p.eat("}") {
		a := SelectArm{Pos: p.here().Pos}
		if p.eat("default") {
			a.Op = "default"
		} else {
			p.expect("case")
			if p.eat("let") {
				a.Binding = p.id()
				p.expect("=")
			}
			a.Op = p.id()
			a.Args = p.args()
		}
		p.expect("=>")
		a.Body = p.expr()
		x.Arms = append(x.Arms, a)
		p.eat(",")
	}
	return x
}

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
	defer p.restore(p.depth)
	left := p.prefix()
	for {
		op := p.here()
		rank := precedence(op.Text)
		if rank <= level {
			return left
		}
		p.nest()
		p.take()
		if op.Text == ">" && op.Offset+1 == p.here().Offset && p.eat("=") {
			p.markLast(attach)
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
			if depth > maxNesting {
				t.Fail("syntax nesting limit")
			}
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
	defer p.restore(p.depth)
	p.nest()
	at := ExprBase{p.here().Pos}
	var x Expr
	switch p.text() {
	case "-", "!", "~":
		p.mark(prefix)
		return Unary{at, p.take().Text, p.prefix()}
	case "(":
		if p.startsArrow() {
			x = p.arrow(at, true)
		} else {
			p.take()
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
		x = Call{ExprBase: at, Target: target, Types: types, Args: p.args(), New: true}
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
		if !p.guard && p.here().Kind == scanner.Ident && p.ahead(1).Text == "=>" {
			x = p.arrow(at, false)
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
		case p.text() == "?." && p.ahead(1).Text == "(":
			p.take()
			x = Call{ExprBase: here, Target: x, Args: p.args(), Optional: true}
		case p.text() == "?." && p.ahead(1).Text == "[":
			p.take()
			p.take()
			key := p.expr()
			p.expect("]")
			x = Index{here, x, key, true}
		case p.text() == "." || p.text() == "?.":
			opt := p.take().Text == "?."
			x = Member{here, x, p.id(), opt}
		case p.eat("["):
			key := p.expr()
			p.expect("]")
			x = Index{here, x, key, false}
		case p.text() == "(":
			x = Call{ExprBase{x.At()}, x, nil, p.args(), false, false}
		case p.typedCall():
			args := p.typeList()
			x = Call{ExprBase{x.At()}, x, args, p.args(), false, false}
		default:
			return x
		}
		p.nest()
	}
}

func (p *parser) pattern(typed bool) Pattern {
	defer p.restore(p.depth)
	p.nest()
	pat := Pattern{Pos: p.here().Pos}
	if p.eat("{") {
		pat.Name = "{}"
		for !p.eat("}") {
			pos := p.here().Pos
			field := p.id()
			child := Pattern{Pos: pos, Name: field}
			if p.eat(":") {
				child = p.pattern(typed)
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
	if typed && p.eat(":") {
		if IsReserved(t.Text) {
			t.Fail("expected pattern binding")
		}
		pat.As = p.typ()
	} else if p.eat("(") {
		body := p.pattern(typed)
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
	p.openBlock()
	for !p.endBlock() {
		p.mark(newLine)
		arm := MatchArm{Pattern: p.pattern(true)}
		if p.eat("if") {
			saved := p.guard
			p.guard = true
			arm.Guard = p.expr()
			p.guard = saved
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
	p.openBlock()
	for !p.endBlock() {
		p.mark(newLine)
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

func (p *parser) startsArrow() bool {
	if p.ahead(1).Text == ")" || p.ahead(2).Text == ":" {
		return true
	}
	if p.guard {
		return false
	}
	for i := 1; p.ahead(i).Kind == scanner.Ident; i += 2 {
		switch p.ahead(i + 1).Text {
		case ",":
		case ":":
			return true
		case ")":
			return p.ahead(i+2).Text == "=>" || p.ahead(i+2).Text == ":"
		default:
			return false
		}
	}
	return false
}
func (p *parser) arrow(at ExprBase, grouped bool) Lambda {
	f := Function{Pos: at.Pos}
	if grouped {
		p.expect("(")
	}
	if !grouped || !p.eat(")") {
		for {
			param := Param{Pos: p.here().Pos, Name: p.id()}
			if grouped && p.eat(":") {
				param.Type = p.typ()
			}
			f.Params = append(f.Params, param)
			if !grouped || p.eat(")") {
				break
			}
			p.expect(",")
		}
	}
	if grouped && p.eat(":") {
		f.Result = p.typ()
	}
	p.expect("=>")
	if p.text() == "{" {
		f.Body = p.block()
	} else {
		value := p.expr()
		f.Body = Block{Return{StmtBase: StmtBase{value.At()}, Value: value, Implicit: true}}
	}
	return Lambda{at, f}
}

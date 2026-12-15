package syntax

func (p *parser) block() Block {
	p.openBlock()
	block := Block{}
	for !p.endBlock() {
		p.mark(newLine)
		block = append(block, p.statement())
		p.eat(";")
	}
	return block
}

func (p *parser) simple() Stmt {
	at := StmtBase{p.here().Pos}
	switch p.text() {
	case "let", "const":
		item := Let{StmtBase: at, Constant: p.take().Text == "const"}
		item.Pattern = p.pattern(false)
		if p.eat(":") {
			item.Type = p.typ()
		}
		p.expect("=")
		item.Value = p.expr()
		return item
	case "coro":
		p.take()
		return Evaluate{at, p.expr(), true}
	}
	target := p.expr()
	switch p.text() {
	case "=", "+=", "-=", "*=", "/=", "%=":
		op := p.take().Text
		return Assign{at, target, p.expr(), op}
	case "++", "--":
		op := p.take().Text
		return Assign{at, target, Literal{ExprBase{at.Pos}, "1"}, op[:1] + "="}
	}
	return Evaluate{at, target, false}
}

func (p *parser) statement() Stmt {
	defer p.restore(p.depth)
	p.nest()
	at := StmtBase{p.here().Pos}
	switch p.text() {
	case "return":
		p.take()
		r := Return{StmtBase: at}
		if p.text() != "}" && p.text() != ";" {
			r.Value = p.expr()
		}
		return r
	case "if":
		p.take()
		p.expect("(")
		cond := p.expr()
		p.expect(")")
		test := If{StmtBase: at, Condition: cond, Then: p.block()}
		if p.eat("else") {
			if p.text() == "if" {
				test.Else = Block{p.statement()}
			} else {
				test.Else = p.block()
			}
		}
		return test
	case "while", "for":
		counted := p.take().Text == "for"
		p.expect("(")
		loop := Loop{StmtBase: at}
		if counted {
			if p.text() != ";" {
				loop.Init = p.simple()
			}
			p.expect(";")
		}
		if !counted || p.text() != ";" {
			loop.Condition = p.expr()
		}
		if counted {
			p.expect(";")
			if p.text() != ")" {
				loop.Update = p.simple()
			}
		}
		p.expect(")")
		loop.Body = p.block()
		return loop
	case "break", "continue":
		return Jump{at, p.take().Text == "break"}
	}
	return p.simple()
}

package syntax

import (
	"strings"
	"text/scanner"
)

type style uint8

const (
	generic style = 1 << iota
	prefix
	typeSuffix
	attach
	newLine
	open
	closeBlock
)

func (p *parser) mark(flags style) {
	if p.styles != nil {
		p.styles[p.here().Offset] |= flags
	}
}
func (p *parser) markLast(flags style) {
	if p.styles != nil {
		p.styles[p.tokens[p.cursor-1].Offset] |= flags
	}
}
func (p *parser) openBlock() { p.mark(open); p.expect("{") }
func (p *parser) endBlock() bool {
	if !p.eat("}") {
		return false
	}
	p.markLast(closeBlock)
	return true
}
func separate(a, b Token, before, after style) bool {
	if a.Kind == scanner.Comment || b.Kind == scanner.Comment {
		return true
	}
	if a.Text == "?" && (strings.HasPrefix(b.Text, "?") || b.Text == ".") {
		return true
	}
	if after&(attach|typeSuffix|generic) != 0 {
		return false
	}
	if before&prefix != 0 {
		return a.Text == "-" && b.Text == "-"
	}
	if before&generic != 0 && a.Text == "<" {
		return false
	}
	switch a.Text {
	case "(", "[", ".", "?.":
		return false
	}
	switch b.Text {
	case ")", "]", ",", ";", "?", ".", "?.", ":", "++", "--":
		return false
	case "}":
		return a.Text != "{"
	case "[":
		return false
	case "(":
		switch a.Text {
		case "if", "while", "for", "match", "return", "else":
			return true
		}
		if a.Kind == scanner.Ident || a.Text == ")" || a.Text == "]" || a.Text == "?" || before&generic != 0 {
			return false
		}
	}
	return true
}

func Format(file, src string) string {
	p := parser{tokens: Tokens(file, src, false), styles: map[int]style{}}
	p.unit()
	tokens := Tokens(file, src, true)
	var out strings.Builder
	var prev Token
	var prevStyle style
	indent := 0
	for i, token := range tokens {
		if token.Kind == scanner.EOF {
			break
		}
		current := p.styles[token.Offset]
		if current&closeBlock != 0 {
			indent--
		}
		if i > 0 {
			gap := src[prev.Offset+len(prev.Text) : token.Offset]
			lines := strings.Count(gap, "\n")
			lineBreak := current&newLine != 0 || current&closeBlock != 0 && prevStyle&open == 0 || prevStyle&open != 0 && current&closeBlock == 0 || lines > 0
			if token.Kind == scanner.Comment && lines == 0 {
				lineBreak = false
			}
			if lineBreak {
				out.WriteByte('\n')
				if lines > 1 {
					out.WriteByte('\n')
				}
				depth := indent
				if current&(newLine|closeBlock) == 0 && prevStyle&open == 0 && token.Kind != scanner.Comment && token.Text != ")" && token.Text != "]" && token.Text != "{" && token.Text != "else" {
					depth++
				}
				out.WriteString(strings.Repeat("  ", depth))
			} else if separate(prev, token, prevStyle, current) {
				out.WriteByte(' ')
			}
		}
		out.WriteString(token.Text)
		if current&open != 0 {
			indent++
		}
		prev, prevStyle = token, current
	}
	if out.Len() != 0 {
		out.WriteByte('\n')
	}
	formatted := out.String()
	check := Tokens(file, formatted, true)
	if len(check) != len(tokens) {
		tokens[0].Fail("formatting would change the token stream")
	}
	for i, tok := range tokens {
		if tok.Text != check[i].Text || tok.Kind != check[i].Kind {
			tok.Fail("formatting would change the token stream")
		}
	}
	Parse(file, formatted)
	return formatted
}

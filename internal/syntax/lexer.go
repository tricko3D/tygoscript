package syntax

import (
	"strings"
	"text/scanner"
)

type Token struct {
	Pos
	Text   string
	Offset int
	Kind   rune
}

func Tokens(file, source string, comments bool) []Token {
	var s scanner.Scanner
	s.Init(strings.NewReader(source))
	s.Filename = file
	if comments {
		s.Mode &^= scanner.SkipComments
	}
	s.Error = func(sc *scanner.Scanner, msg string) {
		at := sc.Pos()
		Pos{file, at.Line, at.Column}.Fail(msg)
	}
	var ts []Token
	for {
		kind := s.Scan()
		t := Token{Pos{file, s.Line, s.Column}, s.TokenText(), s.Offset, kind}
		if kind != scanner.EOF && len(ts) > 0 {
			last := &ts[len(ts)-1]
			if last.Offset+len(last.Text) == t.Offset {
				switch last.Text + t.Text {
				case "==", "!=", "<=", "??", "?.", "=>", "&&", "||", "+=", "-=", "*=", "/=", "%=", "++", "--":
					last.Text += t.Text
					continue
				}
			}
		}
		ts = append(ts, t)
		if kind == scanner.EOF {
			break
		}
	}
	return ts
}

func IsReserved(x string) bool {
	switch x {
	case "let", "const", "function", "native", "fn", "new", "class", "struct", "interface", "extends", "implements", "type", "export", "import", "return", "if", "else", "while", "for", "break", "continue", "coro", "match", "case", "default", "true", "false", "null", "undefined", "None", "Some", "Ok", "Err", "Left", "Right", "this", "super", "private", "protected", "public":
		return true
	}
	return false
}

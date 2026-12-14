package project

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

type table map[string]any
type document map[string]table
type tomlReader struct {
	path, text string
	line, pos  int
}
type tomlError struct{ error }

func (r *tomlReader) fail(msg string) { panic(tomlError{fmt.Errorf("%s:%d: %s", r.path, r.line, msg)}) }
func (r *tomlReader) current() byte {
	if r.pos == len(r.text) {
		return 0
	}
	return r.text[r.pos]
}
func (r *tomlReader) eat(c byte) bool {
	if r.current() != c {
		return false
	}
	r.pos++
	if c == '\n' {
		r.line++
	}
	return true
}
func (r *tomlReader) need(c byte) {
	if !r.eat(c) {
		r.fail(fmt.Sprintf("expected %q", c))
	}
}
func (r *tomlReader) spaces() {
	for r.eat(' ') || r.eat('\t') {
	}
}
func (r *tomlReader) newline() bool {
	r.spaces()
	if r.eat('#') {
		for r.current() != 0 && r.current() != '\n' {
			r.pos++
		}
	}
	return r.eat('\n')
}
func (r *tomlReader) blank() {
	for r.newline() {
	}
}
func (r *tomlReader) quoted() string {
	start := r.pos
	q := r.current()
	if q != '"' && q != '\'' {
		r.fail("expected string")
	}
	r.pos++
	for !r.eat(q) {
		c := r.current()
		if c == 0 || c == '\n' {
			r.fail("unterminated string")
		}
		if c == '\\' && q == '"' {
			r.pos++
			if !strings.ContainsRune("btnfr\"\\uU", rune(r.current())) {
				r.fail("invalid string escape")
			}
		}
		r.pos++
	}
	if q == '\'' {
		return r.text[start+1 : r.pos-1]
	}
	v, err := strconv.Unquote(r.text[start:r.pos])
	if err != nil {
		r.fail("invalid string")
	}
	return v
}
func bare(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}
func (r *tomlReader) key() string {
	r.spaces()
	start := r.pos
	if c := r.current(); c == '\'' || c == '"' {
		s := r.quoted()
		if s == "" || strings.ContainsAny(s, ".\n\r\x00") {
			r.fail("invalid manifest key")
		}
		return s
	}
	for bare(r.current()) {
		r.pos++
	}
	if r.pos == start {
		r.fail("expected key")
	}
	return r.text[start:r.pos]
}
func (r *tomlReader) pathKey() string {
	name := r.key()
	r.spaces()
	for r.eat('.') {
		name += "." + r.key()
		r.spaces()
	}
	return name
}
func (r *tomlReader) value(inline bool) any {
	r.spaces()
	switch r.current() {
	case '"', '\'':
		return r.quoted()
	case '[':
		r.pos++
		var items []string
		r.blank()
		for !r.eat(']') {
			items = append(items, r.quoted())
			r.blank()
			if r.eat(']') {
				break
			}
			r.need(',')
			r.blank()
		}
		return items
	case '{':
		if inline {
			r.fail("nested inline dependency")
		}
		r.pos++
		fields := table{}
		r.spaces()
		if r.eat('}') {
			return fields
		}
		for {
			key := r.key()
			r.spaces()
			r.need('=')
			if _, found := fields[key]; found {
				r.fail("duplicate key " + key)
			}
			fields[key] = r.value(true)
			r.spaces()
			if r.eat('}') {
				break
			}
			r.need(',')
		}
		return fields
	default:
		if strings.HasPrefix(r.text[r.pos:], "true") {
			r.pos += 4
			return true
		}
		if strings.HasPrefix(r.text[r.pos:], "false") {
			r.pos += 5
			return false
		}
		r.fail("expected string, boolean, string array or dependency table")
	}
	return nil
}
func readTOML(path string, source []byte) (doc document, err error) {
	defer func() {
		if v := recover(); v != nil {
			if invalid, ok := v.(tomlError); ok {
				doc = nil
				err = invalid.error
				return
			}
			panic(v)
		}
	}()
	if !utf8.Valid(source) {
		return nil, fmt.Errorf("%s: invalid UTF-8", path)
	}
	r := tomlReader{path: path, text: strings.ReplaceAll(string(source), "\r\n", "\n"), line: 1}
	for _, c := range r.text {
		if c == '\n' {
			r.line++
		}
		if c < 32 && c != '\n' && c != '\t' || c == 127 {
			r.fail("invalid control character")
		}
	}
	r.line = 1
	doc = document{}
	sealed := map[string]bool{}
	prefix := ""
	for {
		r.blank()
		if r.current() == 0 {
			break
		}
		if r.eat('[') {
			prefix = r.pathKey()
			r.need(']')
			if _, ok := doc[prefix]; ok {
				r.fail("duplicate table " + prefix)
			}
			doc[prefix] = table{}
		} else {
			full := r.pathKey()
			if prefix != "" {
				full = prefix + "." + full
			}
			r.need('=')
			value := r.value(false)
			if fields, ok := value.(table); ok {
				if _, dup := doc[full]; dup {
					r.fail("duplicate table " + full)
				}
				doc[full] = fields
				sealed[full] = true
			} else {
				last := strings.LastIndexByte(full, '.')
				if last < 1 {
					r.fail("expected a manifest section")
				}
				section, key := full[:last], full[last+1:]
				if sealed[section] {
					r.fail("cannot extend inline table " + section)
				}
				if doc[section] == nil {
					doc[section] = table{}
				}
				if _, dup := doc[section][key]; dup {
					r.fail("duplicate key " + full)
				}
				doc[section][key] = value
			}
		}
		if !r.newline() && r.current() != 0 {
			r.fail("unexpected tokens at end of line")
		}
	}
	return doc, nil
}

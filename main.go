package main

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

func must[T any](v T, e error) T {
	if e != nil {
		panic(e)
	}
	return v
}
func main() {
	defer func() {
		if e := recover(); e != nil {
			fmt.Fprintln(os.Stderr, "tygo:", e)
			os.Exit(1)
		}
	}()
	cli(os.Args[1:])
}
func cli(args []string) {
	if len(args) == 0 {
		panic("usage: tygo run|check|ir|test|bench|fmt|lock [files]")
	}
	m := newProgram()
	defer m.close()
	files := args[1:]
	if _, err := os.Stat("tygo.toml"); err == nil && args[0] != "fmt" {
		defaults := m.resolve(args[0] == "lock")
		if args[0] == "lock" {
			return
		}
		if len(files) == 0 {
			files = defaults
		}
	}
	if len(files) == 0 {
		files = must(filepath.Glob("*.tg"))
	}
	if len(files) == 0 {
		panic("no TygoScript files")
	}

	for _, path := range files {
		src := string(must(os.ReadFile(path)))
		if args[0] == "fmt" {
			if e := os.WriteFile(path, []byte(format(src)), 0644); e != nil {
				panic(e)
			}
		} else {
			m.parseFile(path, src)
		}
	}
	if args[0] == "fmt" {
		return
	}
	m.check()
	switch args[0] {
	case "ir":
		var keys []string
		for n := range m.funcs {
			keys = append(keys, n)
		}
		sort.Strings(keys)
		for _, n := range keys {
			fmt.Print(m.funcs[n].formatIR())
		}
	case "check":
	case "run":
		m.execute("main")
	case "test", "bench":
		var names []string
		for n := range m.defs {
			if !strings.ContainsAny(n, ".$") && m.defs[n].module == "" && strings.HasPrefix(n, args[0]) {
				names = append(names, n)
			}
		}
		sort.Strings(names)
		if len(names) == 0 {
			panic("no matching functions")
		}
		for _, n := range names {
			start := time.Now()
			r := m.execute(n)
			if m.defs[n].ret == "void" {
				fmt.Println("PASS", n, time.Since(start))
			} else {
				fmt.Println(n, time.Since(start), m.display(m.defs[n].ret, r))
			}
		}
	default:
		panic("unknown command")
	}
}
func format(src string) string {
	var out strings.Builder
	depth := 0
	for _, line := range strings.Split(strings.TrimSpace(src), "\n") {
		s := strings.TrimSpace(line)
		ts := lex(s)
		indent := depth
		if strings.HasPrefix(s, "}") {
			indent--
		}
		if s != "" {
			out.WriteString(strings.Repeat("  ", max(0, indent)) + s)
		}
		out.WriteByte('\n')
		for _, t := range ts {
			if t == "{" {
				depth++
			}
			if t == "}" {
				depth--
			}
		}
	}
	return out.String()
}

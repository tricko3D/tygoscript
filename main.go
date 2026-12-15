package main

import (
	"flag"
	"fmt"
	"io"
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
	"tygo/internal/project"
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

const usage = `tygo run|check|ir|test|bench|fmt|lock [flags] [files.tg ...]
  --package name        select one workspace member
  --workspace           select every workspace member
  --features a,b        enable package features
  --no-default-features omit default features
  --offline             require cached Git dependencies
  --locked              require the existing dependency pins (the default)
  --locked=false        resolve dependencies without publishing a lock
  --filter pattern      run matching test or benchmark names
  --count n             repeat tests or benchmark samples
  --warmup n            run untimed benchmark repetitions
  --optimized           print optimized IR
  --check               report formatting differences without writing files`

type command struct {
	name                        string
	options                     project.Options
	all, formatCheck, optimized bool
	files                       []string
	filter                      *regexp.Regexp
	count, warmup               int
}

func cli(args []string) {
	if len(args) == 0 {
		panic(usage)
	}
	switch args[0] {
	case "--help", "-h", "help":
		fmt.Println(usage)
		return
	case "--version", "version":
		fmt.Println("tygo", compilerVersion)
		return
	case "check", "run", "test", "bench", "fmt", "ir", "lock":
	default:
		panic("unknown command " + args[0] + "\n" + usage)
	}
	c := command{name: args[0], options: defaultOptions(), count: 1}
	fs := flag.NewFlagSet(c.name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	features := fs.String("features", strings.Join(c.options.Features, ","), "")
	fs.StringVar(&c.options.Package, "package", "", "")
	fs.BoolVar(&c.options.NoDefaults, "no-default-features", false, "")
	fs.BoolVar(&c.all, "workspace", false, "")
	fs.BoolVar(&c.options.Offline, "offline", false, "")
	locked := true
	if c.name != "lock" && c.name != "fmt" {
		fs.BoolVar(&locked, "locked", true, "")
	}
	if c.name == "fmt" {
		fs.BoolVar(&c.formatCheck, "check", false, "")
	}
	if c.name == "ir" {
		fs.BoolVar(&c.optimized, "optimized", false, "")
	}
	pattern := ""
	if c.name == "test" || c.name == "bench" {
		fs.StringVar(&pattern, "filter", "", "")
		fs.IntVar(&c.count, "count", 1, "")
	}
	if c.name == "bench" {
		fs.IntVar(&c.warmup, "warmup", 0, "")
	}
	if err := fs.Parse(args[1:]); err != nil {
		if err == flag.ErrHelp {
			fmt.Println(usage)
			return
		}
		panic(err)
	}
	c.options.Update = c.name == "lock" || !locked
	if c.count <= 0 || c.warmup < 0 {
		panic("count must be positive and warmup nonnegative")
	}
	if c.all && c.options.Package != "" {
		panic("choose --package or --workspace")
	}
	if pattern != "" {
		c.filter = must(regexp.Compile(pattern))
	}
	c.options.Features = strings.FieldsFunc(*features, func(r rune) bool { return r == ',' || r == ' ' })
	c.files = fs.Args()
	if c.name == "lock" && len(c.files) > 0 {
		panic("tygo lock takes no files")
	}
	c.run()
}
func (c command) execute(p *program, label string) int {
	switch c.name {
	case "ir":
		for _, key := range slices.Sorted(maps.Keys(p.funcs)) {
			f := p.funcs[key]
			if c.optimized {
				f = f.optimize()
			}
			fmt.Print(f.formatIR())
		}
	case "run":
		result := p.execute("main")
		p.requireSuccess("main", result, false)
	case "test", "bench":
		matches := 0
		for _, name := range slices.Sorted(maps.Keys(p.defs)) {
			d := p.defs[name]
			if d.module != "" || d.owner != "" || d.native || strings.Contains(name, "$") || !strings.HasPrefix(name, c.name) || c.filter != nil && !c.filter.MatchString(name) {
				continue
			}
			matches++
			c.sample(p, label, name)
		}
		return matches
	}
	return 0
}
func (p *program) requireSuccess(n string, v val, test bool) {
	typ := p.defs[n].ret
	if is(typ, "Result") && unpack(typ, v).tag == "Err" || test && typ == "bool" && v.bits == 0 {
		panic(n + " returned " + p.display(typ, v))
	}
}
func (c command) sample(p *program, label, n string) {
	for range c.warmup {
		p.requireSuccess(n, p.execute(n), false)
	}
	durations := make([]time.Duration, c.count)
	var value val
	for i := range durations {
		start := time.Now()
		value = p.execute(n)
		durations[i] = time.Since(start)
		p.requireSuccess(n, value, c.name == "test")
	}
	slices.Sort(durations)
	median := durations[len(durations)/2]
	if len(durations)%2 == 0 {
		median = durations[len(durations)/2-1] + (median-durations[len(durations)/2-1])/2
	}
	if c.name == "test" {
		fmt.Printf("PASS %s%s n=%d median=%s\n", label, n, c.count, median)
		return
	}
	fmt.Printf("%s%s n=%d warmup=%d median=%s", label, n, c.count, c.warmup, median)
	if typ := p.defs[n].ret; typ != "void" {
		fmt.Print(" ", p.display(typ, value))
	}
	fmt.Println()
}

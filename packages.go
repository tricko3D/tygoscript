package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"tygo/internal/project"
)

func sourceFiles(files []string) []project.File {
	result := make([]project.File, len(files))
	for i, name := range files {
		if filepath.Ext(name) != ".tg" {
			panic("expected a .tg source file: " + name)
		}
		result[i] = project.File{Path: name, Text: string(must(os.ReadFile(name)))}
	}
	return result
}
func (p *program) include(pkg *project.Project, root string) {
	seen := map[string]bool{}
	var load func(string)
	load = func(name string) {
		if seen[name] {
			return
		}
		seen[name] = true
		unit := pkg.Packages[name]
		module := name
		if name == root {
			module = ""
		}
		p.dependencies[module] = map[string]bool{}
		for _, dep := range unit.Dependencies {
			p.dependencies[module][dep] = true
			load(dep)
		}
		fmt.Fprintf(p.sourceHash, "%q@%q:%q:%q;", name, unit.Version, unit.Features, unit.Dependencies)
		if name != root {
			p.module = module
			for _, file := range unit.Files {
				p.parseFile(file.Path, file.Text)
			}
		}
	}
	p.sourceHash.Write(pkg.Lock)
	load(root)
	p.module = ""
}
func (c command) workspace() *project.Project {
	if _, err := os.Stat("tygo.toml"); os.IsNotExist(err) {
		if c.name == "lock" || c.all || c.options.Package != "" {
			panic("tygo.toml is required")
		}
		return nil
	} else if err != nil {
		panic(err)
	}
	if c.name == "fmt" {
		if len(c.files) > 0 {
			return nil
		}
		return must(project.Local(".", c.options))
	}
	return must(project.Resolve(".", c.options))
}
func (c command) targets(pr *project.Project) []string {
	if pr == nil {
		return []string{""}
	}
	if c.name == "lock" || c.all {
		return pr.Members
	}
	if c.options.Package != "" {
		return []string{c.options.Package}
	}
	if len(c.files) == 0 && (c.name == "check" || c.name == "test" || c.name == "bench" || c.name == "fmt") {
		return pr.Members
	}
	if pr.Primary == "" {
		panic("select a workspace member with --package")
	}
	return []string{pr.Primary}
}
func (c command) readFiles(pr *project.Project, name string) []project.File {
	if len(c.files) > 0 {
		return sourceFiles(c.files)
	}
	if pr == nil {
		return sourceFiles(must(filepath.Glob("*.tg")))
	}
	return pr.Packages[name].Files
}
func (c command) program(pr *project.Project, root string, sources []project.File) int {
	p := newProgram()
	defer p.close()
	if pr != nil {
		p.include(pr, root)
	}
	for _, src := range sources {
		p.parseFile(src.Path, src.Text)
	}
	p.check()
	if c.name == "lock" || c.name == "check" {
		return 0
	}
	label := ""
	if pr != nil && len(pr.Members) > 1 {
		label = root + "::"
	}
	return c.execute(p, label)
}
func (c command) run() {
	pr := c.workspace()
	targets := c.targets(pr)
	if len(c.files) > 0 && len(targets) != 1 {
		panic("explicit files require a single package")
	}
	matches := 0
	var formatFiles []project.File
	for _, root := range targets {
		sources := c.readFiles(pr, root)
		if len(sources) == 0 && c.name != "lock" {
			if len(targets) > 1 && c.name != "run" {
				continue
			}
			panic("no TygoScript files")
		}
		if c.name == "fmt" {
			formatFiles = append(formatFiles, sources...)
			continue
		}
		matches += c.program(pr, root, sources)
	}
	if c.name == "fmt" {
		formatSources(formatFiles, c.formatCheck)
	}
	if c.name == "lock" {
		if err := atomicWrite("tygo.lock", pr.Lock, 0644); err != nil {
			panic(err)
		}
	}
	if matches == 0 && (c.name == "test" || c.name == "bench") {
		panic("no matching functions")
	}
}
func defaultOptions() project.Options {
	return project.Options{Cache: os.Getenv("TYGO_HOME"), Features: strings.Split(os.Getenv("TYGO_FEATURES"), ",")}
}

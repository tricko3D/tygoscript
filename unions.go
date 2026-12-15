package main

import (
	"slices"
	"tygo/internal/syntax"
)

type unionStep struct {
	typ string
	tag string
}

type unionRoute struct {
	steps     []unionStep
	leaf      string
	ambiguous bool
}

func findUnion(t string, accepts func(string) bool) unionRoute {
	var found unionRoute
	var visit func(string, []unionStep)
	visit = func(node string, prefix []unionStep) {
		if found.ambiguous {
			return
		}
		if len(prefix) > 0 && accepts(node) {
			if found.leaf != "" {
				found.ambiguous = true
				return
			}
			found.leaf = node
			found.steps = slices.Clone(prefix)
			return
		}
		if is(node, "Union") {
			a, b := parts(node)
			visit(a, append(prefix, unionStep{node, "Left"}))
			visit(b, append(prefix, unionStep{node, "Right"}))
		}
	}
	visit(t, nil)
	return found
}

func unionHint(t string, accepts func(string) bool) string {
	if is(t, "Union") {
		if route := findUnion(t, accepts); route.leaf != "" && !route.ambiguous {
			return route.leaf
		}
	}
	return t
}

func (b *builder) fit(v int, target string) int {
	actual := b.types[v]
	if is(target, "Union") && target != actual {
		route := findUnion(target, func(arm string) bool { return b.assignable(actual, arm) })
		if route.ambiguous {
			b.bad("ambiguous union injection from " + actual + " into " + target + ", use Left or Right")
		}
		for _, step := range slices.Backward(route.steps) {
			v = b.value(step.typ, op{k: opcode(step.tag), a: v})
		}
	}
	b.want(v, target)
	return v
}

func (b *builder) typedPattern(p syntax.Pattern, t string) syntax.Pattern {
	if !is(t, "Union") {
		p.Fail("typed pattern requires a union")
	}
	typ := b.resolve(p.As)
	route := findUnion(t, func(arm string) bool { return arm == typ })
	if route.ambiguous {
		p.Fail("ambiguous union alternative " + typ + ", use Left or Right")
	}
	if route.leaf == "" {
		p.Fail("no union alternative " + typ + " in " + t)
	}
	p.As = syntax.Type{}
	for _, step := range slices.Backward(route.steps) {
		inner := p
		p = syntax.Pattern{Pos: p.Pos, Name: step.tag, Inner: &inner}
	}
	return p
}

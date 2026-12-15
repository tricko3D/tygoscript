package main

import (
	"slices"
	"strconv"
	"strings"
	"tygo/internal/syntax"
)

func numericTypes(bound string) []string {
	if numeric(bound) {
		return []string{bound}
	}
	if !is(bound, "Union") {
		return nil
	}
	var types []string
	pending := []string{bound}
	for len(pending) > 0 {
		i := len(pending) - 1
		t := pending[i]
		pending = pending[:i]
		if is(t, "Union") {
			a, b := parts(t)
			pending = append(pending, b, a)
		} else if numeric(t) {
			types = append(types, t)
		} else {
			return nil
		}
	}
	slices.Sort(types)
	return slices.Compact(types)
}

func (p *program) requireConstraint(actual, bound string, at syntax.Pos) {
	if domain := numericTypes(bound); len(domain) != 0 {
		arguments := numericTypes(p.constraints[actual])
		if len(arguments) == 0 {
			arguments = []string{actual}
		}
		for _, t := range arguments {
			if !slices.Contains(domain, t) {
				at.Fail(actual + " is outside numeric constraint " + bound)
			}
		}
		return
	}
	if p.records[bound].kind != "interface" {
		at.Fail("constraint requires interface or numeric types")
	}
	if !p.assignable(actual, bound) {
		at.Fail(actual + " does not implement " + bound)
	}
}

func sameConstraint(a, b string) bool {
	if a == b {
		return true
	}
	values := numericTypes(a)
	return len(values) != 0 && slices.Equal(values, numericTypes(b))
}

func (p *program) numericTemplate(t string) bool {
	if !strings.Contains(t, "$") {
		return false
	}
	if len(numericTypes(p.constraints[t])) > 0 {
		return true
	}
	return slices.ContainsFunc(typeArgs(t), p.numericTemplate)
}

func (p *program) validationCases(params []string, at syntax.Pos, emit func([]string)) {
	domains := make([][]string, len(params))
	count := 1
	expand := false
	for i, id := range params {
		choices := numericTypes(p.constraints[id])
		if len(choices) > 0 {
			expand = true
			count *= len(choices)
			if count > 8192 {
				at.Fail("numeric specialization limit")
			}
			domains[i] = choices
		}
	}
	if !expand {
		emit(params)
		return
	}
	for trial := range count {
		choice := trial
		args := slices.Clone(params)
		sub := make(map[string]string, len(params))
		for i, id := range params {
			if values := domains[i]; len(values) > 0 {
				args[i] = values[choice%len(values)]
				choice /= len(values)
			} else if original := p.constraints[id]; original != "" {
				if specialized := p.specialize(original, sub, at); specialized != original {
					args[i] = id + ".v" + strconv.Itoa(trial)
					p.constraints[args[i]] = specialized
				}
			}
			sub[id] = args[i]
		}
		emit(args)
	}
}

package main

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

type version [3]int

func (v version) less(w version) bool { return slices.Compare(v[:], w[:]) < 0 }

var numeric = regexp.MustCompile(`^(0|[1-9][0-9]{0,8})$`)
var packageName = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)

func parseVersion(s string) (v version, ok bool) {
	digits := strings.Split(s, ".")
	if len(digits) != 3 {
		return v, false
	}
	for i, d := range digits {
		if !numeric.MatchString(d) {
			return v, false
		}
		v[i], _ = strconv.Atoi(d)
	}
	return v, true
}

type constraint struct {
	op   string
	base version
}

func parseRange(s string) ([]constraint, error) {
	if s == "*" {
		return nil, nil
	}
	fields := strings.Fields(s)
	if len(fields) == 0 || len(fields) > 8 {
		return nil, fmt.Errorf("invalid range %q", s)
	}
	var terms []constraint
	for _, raw := range fields {
		op := ""
		for _, prefix := range []string{">=", "<=", "^", "~", ">", "<", "="} {
			if strings.HasPrefix(raw, prefix) {
				op = prefix
				break
			}
		}
		base, ok := parseVersion(strings.TrimPrefix(raw, op))
		if !ok {
			return nil, fmt.Errorf("invalid version %q (expected major.minor.patch)", raw)
		}
		terms = append(terms, constraint{op, base})
	}
	return terms, nil
}
func matches(v version, s string) bool {
	constraints, err := parseRange(s)
	if err != nil {
		return false
	}
	for _, term := range constraints {
		b := term.base
		accept := false
		switch term.op {
		case "", "=":
			accept = v == b
		case ">=":
			accept = !v.less(b)
		case "<=":
			accept = !b.less(v)
		case ">":
			accept = b.less(v)
		case "<":
			accept = v.less(b)
		case "~":
			accept = !v.less(b) && v[0] == b[0] && v[1] == b[1]
		case "^":
			accept = !v.less(b) && v[0] == b[0] && (b[0] != 0 || v[1] == b[1] && (b[1] != 0 || v[2] == b[2]))
		}
		if !accept {
			return false
		}
	}
	return true
}
func validRequirements(deps map[string]string) error {
	if len(deps) > 64 || deps == nil {
		return fmt.Errorf("dependencies must be an object with up to 64 packages")
	}
	for _, name := range slices.Sorted(maps.Keys(deps)) {
		if !packageName.MatchString(name) || !safeName(name) {
			return fmt.Errorf("invalid package name %q", name)
		}
		if _, err := parseRange(deps[name]); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
	}
	return nil
}

type selection map[string]*library
type catalog map[string][]*library
type need struct{ from, rule string }

func resolve(deps map[string]string, all catalog) (selection, error) {
	if err := validRequirements(deps); err != nil {
		return nil, err
	}
	budget := 10000
	var visit func(selection) (selection, error)
	visit = func(chosen selection) (selection, error) {
		budget--
		if budget < 0 || len(chosen) > 64 {
			return nil, fmt.Errorf("dependency search limit reached, narrow your ranges")
		}
		want := map[string][]need{}
		add := func(from string, m map[string]string) {
			for k, rule := range m {
				want[k] = append(want[k], need{from, rule})
			}
		}
		add("project", deps)
		for _, name := range slices.Sorted(maps.Keys(chosen)) {
			add(name+"@"+chosen[name].Version, chosen[name].Dependencies)
		}
		next := ""
		var options []*library
		for _, name := range slices.Sorted(maps.Keys(want)) {
			candidates := all[name]
			if p := chosen[name]; p != nil {
				candidates = []*library{p}
			}
			var valid []*library
			for _, p := range candidates {
				if !slices.ContainsFunc(want[name], func(n need) bool { return !matches(p.ver, n.rule) }) {
					valid = append(valid, p)
				}
			}
			if len(valid) == 0 {
				var why []string
				for _, n := range want[name] {
					why = append(why, n.from+" requires "+name+" "+n.rule)
				}
				return nil, fmt.Errorf("missing dependency or version conflict: %s", strings.Join(why, ", "))
			}
			if chosen[name] == nil && (next == "" || len(valid) < len(options)) {
				next = name
				options = valid
			}
		}
		if next == "" {
			return chosen, checkGraph(chosen)
		}
		var problem error
		for _, p := range options {
			more := maps.Clone(chosen)
			more[next] = p
			result, err := visit(more)
			if err == nil {
				return result, nil
			}
			problem = err
			if budget < 0 {
				break
			}
		}
		return nil, problem
	}
	return visit(selection{})
}
func checkGraph(chosen selection) error {
	state := map[string]byte{}
	var walk func(string) error
	walk = func(name string) error {
		if state[name] == 1 {
			return fmt.Errorf("dependency cycle through %s", name)
		}
		if state[name] == 2 {
			return nil
		}
		state[name] = 1
		for _, k := range slices.Sorted(maps.Keys(chosen[name].Dependencies)) {
			if err := walk(k); err != nil {
				return err
			}
		}
		state[name] = 2
		return nil
	}
	for _, k := range slices.Sorted(maps.Keys(chosen)) {
		if err := walk(k); err != nil {
			return err
		}
	}
	return nil
}

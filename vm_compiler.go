package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Each frontend accepts a documented subset and emits VM instructions directly.
// No eval, shell, host callbacks, dynamic calls or source expansion.
type vmToken struct {
	s    string
	line int
}
type vmParser struct {
	lang       string
	tokens     []vmToken
	at, level  int
	code, pool []byte
	variables  map[string]int
	constants  map[string]int
	input      bool
}

var lexeme = regexp.MustCompile("^(?:[A-Za-z_][A-Za-z_0-9]*|[0-9]+|\"(?:[^\"\\\\]|\\\\.)*\"|==|!=|<=|>=|\\+=|-=|\\+\\+|--|::|[-+*/%(){}.,;:=<>])")
var identifier = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*$")
var defineLine = regexp.MustCompile("^#define[ \\t]+([A-Za-z_][A-Za-z_0-9]*)[ \\t]+([0-9]+)$")
var includeLine = regexp.MustCompile("^#include[ \\t]*<([A-Za-z0-9_.\\-/]+)>$")

type syntaxProblem string

func (c *vmParser) fail(msg string, args ...any) {
	line := 1
	if len(c.tokens) > 0 {
		line = c.tokens[min(c.at, len(c.tokens)-1)].line
	}
	panic(syntaxProblem(fmt.Sprintf("line %d: %s", line, fmt.Sprintf(msg, args...))))
}
func (c *vmParser) lex(source string, headers map[string][]byte) {
	py := c.lang == "python"
	indents := []int{0}
	needIndent := false
	lines := strings.Split(source, "\n")
	for i, raw := range lines {
		emit := func(s string) { c.tokens = append(c.tokens, vmToken{s, i + 1}) }
		bad := func(msg string) { panic(syntaxProblem(fmt.Sprintf("line %d: %s", i+1, msg))) }
		text := strings.TrimSpace(raw)
		if text == "" || py && strings.HasPrefix(text, "#") || !py && strings.HasPrefix(text, "//") {
			continue
		}
		if !py && c.lang != "cs" && strings.HasPrefix(text, "#") {
			m := includeLine.FindStringSubmatch(text)
			if m == nil || !safeName(m[1]) || headers[m[1]] == nil {
				bad("unknown #include, use an installed SDK header")
			}
			if m[1] == "freslest.h" || m[1] == "freslest.hpp" {
				if (m[1] == "freslest.h") != (c.lang == "c") {
					bad("wrong SDK header for language")
				}
				emit("SDK")
				continue
			}
			for _, line := range strings.Split(string(headers[m[1]]), "\n") {
				line = strings.TrimSpace(line)
				if line == "" || strings.HasPrefix(line, "//") || line == "#pragma once" {
					continue
				}
				def := defineLine.FindStringSubmatch(line)
				if def == nil {
					bad("VM libraries support only integer #define constants")
				}
				val, err := strconv.ParseInt(def[2], 10, 32)
				if err != nil {
					bad("constant out of range")
				}
				if _, ok := c.constants[def[1]]; ok {
					bad("duplicate constant")
				}
				c.constants[def[1]] = int(val)
			}
			continue
		}
		if py {
			if strings.Contains(raw, "\t") {
				bad("use spaces for Python indentation")
			}
			n := len(raw) - len(strings.TrimLeft(raw, " "))
			curr := indents[len(indents)-1]
			if needIndent {
				if n <= curr {
					bad("expected indented block")
				}
				indents = append(indents, n)
				emit("{")
			} else {
				for n < indents[len(indents)-1] {
					emit("}")
					indents = indents[:len(indents)-1]
				}
				if n != indents[len(indents)-1] {
					bad("unexpected indentation")
				}
			}
		}
		for text != "" {
			if py && text[0] == '#' || !py && strings.HasPrefix(text, "//") {
				break
			}
			t := lexeme.FindString(text)
			if t == "" || py && (t == "{" || t == "}" || t == ";" || t == "++" || t == "--" || t == "/") {
				bad("unsupported token near " + text[:min(len(text), 20)])
			}
			if !py && t == "SDK" {
				bad("use #include <freslest.h> or <freslest.hpp>")
			}
			emit(t)
			text = strings.TrimLeft(text[len(t):], " \t")
		}
		if py {
			needIndent = c.tokens[len(c.tokens)-1].s == ":"
			if !needIndent {
				emit(";")
			}
		}
	}
	if needIndent {
		panic(syntaxProblem("missing Python block"))
	}
	for j := 1; j < len(indents); j++ {
		c.tokens = append(c.tokens, vmToken{"}", len(lines)})
	}
	c.tokens = append(c.tokens, vmToken{"<eof>", len(lines)})
}
func (c *vmParser) peek() string { return c.tokens[c.at].s }
func (c *vmParser) take(t string) bool {
	if c.peek() != t {
		return false
	}
	c.at++
	return true
}
func (c *vmParser) want(ts ...string) {
	for _, t := range ts {
		if !c.take(t) {
			c.fail("expected %q, found %q", t, c.peek())
		}
	}
}
func (c *vmParser) emit(op byte, arg int) int {
	at := len(c.code) / 5
	if at >= 512 {
		c.fail("more than 512 instructions")
	}
	c.code = le.AppendUint32(append(c.code, op), uint32(arg))
	return at
}
func (c *vmParser) fix(idx int) { le.PutUint32(c.code[idx*5+1:], uint32(len(c.code)/5)) }
func (c *vmParser) callName() string {
	switch c.lang {
	case "cpp":
		c.want("Freslest", "::")
	case "python":
		c.want("freslest", ".")
	case "cs":
		c.want("UI", ".")
	}
	name := c.peek()
	if !identifier.MatchString(name) {
		c.fail("expected SDK method")
	}
	c.at++
	if c.lang == "c" {
		if !strings.HasPrefix(name, "freslest_") {
			c.fail("expected freslest_ function")
		}
		name = strings.TrimPrefix(name, "freslest_")
	}
	if c.lang == "cs" {
		if name[0] < 'A' || name[0] > 'Z' {
			c.fail("C# methods start with an uppercase letter")
		}
		name = strings.ToLower(name[:1]) + name[1:]
	}
	c.want("(")
	return name
}
func (c *vmParser) isCall() bool {
	s := c.peek()
	switch c.lang {
	case "cpp":
		return s == "Freslest"
	case "c":
		return strings.HasPrefix(s, "freslest_")
	case "cs":
		return s == "UI"
	default:
		return s == "freslest"
	}
}

var binaryOps = map[string]struct {
	op   byte
	prec int
}{
	"==": {equal, 1}, "!=": {unequal, 1}, "<": {less, 2}, "<=": {lessEqual, 2}, ">": {greater, 2}, ">=": {greaterEqual, 2},
	"+": {add, 3}, "-": {subtract, 3}, "*": {multiply, 4}, "/": {divide, 4}, "%": {modulo, 4},
}

func (c *vmParser) enter() {
	c.level++
	if c.level > 64 {
		c.fail("expression or block too deep")
	}
}
func (c *vmParser) expr(prec int) {
	c.enter()
	defer func() { c.level-- }()
	t := c.peek()
	if c.take("(") {
		c.expr(1)
		c.want(")")
	} else if c.take("-") {
		c.emit(push, 0)
		c.expr(5)
		c.emit(subtract, 0)
	} else if c.isCall() {
		name := c.callName()
		c.want(")")
		switch name {
		case "key":
			if !c.input {
				c.fail("key requires input permission in fpm.json")
			}
			c.emit(readKey, 0)
		case "ticks":
			c.emit(ticks, 0)
		default:
			c.fail("unsupported expression call %q", name)
		}
	} else if slot, ok := c.variables[t]; ok {
		c.at++
		c.emit(loadVar, slot)
	} else if value, ok := c.constants[t]; ok {
		c.at++
		c.emit(push, value)
	} else if t == "true" && c.lang != "python" || t == "True" && c.lang == "python" {
		c.at++
		c.emit(push, 1)
	} else if t == "false" && c.lang != "python" || t == "False" && c.lang == "python" {
		c.at++
		c.emit(push, 0)
	} else {
		x, err := strconv.ParseInt(t, 10, 32)
		if err != nil || (len(t) > 1 && t[0] == '0') {
			c.fail("unknown variable or invalid integer %q", t)
		}
		c.at++
		c.emit(push, int(x))
	}
	for {
		b, ok := binaryOps[c.peek()]
		if !ok || b.prec < prec {
			break
		}
		c.at++
		c.expr(b.prec + 1)
		c.emit(b.op, 0)
	}
}
func (c *vmParser) block() {
	c.enter()
	defer func() { c.level-- }()
	c.want("{")
	for !c.take("}") {
		c.statement()
	}
}
func (c *vmParser) statement() {
	py := c.lang == "python"
	if c.peek() == "if" || c.peek() == "while" {
		loop := c.peek() == "while"
		c.at++
		start := len(c.code) / 5
		if !py {
			c.want("(")
		}
		c.expr(1)
		if py {
			c.want(":")
		} else {
			c.want(")")
		}
		skip := c.emit(jumpZero, 0)
		c.block()
		if loop {
			c.emit(jump, start)
		} else if c.take("else") {
			end := c.emit(jump, 0)
			c.fix(skip)
			skip = end
			if py {
				c.want(":")
			}
			c.block()
		}
		c.fix(skip)
		return
	}
	if c.isCall() {
		name := c.callName()
		switch name {
		case "print":
			if strings.HasPrefix(c.peek(), "\"") {
				str, err := strconv.Unquote(c.peek())
				if err != nil || len(str) > 45 || !utf8.ValidString(str) || strings.IndexFunc(str, func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
					c.fail("use a printable string up to 45 UTF-8 bytes")
				}
				c.at++
				c.emit(writeText, len(c.pool))
				c.pool = append(append(c.pool, str...), 0)
			} else {
				if c.lang == "c" {
					c.fail("use freslest_number for integers")
				}
				c.expr(1)
				c.emit(writeNumber, 0)
			}
		case "number":
			c.expr(1)
			c.emit(writeNumber, 0)
		case "clear":
			c.emit(clearScreen, 0)
		case "delay":
			c.expr(1)
			c.emit(sleepMS, 0)
		case "rect":
			for i := 0; i < 5; i++ {
				if i > 0 {
					c.want(",")
				}
				c.expr(1)
			}
			c.emit(rectangle, 0)
		default:
			c.fail("unsupported SDK call %q", name)
		}
		c.want(")", ";")
		return
	}
	decl := !py && c.take("int")
	name := c.peek()
	if !identifier.MatchString(name) || strings.Contains(" if else while for return int def class true false True False import using void break continue ", " "+name+" ") {
		c.fail("invalid statement %q", name)
	}
	c.at++
	slot, exists := c.variables[name]
	if _, fixed := c.constants[name]; fixed {
		c.fail("cannot assign constant")
	}
	if !py && exists == decl {
		c.fail("variable %q undeclared or redeclared", name)
	}
	if !exists {
		if len(c.variables) >= 32 {
			c.fail("too many variables")
		}
		slot = len(c.variables)
	}
	if c.take("=") {
		c.expr(1)
	} else {
		if !exists {
			c.fail("initialize variables with =")
		}
		c.emit(loadVar, slot)
		op := c.peek()
		if op != "++" && op != "--" && op != "+=" && op != "-=" {
			c.fail("expected assignment")
		}
		c.at++
		if op == "++" || op == "--" {
			c.emit(push, 1)
		} else {
			c.expr(1)
		}
		if op[0] == '+' {
			c.emit(add, 0)
		} else {
			c.emit(subtract, 0)
		}
	}
	c.variables[name] = slot
	c.emit(storeVar, slot)
	c.want(";")
}
func compileApp(p project, src []byte, headers map[string][]byte) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			if s, ok := r.(syntaxProblem); ok {
				err = fmt.Errorf("%s: %s", p.Build.Source, s)
				out = nil
			} else {
				panic(r)
			}
		}
	}()
	if !utf8.Valid(src) {
		return nil, fmt.Errorf("expected UTF-8 source")
	}
	c := vmParser{lang: languages[p.lang()], variables: map[string]int{}, constants: map[string]int{}, input: len(p.Permissions) == 2}
	c.lex(string(src), headers)
	switch c.lang {
	case "c", "cpp":
		c.want("SDK", "void", "app_main", "(")
		c.take("void")
		c.want(")")
	case "cs":
		c.want("using", "Freslest", ";")
		c.take("public")
		c.want("class", "App", "{", "public", "static", "void", "Main", "(", ")")
	case "python":
		c.want("import", "freslest", ";", "def", "main", "(", ")", ":")
	}
	c.block()
	if c.lang == "cs" {
		c.want("}")
	}
	c.want("<eof>")
	c.emit(halt, 0)
	out = encodeApp(p, c.code, c.pool)
	_, err = parseApp(out)
	return out, err
}

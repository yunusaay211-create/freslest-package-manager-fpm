package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	vmHeader = 208
	vmLimit  = 4096
	vmSDK    = "freslest-vm"
	vmTool   = "fpm-vm-1/0.2.0"
)
const (
	halt byte = iota
	push
	loadVar
	storeVar
	add
	subtract
	multiply
	divide
	modulo
	equal
	unequal
	less
	lessEqual
	greater
	greaterEqual
	jump
	jumpZero
	writeText
	writeNumber
	clearScreen
	readKey
	sleepMS
	rectangle
	ticks
)

var languages = []string{"c", "cpp", "cs", "python"}
var entryFiles = []string{"src/main.c", "src/main.cpp", "src/Main.cs", "src/main.py"}
var le = binary.LittleEndian

func (p project) lang() int {
	return slices.Index(languages, strings.TrimPrefix(p.Build.Standard, "fvm1-"))
}
func (p project) validateVM() error {
	i := p.lang()
	if p.ABI != 2 || p.Entry != "main" || p.Target != "esp32s3" || p.Minimum != "1.5.4" || i < 0 || p.Build.Standard != "fvm1-"+languages[i] || p.Build.Source != entryFiles[i] {
		return fmt.Errorf("expected ESP32-S3 VM1, ABI 2, 1.5.4 and the matching language entry")
	}
	if !safeName(p.Build.Output) || strings.ContainsAny(p.Build.Output, "./") || len(p.Build.Output) > 48 {
		return fmt.Errorf("invalid build.output")
	}
	if !slices.Equal(p.Targets, []string{"internal", "sd", "usb"}) || !slices.Equal(p.Screens, []string{"ILI9488", "ILI9341", "VGA"}) || (!slices.Equal(p.Permissions, []string{"graphics"}) && !slices.Equal(p.Permissions, []string{"graphics", "input"})) {
		return fmt.Errorf("VM1 permits graphics and optional input only, on all displays and volumes")
	}
	if p.Icon != "" || p.Asset != "" || p.Notes != "" || len(p.Screenshots) > 0 {
		return fmt.Errorf("VM1 does not support extra assets or notes")
	}
	if p.Dependencies[vmSDK] != release {
		return fmt.Errorf("%s %s is required", vmSDK, release)
	}
	return validRequirements(p.Dependencies)
}
func vmProject(lang int) project {
	p := project{app: app{Version: 1, Category: 2, Entry: "main", Target: "esp32s3", ABI: 2, Minimum: "1.5.4", Targets: []string{"internal", "sd", "usb"}}, Screens: []string{"ILI9488", "ILI9341", "VGA"}, Permissions: []string{"graphics"}, Dependencies: map[string]string{vmSDK: release}}
	p.Build.Source = entryFiles[lang]
	p.Build.Standard = "fvm1-" + languages[lang]
	return p
}
func encodeApp(p project, code, pool []byte) []byte {
	b := make([]byte, vmHeader)
	copy(b, []byte{'F', 'P', 'M', '1', 2, 9, 1, 1, byte(p.lang()), byte(p.Category)})
	if slices.Contains(p.Permissions, "input") {
		b[7] |= 2
	}
	le.PutUint16(b[10:], uint16(len(code)/5))
	le.PutUint32(b[12:], uint32(p.Version))
	copy(b[16:41], p.ID)
	copy(b[41:76], p.Name)
	copy(b[76:106], p.Developer)
	copy(b[106:203], p.Description)
	copy(b[203:], []byte{1, 5, 4})
	b = append(b, code...)
	b = append(b, pool...)
	sum := sha256.Sum256(b)
	return append(b, sum[:]...)
}
func parseApp(b []byte) (project, error) {
	var p project
	if len(b) > vmLimit || len(b) < vmHeader+37 || !bytes.Equal(b[:7], []byte{'F', 'P', 'M', '1', 2, 9, 1}) || b[8] >= 4 || (b[7] != 1 && b[7] != 3) || !bytes.Equal(b[203:208], []byte{1, 5, 4, 0, 0}) {
		return p, fmt.Errorf("invalid FPM1 size, format, chip, OS, permission or ABI")
	}
	n := int(le.Uint16(b[10:]))
	if n == 0 || n > 512 || vmHeader+n*5+32 > len(b) {
		return p, fmt.Errorf("invalid instruction count")
	}
	sum := sha256.Sum256(b[:len(b)-32])
	if !bytes.Equal(sum[:], b[len(b)-32:]) {
		return p, fmt.Errorf("FPM SHA-256 mismatch")
	}
	p = vmProject(int(b[8]))
	if b[7]&2 != 0 {
		p.Permissions = append(p.Permissions, "input")
	}
	p.Version = int(le.Uint32(b[12:]))
	p.Category = int(b[9])
	for _, f := range []struct {
		v    *string
		a, z int
	}{{&p.ID, 16, 41}, {&p.Name, 41, 76}, {&p.Developer, 76, 106}, {&p.Description, 106, 203}} {
		raw := b[f.a:f.z]
		*f.v = string(bytes.TrimRight(raw, "\x00"))
		if len(*f.v) >= len(raw) {
			return p, fmt.Errorf("unterminated manifest field")
		}
	}
	p.Build.Output = p.ID
	if err := p.validate(); err != nil {
		return p, err
	}
	pool := b[vmHeader+n*5 : len(b)-32]
	depth, pos := 0, 0
	starts := make([]bool, n)
	for i := 0; i < n; i++ {
		starts[i] = depth == 0
		k := vmHeader + i*5
		op, arg := b[k], le.Uint32(b[k+1:])
		bad := func() error { return fmt.Errorf("invalid VM instruction %d (opcode %d)", i, op) }
		if op > ticks || (op == readKey && b[7]&2 == 0) || (op == storeVar || op == loadVar) && arg >= 32 || (op == jump || op == jumpZero) && arg >= uint32(n) || (arg != 0 && op != push && op != loadVar && op != storeVar && op != jump && op != jumpZero && op != writeText) {
			return p, bad()
		}
		switch op {
		case writeText:
			if int(arg) != pos || pos >= len(pool) {
				return p, bad()
			}
			size := bytes.IndexByte(pool[pos:], 0)
			if size < 0 || size > 45 || !utf8.Valid(pool[pos:pos+size]) || bytes.IndexFunc(pool[pos:pos+size], func(r rune) bool { return r < 32 || r == 127 }) >= 0 {
				return p, bad()
			}
			pos += size + 1
		case push, loadVar, readKey, ticks:
			depth++
		case storeVar, writeNumber, jumpZero, sleepMS:
			depth--
		case rectangle:
			depth -= 5
		}
		if op >= add && op <= greaterEqual {
			if depth < 2 {
				return p, bad()
			}
			depth--
		}
		if depth < 0 || depth > 16 || (depth != 0 && (op == jump || op == jumpZero || op == halt)) {
			return p, bad()
		}
	}
	for i := 0; i < n; i++ {
		k := vmHeader + i*5
		if (b[k] == jump || b[k] == jumpZero) && !starts[le.Uint32(b[k+1:])] {
			return p, fmt.Errorf("jump into expression")
		}
	}
	if b[vmHeader+5*(n-1)] != halt || pos != len(pool) {
		return p, fmt.Errorf("invalid literal pool or missing halt")
	}
	return p, nil
}

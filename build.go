package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"debug/elf"
	"encoding/binary"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type compiler struct{ path, release string }

func findCompiler() (compiler, error) {
	name := os.Getenv("FPM_CXX")
	if name == "" {
		name = "xtensa-esp32s3-elf-g++"
	}
	path, err := exec.LookPath(name)
	if err != nil {
		return compiler{}, fmt.Errorf("cannot find %s. Activate the ESP-IDF 5.4.4 ESP32-S3 environment or set FPM_CXX", name)
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return compiler{}, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	defer cancel()
	ask := func(flag string) string {
		data, err := exec.CommandContext(ctx, path, flag).Output()
		if err != nil {
			return ""
		}
		return strings.TrimSpace(string(data))
	}
	machine := ask("-dumpmachine")
	if machine != "xtensa-esp32s3-elf" && !(machine == "xtensa-esp-elf" && ask("-print-multi-directory") == "esp32s3") {
		return compiler{}, fmt.Errorf("wrong target (%s), expected Espressif ESP32-S3 Xtensa g++", machine)
	}
	release := ask("-dumpfullversion")
	if release == "" {
		return compiler{}, fmt.Errorf("could not read compiler version")
	}
	return compiler{path, release}, nil
}

func sources() (map[string][]byte, error) {
	files := map[string][]byte{}
	total := 0
	err := filepath.WalkDir("src", func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		name := filepath.ToSlash(path)
		if !safeName(name) || e.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("unsafe source path: %s", name)
		}
		if e.IsDir() {
			return nil
		}
		if name != "src/main.cpp" && !header(name) {
			return fmt.Errorf("unsupported source %s, ABI 1 uses src/main.cpp and .h/.hpp headers", name)
		}
		b, err := readSmall(path, MiB)
		if err != nil {
			return err
		}
		total += len(b)
		if total > 4*MiB || len(files) >= 128 {
			return fmt.Errorf("source limit is 128 files / 4 MiB")
		}
		files[name] = b
		return nil
	})
	if err == nil && len(files["src/main.cpp"]) == 0 {
		err = fmt.Errorf("missing or empty src/main.cpp")
	}
	return files, err
}

type receipt struct {
	Inputs   string `json:"inputs"`
	Object   string `json:"object"`
	Compiler string `json:"compiler"`
}

const objectPath = ".fpm/build/card.o"
const receiptPath = ".fpm/build/receipt.json"

func inputs(p project, all catalog) (map[string][]byte, string, error) {
	s, err := locked(p.Dependencies, all)
	if err != nil {
		return nil, "", fmt.Errorf("%w (install dependencies first)", err)
	}
	headers, err := s.headers()
	if err != nil {
		return nil, "", err
	}
	if err = verifyHeaders(headers); err != nil {
		return nil, "", err
	}
	files, err := sources()
	if err != nil {
		return nil, "", err
	}
	for path, b := range headers {
		files["include/"+path] = b
	}
	h := sha256.New()
	fmt.Fprintln(h, release)
	h.Write(formatted(p))
	h.Write(formatted(s.lock(p.Dependencies)))
	for _, path := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(h, "%s %s\n", path, hash(files[path]))
	}
	return files, fmt.Sprintf("%x", h.Sum(nil)), nil
}

// Build in a fresh tree. No project hooks, linker scripts, host binaries or
// downloaded build commands are ever invoked.
func compile(c compiler, files map[string][]byte) ([]byte, error) {
	root, err := os.MkdirTemp("", "fpm-build-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(root)
	for name, b := range files {
		if err = save(filepath.Join(root, name), b); err != nil {
			return nil, err
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, c.path, "-std=gnu++17", "-Os", "-fno-exceptions", "-fno-rtti", "-Werror=date-time", "-Wall", "-Wextra", "-fmax-errors=4", "-Iinclude", "-c", "src/main.cpp", "-o", "card.o")
	cmd.Dir = root
	cmd.Stderr = os.Stderr
	if err = cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("ESP32-S3 compile: %w", err)
	}
	return readSmall(filepath.Join(root, "card.o"), MiB)
}
func extractCard(obj []byte) ([]string, error) {
	file, err := elf.NewFile(bytes.NewReader(obj))
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if file.Class != elf.ELFCLASS32 || file.Machine != elf.EM_XTENSA || file.Data != elf.ELFDATA2LSB || file.Type != elf.ET_REL {
		return nil, fmt.Errorf("expected a little-endian Xtensa ELF32 object")
	}
	index := -1
	for i, s := range file.Sections {
		if s.Name == ".fpm.card" {
			if index >= 0 || s.Type != elf.SHT_PROGBITS || s.Size != 1048 || s.Flags != elf.SHF_ALLOC {
				return nil, fmt.Errorf("invalid or duplicate frestore::Card section")
			}
			index = i
		} else if s.Flags&elf.SHF_ALLOC != 0 && s.Size != 0 {
			return nil, fmt.Errorf("unexpected runtime section %s: ABI 1 accepts constexpr card data only", s.Name)
		}
	}
	if index < 0 {
		return nil, fmt.Errorf("missing FRESLEST_CARD(make_card())")
	}
	for _, s := range file.Sections {
		if (s.Type == elf.SHT_RELA || s.Type == elf.SHT_REL) && int(s.Info) == index {
			return nil, fmt.Errorf("unresolved references in card")
		}
	}
	data, err := file.Sections[index].Data()
	if err != nil {
		return nil, err
	}
	// Mirrored by static_assert in freslest/card.hpp and tests/os_parser.cpp.
	count := binary.LittleEndian.Uint32(data[100:])
	if count == 0 || count > 20 {
		return nil, fmt.Errorf("card must contain 1..20 lines")
	}
	lines := make([]string, count)
	for i := range lines {
		start := 126 + i*46
		row := data[start : start+46]
		n := bytes.IndexByte(row, 0)
		if n < 0 || !ascii(string(row[:n]), 45) {
			return nil, fmt.Errorf("invalid card line %d", i+1)
		}
		lines[i] = string(row[:n])
	}
	return lines, nil
}
func build(p project, all catalog, action string) ([]string, error) {
	files, key, err := inputs(p, all)
	if err != nil {
		return nil, err
	}
	if err = noLinks(receiptPath); err != nil {
		return nil, err
	}
	if action == "pack" || action == "publish" {
		var r receipt
		raw, err := readSmall(receiptPath, 2048)
		if err != nil || decode(raw, &r) != nil || r.Inputs != key {
			return nil, fmt.Errorf("missing or stale build, run fpm build first")
		}
		obj, err := readSmall(objectPath, MiB)
		if err != nil || hash(obj) != r.Object {
			return nil, fmt.Errorf("object SHA-256 mismatch, run fpm build")
		}
		return extractCard(obj)
	}
	c, err := findCompiler()
	if err != nil {
		return nil, err
	}
	obj, err := compile(c, files)
	if err != nil {
		return nil, err
	}
	lines, err := extractCard(obj)
	if err != nil {
		return nil, err
	}
	if action == "build" {
		r := receipt{key, hash(obj), c.release}
		if err = save(objectPath, obj); err != nil {
			return nil, err
		}
		if err = save(receiptPath, formatted(r)); err != nil {
			return nil, err
		}
		fmt.Printf("ESP32-S3 GCC %s | %s | %d card lines\n", c.release, objectPath, len(lines))
	}
	return lines, nil
}

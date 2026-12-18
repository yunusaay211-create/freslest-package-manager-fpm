package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func fails(t *testing.T, err error, phrase string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), phrase) {
		t.Fatalf("expected %q error, got %v", phrase, err)
	}
}
func run(t *testing.T, args ...string) { t.Helper(); must(t, cli(args)) }
func contents(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	must(t, err)
	return b
}
func fresh(t *testing.T) project {
	t.Helper()
	dir := t.TempDir()
	t.Chdir(dir)
	t.Setenv("FPM_HOME", filepath.Join(dir, "cache"))
	run(t, "init", "my-app")
	t.Chdir("my-app")
	p, err := readProject()
	must(t, err)
	return p
}

func TestCLI(t *testing.T) {
	t.Setenv("FPM_HOME", t.TempDir())
	for _, args := range [][]string{{}, {"--version"}, {"--help"}, {"publish", "--help"}, {"search", "freslest"}, {"search"}} {
		run(t, args...)
	}
	for _, args := range [][]string{{"wrong"}, {"init"}, {"init", "../app"}, {"init", "nul"}, {"list", "extra"}, {"import", "path"}} {
		if cli(args) == nil {
			t.Fatalf("accepted %q", args)
		}
	}
	fresh(t)
	run(t, "init", "another")
	fails(t, cli([]string{"init", "another"}), "new directory")
	run(t, "install")
	run(t, "add", "freslest-text")
	run(t, "list")
	if !strings.Contains(string(contents(t, lockName)), "freslest-text") {
		t.Fatal("add was lost")
	}
	run(t, "remove", "freslest-text")
	fails(t, cli([]string{"remove", sdk}), "required")
	fails(t, cli([]string{"add", "missing"}), "unknown")
	run(t, "update")
}
func TestManifest(t *testing.T) {
	p := fresh(t)
	for name, modify := range map[string]func(*project){
		"id":           func(p *project) { p.ID = "../escape" },
		"developer":    func(p *project) { p.Developer = "" },
		"description":  func(p *project) { p.Description = "a\nb" },
		"name":         func(p *project) { p.Name = "Türkçe" },
		"version":      func(p *project) { p.Version = 1000000 },
		"category":     func(p *project) { p.Category = 5 },
		"abi":          func(p *project) { p.ABI = 2 },
		"target":       func(p *project) { p.Target = "esp32" },
		"entry":        func(p *project) { p.Entry = "native" },
		"min_os":       func(p *project) { p.Minimum = "1.04.0" },
		"old":          func(p *project) { p.Minimum = "1.4.9" },
		"targets":      func(p *project) { p.Targets = []string{"sd", "sd"} },
		"screens":      func(p *project) { p.Screens = []string{"VGA"} },
		"permissions":  func(p *project) { p.Permissions = []string{"gpio"} },
		"build":        func(p *project) { p.Build.Source = "../other.cpp" },
		"dependencies": func(p *project) { p.Dependencies = nil },
	} {
		other := p
		modify(&other)
		if other.validate() == nil {
			t.Errorf("accepted invalid %s", name)
		}
	}
	for _, raw := range []string{`{"name":"a","name":"b"}`, `{"name":"a","Name":"b"}`, `{"id":"a","id":null}`, `{"id":"a"}{}`, `{"abi":null}`, `{"script":"do something"}`} {
		var q project
		if decode([]byte(raw), &q) == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}
func TestImagesAndAssets(t *testing.T) {
	p := fresh(t)
	p.Icon = "assets/icon.png"
	var buf bytes.Buffer
	must(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 2, 2))))
	must(t, save(p.Icon, buf.Bytes()))
	files, err := resources(p)
	must(t, err)
	if len(files) != 1 {
		t.Fatal("missing icon")
	}
	must(t, save(p.Icon, append(buf.Bytes(), 0)))
	if _, err = resources(p); err == nil {
		t.Fatal("trailing PNG bytes accepted")
	}
	must(t, save(p.Icon, []byte("broken")))
	if _, err = resources(p); err == nil {
		t.Fatal("broken image accepted")
	}
	p.Icon = ""
	p.Asset = "assets/notes.dat"
	for _, data := range [][]byte{nil, []byte("\x7fELF"), []byte("MZ...")} {
		must(t, save(p.Asset, data))
		if _, err = resources(p); err == nil {
			t.Fatal("invalid binary accepted")
		}
	}
	must(t, save(p.Asset, make([]byte, 501*1024)))
	files, err = resources(p)
	must(t, err)
	_, err = assemble(p, []string{"hello"}, files)
	fails(t, err, "500 KiB")
	p.Targets = []string{"sd", "usb"}
	_, err = assemble(p, []string{"hello"}, files)
	must(t, err)
	p.Asset = "assets/../fpm.json"
	_, err = resources(p)
	fails(t, err, "under assets")
}
func TestOutputSymlink(t *testing.T) {
	fresh(t)
	outside := t.TempDir()
	if err := os.Symlink(outside, ".fpm"); err != nil {
		t.Skip(err)
	}
	fails(t, cli([]string{"install"}), "symlink")
	if _, err := os.Stat(filepath.Join(outside, "include")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("wrote outside project")
	}
}
func TestZipContract(t *testing.T) {
	p := fresh(t)
	makeBundle := func() bundle {
		b, err := assemble(p, []string{"Hello", ""}, map[string][]byte{})
		must(t, err)
		return b
	}
	b := makeBundle()
	if !bytes.Equal(b.data, makeBundle().data) {
		t.Fatal("ZIP is not reproducible")
	}
	zr, err := zip.NewReader(bytes.NewReader(b.data), int64(len(b.data)))
	must(t, err)
	members := map[string][]byte{}
	for _, file := range zr.File {
		r, err := file.Open()
		must(t, err)
		data, err := io.ReadAll(r)
		must(t, err)
		must(t, r.Close())
		members[file.Name] = data
	}
	var doc submission
	must(t, decode(members["manifest.json"], &doc))
	if len(members) != 3 || doc.Dependencies == nil || len(doc.Dependencies) != 0 || doc.Entry != "card" || string(members[doc.Asset]) != "Hello\n\n" {
		t.Fatal("ABI 1 mismatch")
	}
	for _, name := range []string{doc.Asset, "manifest.json"} {
		if !bytes.Contains(members["SHA256SUMS.txt"], []byte(hash(members[name])+"  "+name+"\n")) {
			t.Fatalf("missing checksum %s", name)
		}
	}
	must(t, b.save())
	must(t, b.verify())
	must(t, save(filepath.Join("dist", b.name), []byte("not a ZIP")))
	fails(t, b.verify(), "stale")
	for _, lines := range [][]string{nil, make([]string, 21), {strings.Repeat("x", 46)}, {"\n"}} {
		if _, err = assemble(p, lines, map[string][]byte{}); err == nil {
			t.Fatal("invalid lines accepted")
		}
	}
}
func TestCompilerTarget(t *testing.T) {
	fresh(t)
	t.Setenv("FPM_CXX", "g++")
	if _, err := findCompiler(); err == nil {
		t.Fatal("accepted host compiler")
	}
	if _, err := extractCard([]byte("broken")); err == nil {
		t.Fatal("invalid object accepted")
	}
}
func TestRealTarget(t *testing.T) {
	if os.Getenv("FPM_TEST_S3") != "1" {
		t.Skip("set FPM_TEST_S3=1 with an installed S3 toolchain")
	}
	fresh(t)
	run(t, "doctor")
	run(t, "install")
	run(t, "add", "freslest-text")
	path := "src/main.cpp"
	source := string(contents(t, path))
	source = "#include <freslest/text.hpp>\n" + strings.Replace(source, "return card;", `freslest::number(card, "Sum: ", 40 + 2); return card;`, 1)
	must(t, save(path, []byte(source)))
	run(t, "check")
	run(t, "build")
	object := contents(t, objectPath)
	lines, err := extractCard(object)
	must(t, err)
	if lines[4] != "Sum: 42" {
		t.Fatalf("not computed by C++: %q", lines)
	}
	run(t, "pack")
	must(t, save(objectPath, append(object, 1)))
	fails(t, cli([]string{"pack"}), "SHA-256")
	must(t, save(objectPath, object))
	must(t, save("src/greeting.hpp", []byte(`inline constexpr char greeting[] = "New!";`)))
	fails(t, cli([]string{"pack"}), "stale")
	must(t, save(path, []byte(source+"\nint runtime_function() { return 1; }\n")))
	fails(t, cli([]string{"build"}), "runtime section")
	must(t, save(path, []byte(strings.Replace(source, "card.line(greeting);", `card.line("1234567890123456789012345678901234567890123456");`, 1))))
	fails(t, cli([]string{"check"}), "compile")
}

package main

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFourLanguages(t *testing.T) {
	for _, lang := range languages {
		t.Run(lang, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "Örnek proje 1")
			must(t, os.Mkdir(dir, 0755))
			t.Setenv("FPM_HOME", filepath.Join(dir, "cache"))
			t.Chdir(dir)
			run(t, "init", "Sayac", "--lang", lang, "--counter")
			t.Chdir("Sayac")
			run(t, "install")
			run(t, "check")
			run(t, "build", "--offline", "--clean")
			path := "dist/Sayac.fpm"
			original := contents(t, path)
			run(t, "build", "--release")
			run(t, "verify", path)
			run(t, "run", "--keys", "1,1,3")
			if !bytes.Equal(original, contents(t, path)) {
				t.Fatal("unstable output")
			}
			run(t, "pack")
			run(t, "export", path, "--to", dir)
			if cli([]string{"export", path, "--to", dir}) == nil {
				t.Fatal("overwrote existing export")
			}
			p, err := readProject()
			must(t, err)
			must(t, os.WriteFile(p.Build.Source, []byte("invalid();"), 0644))
			fails(t, cli([]string{"build"}), "line")
			fails(t, cli([]string{"pack"}), "stale")
			if !bytes.Equal(original, contents(t, path)) || !strings.Contains(string(contents(t, "build-report.json")), "\"success\": false") {
				t.Fatal("failed build changed verified output or status")
			}
			run(t, "clean")
		})
	}
}
func TestRejectedVM(t *testing.T) {
	p := vmProject(3)
	p.ID = "app"
	p.Name = "App"
	p.Description = "App"
	p.Developer = "dev"
	p.Build.Output = "app"
	src := "import freslest\ndef main():\n    freslest.print(\"test\")\n"
	b, err := compileApp(p, []byte(src), nil)
	must(t, err)
	for _, i := range []int{0, 4, 5, 6, 7, 8, 9, 10, 40, 203, 207, 208, 209, 213} {
		copyB := bytes.Clone(b)
		copyB[i] = 255
		digest := sha256.Sum256(copyB[:len(copyB)-32])
		copy(copyB[len(copyB)-32:], digest[:])
		if _, e := parseApp(copyB); e == nil {
			t.Fatalf("accepted bad field %d", i)
		}
	}
	b[len(b)-1] ^= 1
	if _, e := parseApp(b); e == nil {
		t.Fatal("accepted bad digest")
	}
	for _, tail := range []string{"import machine", "x = freslest.key()", "freslest.flash(1)", "if True:", "x = 012", "x = notDeclared"} {
		if _, e := compileApp(p, []byte(src+"    "+tail+"\n"), nil); e == nil {
			t.Fatalf("accepted %s", tail)
		}
	}
	for _, code := range []string{"while True:\n        x = 1", "freslest.rect(0, 0, 900, 1, 0)", "freslest.delay(0)"} {
		raw, e := compileApp(p, []byte(src+"    "+code+"\n"), nil)
		must(t, e)
		if traceApp(raw, nil) == nil {
			t.Fatal("expected a runtime fault")
		}
	}
}
func TestColorLibrary(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("FPM_HOME", filepath.Join(dir, "cache"))
	t.Chdir(dir)
	run(t, "init", "Art", "--lang", "cpp")
	t.Chdir("Art")
	run(t, "add", "freslest-colors@^1.0.0")
	must(t, os.WriteFile("src/main.cpp", []byte("#include <freslest.hpp>\n#include <colors.h>\nvoid app_main(){ Freslest::rect(10,20,50,8,SKY); }"), 0644))
	run(t, "build", "--offline")
	run(t, "run")
	run(t, "remove", "freslest-colors")
	fails(t, cli([]string{"build"}), "include")
}
func FuzzAppVerify(f *testing.F) {
	f.Add([]byte("FPM1"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if _, err := parseApp(b); err == nil {
			_ = traceApp(b, nil)
		}
	})
}

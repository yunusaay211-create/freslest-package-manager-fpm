package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSemver(t *testing.T) {
	for _, tc := range []struct {
		v, r string
		want bool
	}{
		{"0.1.5", "^0.1.0", true}, {"0.2.0", "^0.1.0", false}, {"0.0.3", "^0.0.2", false},
		{"1.8.5", "^1.2.0", true}, {"2.0.0", "^1.2.0", false}, {"1.2.9", "~1.2.3", true},
		{"1.3.0", "~1.2.3", false}, {"1.2.3", ">=1.0.0 <2.0.0", true},
		{"1.2.3", ">1.0.0 <=1.2.2", false}, {"1.2.3", "=1.2.3", true}, {"1.2.3", "1.2.3", true},
		{"1.2.3", "*", true}, {"1.2.3", "01.2.3", false}, {"1.2.3", "", false},
	} {
		v, ok := parseVersion(tc.v)
		if !ok || matches(v, tc.r) != tc.want {
			t.Errorf("%s %s", tc.v, tc.r)
		}
	}
}
func TestTransitiveAndBacktracking(t *testing.T) {
	lib := func(name, v string, d map[string]string) *library {
		ver, _ := parseVersion(v)
		return &library{metadata: metadata{Name: name, Version: v, Dependencies: d}, ver: ver}
	}
	all := catalog{
		"base": {lib("base", "2.0.0", nil), lib("base", "1.0.0", nil)},
		"data": {lib("data", "1.1.0", map[string]string{"base": "^2.0.0"}), lib("data", "1.0.0", map[string]string{"base": "^1.0.0"})},
		"view": {lib("view", "1.0.0", map[string]string{"base": "^1.0.0"})},
	}
	s, err := resolve(map[string]string{"view": "*", "data": "*"}, all)
	must(t, err)
	if s["base"].Version != "1.0.0" || s["data"].Version != "1.0.0" {
		t.Fatal("incorrect dependency choice")
	}
	_, err = resolve(map[string]string{"view": "*", "data": "1.1.0"}, all)
	fails(t, err, "conflict")
	_, err = resolve(map[string]string{"unknown": "*"}, all)
	fails(t, err, "unknown")
	all["cycle"] = []*library{lib("cycle", "1.0.0", map[string]string{"cycle": "*"})}
	_, err = resolve(map[string]string{"cycle": "*"}, all)
	fails(t, err, "cycle")
}
func makeLib(t *testing.T, version string, dependencies map[string]string) []byte {
	meta := metadata{"local-tools", version, "helpers", dependencies}
	b, err := zipFiles(map[string][]byte{"package.json": formatted(meta), "include/local/tools.hpp": []byte("#pragma once\n")})
	must(t, err)
	return b
}
func TestLockAndOfflineCache(t *testing.T) {
	fresh(t)
	add := func(v, rule string) {
		raw := makeLib(t, v, map[string]string{sdk: rule})
		must(t, save("library.zip", raw))
		fails(t, importLibrary("library.zip", strings.Repeat("a", 64)), "SHA-256")
		run(t, "import", "library.zip", "--sha256", hash(raw))
		must(t, os.Remove("library.zip"))
	}
	add("1.0.0", "^0.1.0")
	run(t, "add", "local-tools@^1.0.0")
	old := contents(t, lockName)
	add("1.1.0", "^0.1.0")
	run(t, "install")
	if !bytes.Equal(old, contents(t, lockName)) {
		t.Fatal("install changed pinned versions")
	}
	run(t, "update")
	updated := contents(t, lockName)
	if !bytes.Contains(updated, []byte("1.1.0")) {
		t.Fatal("update did not select 1.1.0")
	}
	changed := bytes.Replace(updated, []byte("1.1.0"), []byte("1.0.0"), 1)
	must(t, save(lockName, changed))
	fails(t, cli([]string{"install"}), "SHA-256")
	must(t, save(lockName, updated))
	add("2.0.0", "^0.2.0")
	before := contents(t, manifestName)
	fails(t, cli([]string{"add", "local-tools@2.0.0"}), "conflict")
	if !bytes.Equal(contents(t, manifestName), before) || !bytes.Equal(contents(t, lockName), updated) {
		t.Fatal("failed resolution changed project")
	}
	must(t, save(".fpm/include/local/tools.hpp", []byte("modified")))
	fails(t, cli([]string{"list"}), "integrity")
	run(t, "install")
	run(t, "list")
	dir, err := cacheDir()
	must(t, err)
	paths, err := filepath.Glob(filepath.Join(dir, "*.zip"))
	must(t, err)
	must(t, save(paths[0], []byte("damaged archive")))
	if cli([]string{"install"}) == nil {
		t.Fatal("corrupt cache accepted")
	}
}
func TestArchiveSafety(t *testing.T) {
	fresh(t)
	for _, name := range []string{"../outside.h", "/include/a.hpp", "include/../../outside.h", "C:/bad.hpp", "include\\bad.h", "include/CON.h", "install.sh", "include/link.hpp", "include/x.HPP"} {
		var buf bytes.Buffer
		z := zip.NewWriter(&buf)
		h := &zip.FileHeader{Name: name}
		if name == "include/link.hpp" {
			h.SetMode(os.ModeSymlink | 0777)
		}
		w, err := z.CreateHeader(h)
		must(t, err)
		_, err = w.Write([]byte("ignored"))
		must(t, err)
		w, err = z.Create("package.json")
		must(t, err)
		_, err = w.Write(formatted(metadata{"lib", "1.0.0", "", map[string]string{}}))
		must(t, err)
		must(t, z.Close())
		if _, err = parseLibrary(buf.Bytes()); err == nil {
			t.Fatalf("accepted unsafe path %q", name)
		}
	}
	raw := makeLib(t, "1.0.0", map[string]string{})
	at := bytes.Index(raw, []byte("#pragma once"))
	raw[at] ^= 1
	_, err := parseLibrary(raw)
	fails(t, err, "damaged")
}
func TestCollidingHeaders(t *testing.T) {
	sel := selection{"a": &library{files: map[string][]byte{"include/x.h": {1}}}, "b": &library{files: map[string][]byte{"include/X.h": {2}}}}
	_, err := sel.headers()
	fails(t, err, "both")
}

package main

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

type metadata struct {
	Name         string            `json:"name"`
	Version      string            `json:"version"`
	Description  string            `json:"description"`
	Dependencies map[string]string `json:"dependencies"`
}
type library struct {
	metadata
	ver    version
	files  map[string][]byte
	digest string
}
type pin struct {
	Version string `json:"version"`
	SHA     string `json:"sha256"`
}
type lock struct {
	Toolchain    string            `json:"toolchain,omitempty"`
	Format       int               `json:"format"`
	Requirements map[string]string `json:"requirements"`
	Packages     map[string]pin    `json:"packages"`
}

func (s selection) lock(deps map[string]string) lock {
	l := lock{Format: 1, Requirements: deps, Packages: map[string]pin{}}
	if deps[vmSDK] != "" {
		l.Toolchain = vmTool
	}
	for k, p := range s {
		l.Packages[k] = pin{p.Version, p.digest}
	}
	return l
}
func cacheDir() (string, error) {
	if root := os.Getenv("FPM_HOME"); root != "" {
		if !filepath.IsAbs(root) {
			return "", fmt.Errorf("FPM_HOME must be absolute")
		}
		return filepath.Join(root, "registry"), nil
	}
	root, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, "freslest-fpm", "registry"), nil
}
func header(path string) bool {
	return strings.HasSuffix(path, ".hpp") || strings.HasSuffix(path, ".h")
}
func parseLibrary(raw []byte) (*library, error) {
	if len(raw) > 4*MiB {
		return nil, fmt.Errorf("library ZIP exceeds 4 MiB")
	}
	r, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return nil, err
	}
	if len(r.File) > 128 {
		return nil, fmt.Errorf("more than 128 library members")
	}
	files := map[string][]byte{}
	seen := map[string]bool{}
	remaining := int64(4 * MiB)
	for _, f := range r.File {
		name := strings.TrimSuffix(f.Name, "/")
		key := strings.ToLower(name)
		if !safeName(name) || seen[key] || f.Flags&1 != 0 || f.Mode()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("unsafe or duplicate library path %q", f.Name)
		}
		seen[key] = true
		if f.FileInfo().IsDir() && f.UncompressedSize64 == 0 {
			continue
		}
		if !f.Mode().IsRegular() || !(name == "package.json" || strings.HasPrefix(name, "include/") && header(name)) {
			return nil, fmt.Errorf("only package.json and include/*.h or *.hpp are allowed, found %q", name)
		}
		if f.Method != zip.Store && f.Method != zip.Deflate {
			return nil, fmt.Errorf("unsupported ZIP compression")
		}
		if f.UncompressedSize64 > uint64(remaining) {
			return nil, fmt.Errorf("expanded library exceeds 4 MiB")
		}
		reader, err := f.Open()
		if err != nil {
			return nil, err
		}
		b, err := io.ReadAll(io.LimitReader(reader, remaining+1))
		reader.Close()
		if err != nil || len(b) == 0 || int64(len(b)) > remaining || uint64(len(b)) != f.UncompressedSize64 {
			return nil, fmt.Errorf("damaged or empty member %s", name)
		}
		remaining -= int64(len(b))
		files[name] = b
	}
	p := &library{files: files, digest: hash(raw)}
	if err := decode(files["package.json"], &p.metadata); err != nil {
		return nil, fmt.Errorf("package.json: %w", err)
	}
	delete(files, "package.json")
	var ok bool
	p.ver, ok = parseVersion(p.Version)
	if !packageName.MatchString(p.Name) || !safeName(p.Name) || !ok || len(files) == 0 || !ascii(p.Description, 160) {
		return nil, fmt.Errorf("invalid library name, version, description or missing headers")
	}
	if err = validRequirements(p.Dependencies); err != nil {
		return nil, err
	}
	return p, nil
}
func importLibrary(path, digest string) error {
	raw, err := readSmall(path, 4*MiB)
	if err != nil {
		return err
	}
	if hash(raw) != strings.ToLower(digest) {
		return fmt.Errorf("SHA-256 mismatch for %s", path)
	}
	p, err := parseLibrary(raw)
	if err != nil {
		return err
	}
	if p.Name == sdk || p.Name == vmSDK || p.Name == "freslest-colors" || p.Name == "freslest-text" {
		return fmt.Errorf("bundled library names are reserved")
	}
	root, err := cacheDir()
	if err != nil {
		return err
	}
	target := filepath.Join(root, p.Name+"@"+p.Version+"-"+p.digest+".zip")
	previous, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, existing := range previous {
		if strings.HasPrefix(existing.Name(), p.Name+"@"+p.Version+"-") && existing.Name() != filepath.Base(target) {
			return fmt.Errorf("%s@%s already exists with a different digest", p.Name, p.Version)
		}
	}
	if err = save(target, raw); err != nil {
		return err
	}
	fmt.Printf("Cached %s@%s (%s)\n", p.Name, p.Version, p.digest)
	return nil
}
func registry() (catalog, error) {
	all := catalog{}
	names, err := shipped.ReadDir("registry")
	if err != nil {
		return nil, err
	}
	for _, name := range names {
		dir := "registry/" + name.Name() + "/"
		versions, err := shipped.ReadDir(strings.TrimSuffix(dir, "/"))
		if err != nil {
			return nil, err
		}
		for _, v := range versions {
			root := dir + v.Name()
			files := map[string][]byte{}
			err = fs.WalkDir(shipped, root, func(path string, e fs.DirEntry, err error) error {
				if err != nil || e.IsDir() {
					return err
				}
				data, err := shipped.ReadFile(path)
				files[strings.TrimPrefix(path, root+"/")] = data
				return err
			})
			if err != nil {
				return nil, err
			}
			raw, err := zipFiles(files)
			if err != nil {
				return nil, err
			}
			p, err := parseLibrary(raw)
			if err != nil {
				return nil, err
			}
			if p.Name != name.Name() || p.Version != v.Name() {
				return nil, fmt.Errorf("inconsistent built-in registry")
			}
			all[p.Name] = append(all[p.Name], p)
		}
	}
	root, err := cacheDir()
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	var size int64
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".zip") {
			continue
		}
		path := filepath.Join(root, entry.Name())
		raw, err := readSmall(path, 4*MiB)
		if err != nil {
			return nil, err
		}
		size += int64(len(raw))
		if size > 64*MiB {
			return nil, fmt.Errorf("local registry exceeds 64 MiB")
		}
		p, err := parseLibrary(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if entry.Name() != p.Name+"@"+p.Version+"-"+p.digest+".zip" || p.Name == sdk || p.Name == vmSDK || p.Name == "freslest-colors" || p.Name == "freslest-text" {
			return nil, fmt.Errorf("cache name or SHA-256 mismatch: %s", path)
		}
		for _, old := range all[p.Name] {
			if old.Version == p.Version {
				return nil, fmt.Errorf("duplicate version in cache: %s", path)
			}
		}
		all[p.Name] = append(all[p.Name], p)
	}
	for _, versions := range all {
		slices.SortFunc(versions, func(a, b *library) int { return slices.Compare(b.ver[:], a.ver[:]) })
	}
	return all, nil
}
func locked(deps map[string]string, all catalog) (selection, error) {
	raw, err := readSmall(lockName, 64*1024)
	if err != nil {
		return nil, err
	}
	var l lock
	if err = decode(raw, &l); err != nil {
		return nil, fmt.Errorf("invalid fpm.lock: %w", err)
	}
	if deps[vmSDK] != "" && l.Toolchain != vmTool {
		return nil, fmt.Errorf("toolchain mismatch: run fpm update after reviewing versions")
	}
	if l.Format != 1 || !maps.Equal(l.Requirements, deps) {
		return nil, fmt.Errorf("fpm.lock disagrees with fpm.json, run fpm update")
	}
	pinned := catalog{}
	for name, pin := range l.Packages {
		for _, p := range all[name] {
			if p.Version == pin.Version && p.digest == pin.SHA {
				pinned[name] = []*library{p}
			}
		}
		if len(pinned[name]) == 0 {
			return nil, fmt.Errorf("locked %s@%s missing or SHA-256 mismatch, restore the exact package", name, pin.Version)
		}
	}
	chosen, err := resolve(deps, pinned)
	if err != nil {
		return nil, err
	}
	if len(chosen) != len(l.Packages) {
		return nil, fmt.Errorf("unused entries in fpm.lock")
	}
	return chosen, nil
}

const includeRoot = ".fpm/include"

func (s selection) headers() (map[string][]byte, error) {
	result := map[string][]byte{}
	owner := map[string]string{}
	size := 0
	for _, name := range slices.Sorted(maps.Keys(s)) {
		for file, b := range s[name].files {
			key := strings.TrimPrefix(file, "include/")
			normalized := strings.ToLower(key)
			if old, exists := owner[normalized]; exists {
				return nil, fmt.Errorf("header %s supplied by both %s and %s", key, old, name)
			}
			owner[normalized] = name
			result[key] = b
			size += len(b)
			if size > 16*MiB {
				return nil, fmt.Errorf("selected headers exceed 16 MiB")
			}
		}
	}
	return result, nil
}
func verifyHeaders(files map[string][]byte) error {
	if err := noLinks(includeRoot); err != nil {
		return err
	}
	count := 0
	err := filepath.WalkDir(includeRoot, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			return nil
		}
		key := strings.TrimPrefix(filepath.ToSlash(path), includeRoot+"/")
		expected, ok := files[key]
		actual, err := readSmall(path, 4*MiB)
		if !ok || err != nil || !bytes.Equal(expected, actual) {
			return fmt.Errorf("integrity check failed for %s", key)
		}
		count++
		return nil
	})
	if err != nil {
		return fmt.Errorf("%w (run fpm install)", err)
	}
	if count != len(files) {
		return fmt.Errorf("headers missing, run fpm install")
	}
	return nil
}
func install(p project, all catalog, refresh, edit bool) error {
	var selected selection
	var err error
	if !refresh {
		selected, err = locked(p.Dependencies, all)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	if selected == nil {
		selected, err = resolve(p.Dependencies, all)
		if err != nil {
			return err
		}
	}
	files, err := selected.headers()
	if err != nil {
		return err
	}
	if err = noLinks(includeRoot); err != nil {
		return err
	}
	if err = os.MkdirAll(".fpm", 0755); err != nil {
		return err
	}
	stage, err := os.MkdirTemp(".fpm", "install-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	for path, b := range files {
		if err = save(filepath.Join(stage, "new", filepath.FromSlash(path)), b); err != nil {
			return err
		}
	}
	if err = noLinks(lockName); err != nil {
		return err
	}
	if edit {
		if err = noLinks(manifestName); err != nil {
			return err
		}
	}
	old := filepath.Join(stage, "old")
	err = os.Rename(includeRoot, old)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	restore := err == nil
	if err = os.Rename(filepath.Join(stage, "new"), includeRoot); err != nil {
		if restore {
			os.Rename(old, includeRoot)
		}
		return err
	}
	if err = save(lockName, formatted(selected.lock(p.Dependencies))); err != nil {
		return err
	}
	if edit {
		if err = save(manifestName, formatted(p)); err != nil {
			return err
		}
	}
	show(selected)
	return nil
}
func show(s selection) {
	for _, key := range slices.Sorted(maps.Keys(s)) {
		fmt.Printf("%s@%s  %s\n", key, s[key].Version, s[key].digest)
	}
}

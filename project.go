package main

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

//go:embed examples/hello-freslest/src examples/hello-freslest/fpm.json registry templates
var shipped embed.FS

const manifestName = "fpm.json"
const lockName = "fpm.lock"
const sdk = "freslest-sdk"
const maxManifest = 12288
const MiB = 1 << 20

type app struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Version     int      `json:"version"`
	Developer   string   `json:"developer"`
	Description string   `json:"description"`
	Category    int      `json:"category"`
	Entry       string   `json:"entry"`
	Target      string   `json:"target"`
	ABI         int      `json:"abi"`
	Minimum     string   `json:"min_os"`
	Targets     []string `json:"targets"`
	Notes       string   `json:"release_notes,omitempty"`
	Asset       string   `json:"asset,omitempty"`
	Icon        string   `json:"icon,omitempty"`
	Screenshots []string `json:"screenshots,omitempty"`
}
type project struct {
	app
	Screens     []string `json:"screens"`
	Permissions []string `json:"permissions"`
	Build       struct {
		Output   string `json:"output,omitempty"`
		Source   string `json:"source"`
		Standard string `json:"standard"`
	} `json:"build"`
	Dependencies map[string]string `json:"dependencies"`
}

var appID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,23}$`)
var minimumOS = regexp.MustCompile(`^(0|[1-9][0-9]{0,3})(\.(0|[1-9][0-9]{0,3})){1,2}$`)
var member = regexp.MustCompile(`^[a-zA-Z0-9_-][a-zA-Z0-9_./-]*$`)

func hash(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }
func formatted(v any) []byte {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		panic(err)
	}
	return append(data, '\n')
}

// Reject duplicate (including case aliases) and null fields before typed decoding.
// encoding/json normally silently accepts both.
func checkToken(d *json.Decoder, depth int) error {
	if depth > 16 {
		return fmt.Errorf("JSON nesting exceeds 16 levels")
	}
	tok, err := d.Token()
	if err != nil {
		return err
	}
	if tok == nil {
		return fmt.Errorf("null is not a valid field")
	}
	if tok != json.Delim('{') && tok != json.Delim('[') {
		return nil
	}
	seen := map[string]bool{}
	for d.More() {
		if tok == json.Delim('{') {
			t, err := d.Token()
			if err != nil {
				return err
			}
			key, ok := t.(string)
			if !ok {
				return fmt.Errorf("invalid JSON key")
			}
			lower := strings.ToLower(key)
			if seen[lower] {
				return fmt.Errorf("duplicate field %q", key)
			}
			seen[lower] = true
			if key != lower {
				return fmt.Errorf("use lowercase field %q", lower)
			}
		}
		if err := checkToken(d, depth+1); err != nil {
			return err
		}
	}
	_, err = d.Token()
	return err
}
func decode(data []byte, v any) error {
	if !utf8.Valid(data) {
		return fmt.Errorf("expected UTF-8 JSON")
	}
	d := json.NewDecoder(bytes.NewReader(data))
	if err := checkToken(d, 0); err != nil {
		return err
	}
	if _, err := d.Token(); err != io.EOF {
		return fmt.Errorf("trailing JSON data")
	}
	d = json.NewDecoder(bytes.NewReader(data))
	d.DisallowUnknownFields()
	return d.Decode(v)
}

func safeName(name string) bool {
	if len(name) > 200 || !member.MatchString(name) || !fs.ValidPath(name) || !filepath.IsLocal(filepath.FromSlash(name)) {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if strings.HasSuffix(part, ".") || strings.HasPrefix(part, ".") {
			return false
		}
		switch strings.ToLower(strings.Split(part, ".")[0]) {
		case "con", "prn", "aux", "nul", "com1", "com2", "com3", "com4", "com5", "com6", "com7", "com8", "com9", "lpt1", "lpt2", "lpt3", "lpt4", "lpt5", "lpt6", "lpt7", "lpt8", "lpt9":
			return false
		}
	}
	return true
}
func readSmall(path string, limit int64) ([]byte, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > limit {
		return nil, fmt.Errorf("%s: expected a regular file up to %d bytes", path, limit)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(data)) > limit {
		return nil, fmt.Errorf("file too large: %s", path)
	}
	return data, err
}
func noLinks(path string) error {
	for path != "." && path != filepath.Dir(path) {
		info, err := os.Lstat(path)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		if err == nil && info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("symlink forbidden: %s", path)
		}
		path = filepath.Dir(path)
	}
	return nil
}
func save(path string, data []byte) error {
	parent := filepath.Dir(path)
	if err := noLinks(path); err != nil {
		return err
	}
	if err := os.MkdirAll(parent, 0755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(parent, ".fpm-write-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(data)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}
func ascii(text string, max int) bool {
	return len(text) <= max && strings.IndexFunc(text, func(r rune) bool { return r < 32 || r > 126 }) < 0
}
func subset(items, allowed []string) bool {
	if len(items) == 0 {
		return false
	}
	for i, item := range items {
		if !slices.Contains(allowed, item) || slices.Contains(items[:i], item) {
			return false
		}
	}
	return true
}
func (p project) validate() error {
	if !appID.MatchString(p.ID) || !safeName(p.ID) {
		return fmt.Errorf("id: use 1-24 lowercase ASCII letters, digits or hyphens, with no leading hyphen or reserved name")
	}
	for _, f := range []struct {
		key, text string
		max       int
	}{{"name", p.Name, 34}, {"developer", p.Developer, 29}, {"description", p.Description, 96}} {
		if strings.TrimSpace(f.text) == "" || !ascii(f.text, f.max) {
			return fmt.Errorf("%s: use 1-%d printable ASCII characters", f.key, f.max)
		}
	}
	if !ascii(p.Notes, 512) {
		return fmt.Errorf("release_notes: use up to 512 printable ASCII characters")
	}
	if p.Version < 1 || p.Version > 999999 || p.Category < 1 || p.Category > 4 {
		return fmt.Errorf("version must be 1..999999 and category 1..4")
	}
	if p.Entry == "main" {
		return p.validateVM()
	}
	if p.Build.Output != "" {
		return fmt.Errorf("output is reserved for VM projects")
	}
	if p.Entry != "card" || p.Target != "esp32s3" || p.ABI != 1 {
		return fmt.Errorf("only entry card, target esp32s3 and abi 1 are supported")
	}
	if !minimumOS.MatchString(p.Minimum) {
		return fmt.Errorf("min_os: use 1.5 or 1.5.4 style numeric components")
	}
	osVersion := strings.Split(p.Minimum, ".")
	if len(osVersion) == 2 {
		osVersion = append(osVersion, "0")
	}
	v, _ := parseVersion(strings.Join(osVersion, "."))
	if v.less(version{1, 5, 0}) {
		return fmt.Errorf("min_os must be at least 1.5")
	}
	if !subset(p.Targets, []string{"internal", "sd", "usb"}) {
		return fmt.Errorf("targets: select internal, sd or usb without duplicates")
	}
	if len(p.Screens) != 3 || !subset(p.Screens, []string{"ILI9488", "ILI9341", "VGA"}) {
		return fmt.Errorf("card UI applies to all three screens: ILI9488, ILI9341, VGA")
	}
	if p.Permissions == nil || len(p.Permissions) != 0 {
		return fmt.Errorf("ABI 1 requires permissions: [] (no GPIO or device access)")
	}
	if p.Build.Standard != "gnu++17" || p.Build.Source != "src/main.cpp" {
		return fmt.Errorf("build: use src/main.cpp and gnu++17 for the card entry")
	}
	if p.Dependencies[sdk] == "" {
		return fmt.Errorf("dependencies must include %s", sdk)
	}
	return validRequirements(p.Dependencies)
}
func readProject() (project, error) {
	var p project
	raw, err := readSmall(manifestName, 64*1024)
	if err != nil {
		return p, fmt.Errorf("open a project containing fpm.json: %w", err)
	}
	if err = decode(raw, &p); err == nil {
		err = p.validate()
	}
	if err != nil {
		return p, fmt.Errorf("%s: %w", manifestName, err)
	}
	return p, nil
}

func initialize(name string) error {
	if !appID.MatchString(name) || !safeName(name) {
		return fmt.Errorf("use a portable app id such as my-app")
	}
	const sample = "examples/hello-freslest/"
	raw, _ := shipped.ReadFile(sample + manifestName)
	var p project
	if err := decode(raw, &p); err != nil {
		return err
	}
	p.ID = name
	p.Name = name
	p.Developer = name
	if err := p.validate(); err != nil {
		return err
	}
	if err := os.Mkdir(name, 0755); err != nil {
		return fmt.Errorf("choose a new directory: %w", err)
	}
	for _, path := range []string{"src/main.cpp", "src/greeting.hpp"} {
		content, err := shipped.ReadFile(sample + path)
		if err != nil {
			return err
		}
		if err = save(filepath.Join(name, path), content); err != nil {
			return err
		}
	}
	if err := save(filepath.Join(name, ".gitignore"), []byte(".fpm/\ndist/\n")); err != nil {
		return err
	}
	if err := save(filepath.Join(name, manifestName), formatted(p)); err != nil {
		return err
	}
	fmt.Printf("Created %s. Set developer and name in fpm.json, then run:\n  cd %s\n  fpm install\n  fpm build\n  fpm pack\n", name, name)
	return nil
}

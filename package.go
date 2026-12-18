package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type submission struct {
	app
	Lines        []string `json:"lines"`
	Dependencies []string `json:"dependencies"`
}
type bundle struct {
	name string
	data []byte
}

func zipFiles(files map[string][]byte) ([]byte, error) {
	var buffer bytes.Buffer
	z := zip.NewWriter(&buffer)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		if !safeName(name) {
			return nil, fmt.Errorf("invalid ZIP member %q", name)
		}
		hdr := &zip.FileHeader{Name: name, Method: zip.Store}
		hdr.SetModTime(time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC))
		writer, err := z.CreateHeader(hdr)
		if err != nil {
			return nil, err
		}
		if _, err = writer.Write(files[name]); err != nil {
			return nil, err
		}
	}
	if err := z.Close(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func validPNG(data []byte) bool {
	config, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Height <= 0 || config.Width <= 0 || config.Width > 2_000_000/config.Height {
		return false
	}
	r := bytes.NewReader(data)
	_, err = png.Decode(r)
	return err == nil && r.Len() == 0
}
func resources(p project) (map[string][]byte, error) {
	if len(p.Screenshots) > 4 {
		return nil, fmt.Errorf("up to four screenshots")
	}
	files := map[string][]byte{}
	seen := map[string]bool{}
	total := 0
	take := func(name string, picture bool) error {
		if !safeName(name) || !strings.HasPrefix(name, "assets/") || seen[strings.ToLower(name)] {
			return fmt.Errorf("use unique paths under assets/, got %q", name)
		}
		seen[strings.ToLower(name)] = true
		path := filepath.FromSlash(name)
		if err := noLinks(path); err != nil {
			return err
		}
		limit := int64(32 * MiB)
		ext := strings.ToLower(filepath.Ext(name))
		if picture {
			if ext != ".png" {
				return fmt.Errorf("%s: use PNG", name)
			}
			limit = 2 * MiB
		} else {
			switch ext {
			case ".json", ".elf", ".exe", ".o", ".a", ".zip", ".bin", ".uf2", ".hex", ".cpp", ".hpp", ".h", ".pem", ".key", ".sqlite", ".so", ".dll":
				return fmt.Errorf("cannot attach %s as a data asset", name)
			}
		}
		b, err := readSmall(path, limit)
		if err != nil {
			return err
		}
		if len(b) == 0 {
			return fmt.Errorf("%s is empty", name)
		}
		if picture && !validPNG(b) {
			return fmt.Errorf("%s: expected a valid PNG up to 2 megapixels", name)
		}
		if !picture && (bytes.HasPrefix(b, []byte("\x7fELF")) || bytes.HasPrefix(b, []byte("MZ")) || b[0] == 0xe9 && len(b) > 24 && b[1] > 0 && b[1] <= 16) {
			return fmt.Errorf("firmware and executable files are not card assets")
		}
		total += len(b)
		if total > 32*MiB {
			return fmt.Errorf("resources exceed store ZIP limit")
		}
		files[name] = b
		return nil
	}
	if p.Asset != "" {
		if err := take(p.Asset, false); err != nil {
			return nil, err
		}
	}
	if p.Icon != "" {
		if err := take(p.Icon, true); err != nil {
			return nil, err
		}
	}
	for _, name := range p.Screenshots {
		if err := take(name, true); err != nil {
			return nil, err
		}
	}
	return files, nil
}
func assemble(p project, lines []string, files map[string][]byte) (bundle, error) {
	if len(lines) == 0 || len(lines) > 20 {
		return bundle{}, fmt.Errorf("expected 1..20 lines")
	}
	for _, s := range lines {
		if !ascii(s, 45) {
			return bundle{}, fmt.Errorf("invalid card text")
		}
	}
	// Both stores emit asset_size:0 when no asset is supplied. The 1.5.4
	// catalog reader accepts only an omitted or positive size. Include a
	// portable text export so the entire catalog stays readable.
	if p.Asset == "" {
		p.Asset = "assets/card.txt"
		files[p.Asset] = []byte(strings.Join(lines, "\n") + "\n")
	}
	doc := submission{p.app, lines, []string{}}
	raw, err := json.Marshal(doc)
	if err != nil {
		return bundle{}, err
	}
	if len(raw) > maxManifest {
		return bundle{}, fmt.Errorf("manifest exceeds 12 KiB")
	}
	// Conservative upper bound for the server's signed JSON and ECDSA line.
	// The store adds a format, numeric target mask and optional asset digest.
	bound := len(raw) + 300
	if bound > 4096 {
		return bundle{}, fmt.Errorf("card may exceed signed 4096-byte limit")
	}
	if slices.Contains(p.Targets, "internal") && bound+len(files[p.Asset]) > 500*1024 {
		return bundle{}, fmt.Errorf("internal storage would exceed 500 KiB, reduce the data asset or select sd/usb")
	}
	files["manifest.json"] = raw
	var checks strings.Builder
	for _, name := range slices.Sorted(maps.Keys(files)) {
		fmt.Fprintf(&checks, "%s  %s\n", hash(files[name]), name)
	}
	files["SHA256SUMS.txt"] = []byte(checks.String())
	raw, err = zipFiles(files)
	if err != nil {
		return bundle{}, err
	}
	if len(raw) > 32*MiB {
		return bundle{}, fmt.Errorf("store ZIP limit is 32 MiB")
	}
	return bundle{fmt.Sprintf("%s-v%d.zip", p.ID, p.Version), raw}, nil
}
func (b bundle) save() error {
	path := filepath.Join("dist", b.name)
	if err := save(path, b.data); err != nil {
		return err
	}
	digest := hash(b.data)
	if err := save(path+".sha256", []byte(digest+"  "+b.name+"\n")); err != nil {
		return err
	}
	fmt.Printf("%s  %s  (%d bytes)\n", digest, path, len(b.data))
	return nil
}
func (b bundle) verify() error {
	path := filepath.Join("dist", b.name)
	if err := noLinks(path); err != nil {
		return err
	}
	existing, err := readSmall(path, 32*MiB)
	if err != nil || !bytes.Equal(existing, b.data) {
		return fmt.Errorf("package missing, damaged or stale, review inputs and run fpm pack")
	}
	sums, err := readSmall(path+".sha256", 1024)
	if err != nil || string(sums) != hash(b.data)+"  "+b.name+"\n" {
		return fmt.Errorf("invalid ZIP checksum file")
	}
	return nil
}

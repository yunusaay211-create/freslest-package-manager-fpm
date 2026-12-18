package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
)

func setupVM(action string, args []string) error {
	name, lang, example := "example", "", "hello"
	if action == "init" {
		if len(args) < 3 {
			return fmt.Errorf("usage: fpm init NAME --lang cpp|c|cs|python [--counter]")
		}
		name, args = args[0], args[1:]
		if args[len(args)-1] == "--counter" {
			example = "counter"
			args = args[:len(args)-1]
		}
	}
	if len(args) > 0 {
		if len(args) != 2 || args[0] != "--lang" || !slices.Contains(languages, args[1]) {
			return fmt.Errorf("expected --lang cpp|c|cs|python")
		}
		lang = args[1]
	}
	all, err := registry()
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if action != "init" {
		fmt.Printf("%s | %s/%s | %s | esp32s3 N16R8\n", vmTool, runtime.GOOS, runtime.GOARCH, exe)
	}
	for i, language := range languages {
		if lang != "" && lang != language {
			continue
		}
		p := vmProject(i)
		p.ID = strings.ReplaceAll(strings.ToLower(name), "_", "-")
		p.Name = name
		p.Build.Output = name
		p.Developer = p.ID
		p.Description = "Freslest " + language + " app"
		if example == "counter" {
			p.Permissions = append(p.Permissions, "input")
		}
		if err = p.validate(); err != nil {
			return err
		}
		src, err := shipped.ReadFile("templates/" + language + "/" + example + "/" + filepath.Base(p.Build.Source))
		if err != nil {
			return err
		}
		sel, err := resolve(p.Dependencies, all)
		if err != nil {
			return err
		}
		headers, err := sel.headers()
		if err != nil {
			return err
		}
		built, err := compileApp(p, src, headers)
		if err != nil {
			return err
		}
		if action == "init" {
			if err = os.Mkdir(name, 0755); err != nil {
				return fmt.Errorf("choose a new directory: %w", err)
			}
			for path, data := range map[string][]byte{p.Build.Source: src, manifestName: formatted(p), lockName: formatted(sel.lock(p.Dependencies)), ".gitignore": []byte(".fpm/\ndist/\nbuild-report.json\n")} {
				if err = save(filepath.Join(name, path), data); err != nil {
					return err
				}
			}
			fmt.Printf("Created %s. Edit %s and fpm.json. Run: cd %s && fpm build\n", name, p.Build.Source, name)
		} else {
			if action == "setup" {
				home, err := cacheDir()
				if err != nil {
					return err
				}
				dir := filepath.Join(filepath.Dir(home), "sdk", release, language)
				for n, b := range headers {
					if err = save(filepath.Join(dir, n), b); err != nil {
						return err
					}
				}
				if err = save(filepath.Join(dir, filepath.Base(p.Build.Source)), src); err != nil {
					return err
				}
				fmt.Println("SDK:", dir)
			}
			fmt.Printf("%s: built and verified %d bytes | restricted VM1\n", language, len(built))
		}
	}
	if action == "doctor" {
		if cc, err := findCompiler(); err == nil {
			fmt.Println("Optional card compiler:", cc.path, cc.release)
		} else {
			fmt.Println("Optional legacy card compiler unavailable:", err)
		}
	}
	return nil
}
func vmFile(action string, args []string) error {
	if len(args) < 1 || !strings.EqualFold(filepath.Ext(args[0]), ".fpm") {
		return fmt.Errorf("supply a .fpm application")
	}
	path := args[0]
	args = args[1:]
	b, err := readSmall(path, vmLimit)
	if err != nil {
		return err
	}
	p, err := parseApp(b)
	if err != nil {
		return err
	}
	switch action {
	case "run":
		return traceApp(b, args)
	case "publish":
		return publish(p, bundle{p.ID + ".fpm", b}, args)
	case "export":
		if len(args) != 2 || args[0] != "--to" {
			return fmt.Errorf("export FILE.fpm --to DIR")
		}
		dst := filepath.Join(args[1], filepath.Base(path))
		if err = noLinks(dst); err != nil {
			return err
		}
		fd, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		_, err = fd.Write(b)
		if err == nil {
			err = fd.Sync()
		}
		if e := fd.Close(); err == nil {
			err = e
		}
		check, e := readSmall(dst, vmLimit)
		if err != nil || e != nil || !bytes.Equal(check, b) {
			os.Remove(dst)
			return fmt.Errorf("export verification failed")
		}
		fmt.Println(dst, hash(b))
		return nil
	}
	if len(args) != 0 {
		return fmt.Errorf("unexpected arguments")
	}
	if action == "inspect" {
		fmt.Print(string(formatted(map[string]any{"manifest": p.app, "language": languages[p.lang()], "permissions": p.Permissions, "runtime": "VM1", "instructions": le.Uint16(b[10:]), "trust": "unsigned local developer application"})))
	}
	fmt.Printf("Verified FPM1 | %s v%d | %d bytes | unsigned | SHA-256 %s\n", p.ID, p.Version, len(b), hash(b))
	return nil
}
func buildVM(p project, action string, args []string) (err error) {
	const cache = ".fpm/vm-cache"
	if action == "clean" {
		if len(args) > 0 {
			return fmt.Errorf("usage: fpm clean")
		}
		if err = noLinks(cache); err != nil {
			return err
		}
		return os.RemoveAll(cache)
	}
	if action == "run" {
		return vmFile("run", append([]string{filepath.Join("dist", p.Build.Output+".fpm")}, args...))
	}
	for _, a := range args {
		if action != "build" || !slices.Contains([]string{"--clean", "--offline", "--release"}, a) {
			return fmt.Errorf("unsupported flag: %s", a)
		}
	}
	start := time.Now()
	result := map[string]any{"target": p.Target, "abi": p.ABI, "toolchain": vmTool, "language": languages[p.lang()], "offline": true, "profile": "compact"}
	defer func() {
		result["elapsed_us"] = time.Since(start).Microseconds()
		result["success"] = err == nil
		if err != nil {
			result["error"] = err.Error()
		}
		e := save("build-report.json", formatted(result))
		if err == nil {
			err = e
		}
	}()
	for _, path := range []string{cache, p.Build.Source, lockName, "dist"} {
		if err = noLinks(path); err != nil {
			return err
		}
	}
	all, err := registry()
	if err != nil {
		return err
	}
	sel, err := locked(p.Dependencies, all)
	if err != nil {
		return err
	}
	hdr, err := sel.headers()
	if err != nil {
		return err
	}
	src, err := readSmall(p.Build.Source, 64*1024)
	if err != nil {
		return err
	}
	key := hash(append(append(formatted(p), formatted(sel.lock(p.Dependencies))...), src...))
	if slices.Contains(args, "--clean") {
		if err = os.RemoveAll(cache); err != nil {
			return err
		}
	}
	file := filepath.Join(cache, "app.fpm")
	receipt := filepath.Join(cache, "receipt")
	b, e := readSmall(file, vmLimit)
	note, _ := readSmall(receipt, 140)
	valid := e == nil && string(note) == key+hash(b)
	if valid {
		_, e = parseApp(b)
		valid = e == nil
	}
	result["cached"] = valid && action != "check"
	if !valid || action == "check" {
		if action == "pack" {
			return fmt.Errorf("stale or missing payload. Run fpm build")
		}
		b, err = compileApp(p, src, hdr)
		if err != nil {
			return err
		}
		if action != "check" {
			if err = save(file, b); err != nil {
				return err
			}
			if err = save(receipt, []byte(key+hash(b))); err != nil {
				return err
			}
		}
	}
	if action == "check" {
		fmt.Printf("OK | %s | %d bytes\n", p.Build.Source, len(b))
		return nil
	}
	dst := filepath.Join("dist", p.Build.Output+".fpm")
	if err = save(dst, b); err != nil {
		return err
	}
	fromDisk, err := readSmall(dst, vmLimit)
	if err != nil {
		return err
	}
	if !bytes.Equal(fromDisk, b) {
		return errors.New("written application does not match compiler output")
	}
	if err = save(dst+".sha256", []byte(hash(b)+"  "+filepath.Base(dst)+"\n")); err != nil {
		return err
	}
	result["file"] = dst
	result["sha256"] = hash(b)
	result["size"] = len(b)
	fmt.Printf("%s | %d bytes | ESP32-S3 VM1 | SHA-256 %s\n", dst, len(b), hash(b))
	return nil
}

// Reference execution on logical milliseconds. Never invoke native app code.
func traceApp(b []byte, args []string) error {
	if _, err := parseApp(b); err != nil {
		return err
	}
	var keys []int32
	if len(args) > 0 {
		if len(args) != 2 || args[0] != "--keys" {
			return fmt.Errorf("expected --keys 1,2,3")
		}
		for _, s := range strings.Split(args[1], ",") {
			k, e := strconv.Atoi(s)
			if e != nil || k < 1 || k > 6 {
				return fmt.Errorf("key must be 1..6")
			}
			keys = append(keys, int32(k))
		}
	}
	var slots [32]int32
	var st []int32
	pop := func() int32 { n := len(st) - 1; x := st[n]; st = st[:n]; return x }
	pc, boxes, fuel := 0, 0, 1024
	var now int32
	pool := b[vmHeader+int(le.Uint16(b[10:]))*5:]
	for steps := 0; steps < 65536; steps++ {
		if fuel == 0 {
			return fmt.Errorf("step limit")
		}
		fuel--
		pos := vmHeader + 5*pc
		pc++
		op, a := b[pos], le.Uint32(b[pos+1:])
		switch op {
		case halt:
			return nil
		case push:
			st = append(st, int32(a))
		case loadVar:
			st = append(st, slots[a])
		case storeVar:
			slots[a] = pop()
		case jump:
			pc = int(a)
		case jumpZero:
			if pop() == 0 {
				pc = int(a)
			}
		case writeText:
			fmt.Println(string(pool[a:][:bytes.IndexByte(pool[a:], 0)]))
		case writeNumber:
			fmt.Println(pop())
		case clearScreen:
			boxes = 0
			fmt.Println("[clear]")
		case ticks:
			st = append(st, now)
		case sleepMS:
			ms := pop()
			if ms < 16 || ms > 60000 {
				return fmt.Errorf("delay out of range")
			}
			now += ms
			fuel = 1024
		case readKey:
			if len(keys) == 0 {
				fmt.Println("[waiting for key]")
				return nil
			}
			st = append(st, keys[0])
			keys = keys[1:]
			fuel = 1023
		case rectangle:
			color, h, w, y, x := pop(), pop(), pop(), pop(), pop()
			boxes++
			if boxes > 8 || color < 0 || color > 65535 || x < 0 || x >= 280 || y < 0 || y >= 96 || w < 1 || h < 1 || w > 280-x || h > 96-y {
				return fmt.Errorf("invalid rectangle")
			}
			fmt.Println("[rect]", x, y, w, h, color)
		default:
			y, x := pop(), pop()
			if (op == divide || op == modulo) && (y == 0 || x == (-1<<31) && y == -1) {
				return fmt.Errorf("division error")
			}
			var z int32
			switch op {
			case add:
				z = x + y
			case subtract:
				z = x - y
			case multiply:
				z = x * y
			case divide:
				z = x / y
			case modulo:
				z = x % y
			case equal, unequal, less, lessEqual, greater, greaterEqual:
				if op == equal && x == y || op == unequal && x != y || op == less && x < y || op == lessEqual && x <= y || op == greater && x > y || op == greaterEqual && x >= y {
					z = 1
				}
			}
			st = append(st, z)
		}
	}
	return fmt.Errorf("host trace limit reached")
}

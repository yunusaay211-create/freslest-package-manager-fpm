package main

import (
	"fmt"
	"maps"
	"os"
	"slices"
	"strings"
)

const release = "0.2.0"
const help = `FPM 0.2.0 | Freslest Package Manager
ESP32-S3 N16R8 | FPM1 | VM ABI 2 | restricted developer profiles
  fpm setup [--lang cpp|c|cs|python]  Install local SDK from this executable
  fpm init Sayac --lang cpp [--counter]  Create a runtime app
  fpm build [--offline] [--clean] [--release]  Write dist/<name>.fpm
  fpm check | pack | clean          Validate, package cached build or clear cache
  fpm inspect FILE.fpm | verify FILE.fpm
  fpm run FILE.fpm [--keys 1,2]    Local VM trace, logical time
  fpm export FILE.fpm --to DIR     Copy to an existing SD/USB directory
  fpm publish FILE.fpm --mode hosted|standalone --store URL --user USER [--preview]
  fpm doctor                       Self-test all four embedded frontends

Legacy card ABI 1 and shared dependency commands

  fpm init my-app                 Create a new C++ project
  fpm doctor                      Verify the compiler target and local registry
  fpm search [text]               Browse offline SDK and header libraries
  fpm import lib.zip --sha256 HEX Cache a trusted header library
  fpm install                     Install the lock or resolve on first use
  fpm add name[@range]            Add a build dependency and refresh the lock
  fpm remove name                 Remove a direct dependency and refresh the lock
  fpm update                      Re-resolve allowed versions in the local registry
  fpm list                        Verify and list installed dependencies
  fpm check                       Validate project, resources and C++ with S3 GCC
  fpm build                       Compile a constexpr card with S3 GCC
  fpm pack                        Make a reproducible ZIP from the current build
  fpm publish --help              Explicit preview or submission to a store
  fpm --version                   Print FPM version

Use FPM_CXX for an absolute S3 compiler path and FPM_HOME for a cache root.
The firmware displays text cards. Arbitrary native binaries cannot be loaded.`

func cli(args []string) error {
	if len(args) == 0 {
		fmt.Println(help)
		return nil
	}
	action, args := args[0], args[1:]
	if (action == "build" || action == "pack") && os.Getenv("GITHUB_ACTIONS") != "" {
		return fmt.Errorf("local builds only")
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") && action != "publish" {
		fmt.Println(help)
		return nil
	}
	if action == "setup" || action == "doctor" || action == "init" && len(args) > 1 {
		return setupVM(action, args)
	}
	if action == "inspect" || action == "verify" || action == "export" || (action == "run" || action == "publish") && len(args) > 0 && strings.HasSuffix(strings.ToLower(args[0]), ".fpm") {
		return vmFile(action, args)
	}
	if action == "build" || action == "check" || action == "pack" || action == "clean" || action == "run" {
		p, e := readProject()
		if e != nil {
			return e
		}
		if p.Entry == "main" {
			return buildVM(p, action, args)
		}
	}
	if action == "publish" && (len(args) == 0 || args[0] == "--help" || args[0] == "-h") {
		fmt.Println(publishUsage)
		return nil
	}
	if len(args) > 0 && !slices.Contains([]string{"init", "search", "import", "add", "remove", "publish"}, action) {
		return fmt.Errorf("unexpected arguments, see fpm --help")
	}
	switch action {
	case "help", "--help", "-h":
		fmt.Println(help)
		return nil
	case "--version", "version":
		fmt.Println("fpm", release, vmTool, "SDK 0.2.0, FPM1 ABI 2, card ABI 1")
		return nil
	case "init":
		if len(args) != 1 {
			return fmt.Errorf("usage: fpm init my-app")
		}
		return initialize(args[0])
	case "import":
		if len(args) != 3 || args[1] != "--sha256" {
			return fmt.Errorf("usage: fpm import lib.zip --sha256 HEX")
		}
		return importLibrary(args[0], args[2])
	case "search", "doctor", "add", "remove", "update", "install", "list", "check", "build", "pack", "publish":
	default:
		return fmt.Errorf("unknown command %q, see fpm --help", action)
	}
	all, err := registry()
	if err != nil {
		return err
	}
	switch action {
	case "doctor":
		fmt.Printf("FPM %s | %d local libraries\n", release, len(all))
		c, err := findCompiler()
		if err != nil {
			return err
		}
		fmt.Printf("ESP32-S3 Xtensa GCC %s | %s\n", c.release, c.path)
		return nil
	case "search":
		if len(args) > 1 {
			return fmt.Errorf("usage: fpm search [text]")
		}
		q := strings.ToLower(strings.Join(args, ""))
		count := 0
		for _, name := range slices.Sorted(maps.Keys(all)) {
			for _, p := range all[name] {
				if strings.Contains(strings.ToLower(name+" "+p.Description), q) {
					fmt.Printf("%s@%s  %s\n", name, p.Version, p.Description)
					count++
				}
			}
		}
		if count == 0 {
			fmt.Println("No matching local package.")
		}
		return nil
	}
	p, err := readProject()
	if err != nil {
		return err
	}
	switch action {
	case "install", "update":
		return install(p, all, action == "update", false)
	case "add", "remove":
		if len(args) != 1 {
			return fmt.Errorf("provide one package name")
		}
		name, rule, explicit := strings.Cut(args[0], "@")
		if action == "add" {
			if !explicit {
				if len(all[name]) == 0 {
					return fmt.Errorf("unknown library: %s (try fpm search)", name)
				}
				rule = "^" + all[name][0].Version
			}
			p.Dependencies[name] = rule
		} else {
			if name == sdk || name == vmSDK {
				return fmt.Errorf("the card SDK is required")
			}
			if _, ok := p.Dependencies[name]; !ok || explicit {
				return fmt.Errorf("%s is not a direct dependency", args[0])
			}
			delete(p.Dependencies, name)
		}
		if err = p.validate(); err != nil {
			return err
		}
		return install(p, all, true, true)
	case "list":
		s, err := locked(p.Dependencies, all)
		if err != nil {
			return err
		}
		files, err := s.headers()
		if err != nil {
			return err
		}
		if err = verifyHeaders(files); err != nil {
			return err
		}
		show(s)
		return nil
	}
	assets, err := resources(p)
	if err != nil {
		return err
	}
	lines, err := build(p, all, action)
	if err != nil {
		return err
	}
	b, err := assemble(p, lines, assets)
	if err != nil {
		return err
	}
	switch action {
	case "check":
		fmt.Printf("OK: %s v%d | card ABI 1 | %d lines | %d ZIP bytes\n", p.ID, p.Version, len(lines), len(b.data))
	case "build":
		fmt.Println(strings.Join(lines, "\n"))
	case "pack":
		return b.save()
	case "publish":
		if err = b.verify(); err != nil {
			return err
		}
		return publish(p, b, args)
	}
	return nil
}

func main() {
	if err := cli(os.Args[1:]); err != nil {
		if len(os.Args) > 1 && os.Args[1] == "build" {
			fmt.Fprintln(os.Stderr, "BUILD FAILED")
		}
		fmt.Fprintln(os.Stderr, "fpm:", err)
		os.Exit(1)
	}
}

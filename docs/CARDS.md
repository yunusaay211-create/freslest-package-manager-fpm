# FPM · Freslest Package Manager 0.1.0

[ Türkçe başlangıç ](TR.md) · [C++ API and device limits](API.md) · [Local tests](TESTING.md) · [Changes](../CHANGELOG.md)

Write a card in C++17, compile it with Espressif's ESP32-S3 compiler and prepare a ZIP for Fres3Party. You can develop without an OS checkout. The SDK and a small text-formatting library ship inside the CLI.

**What runs on the board?** Freslest OS 1.5.4 reads signed ABI 1 text cards. Your C++ computes their content at compile time. The OS displays the result and handles scrolling and Back. An ordinary program with a runtime loop, custom graphics or sound needs a future OS interface. The CLI rejects objects with runtime code.

## Start on Windows or Linux

1. Unpack the CLI for your platform. Linux x86-64 was exercised locally. The Windows x64 build is a cross-compiled candidate with no Windows runtime test. On Linux use `chmod +x fpm` if extraction lost the executable bit.
2. Add the CLI directory and Espressif's `bin` directory to your PATH. If ESP-IDF 5.4.4 is already installed, activate its ESP32-S3 environment. Otherwise extract the matching toolchain from the [Espressif downloads and hashes](TOOLCHAIN.md). You only need the compiler for creating cards. The executable name `fpm` may collide with other tools. Confirm that `fpm --version` prints `fpm 0.1.0`.
3. Run the following in a writable directory. Set `developer`, `name` and `description` in the generated `fpm.json` before publication. The project ID is used as the initial developer label.

```sh
fpm doctor
fpm init my-app
cd my-app
fpm install
fpm check
fpm build
fpm pack
```

Open `src/greeting.hpp` and edit the message. Re-run `fpm build` and `fpm pack`. The store input is `dist/my-app-v1.zip`. Its SHA-256 is in the adjacent `.sha256` file. The bundled [Hello Freslest](../examples/hello-freslest/src/main.cpp) uses the same template. To build that example from this repo, start in `examples/hello-freslest` and run the last four commands above.

## Dependencies

```sh
fpm search freslest
fpm add freslest-text@^0.1.0
fpm list
fpm update
fpm remove freslest-text
```

The registry is local. No command runs a dependency's scripts. Commit `fpm.json` and `fpm.lock`. The first install resolves the highest compatible versions. Later installs verify the exact versions and SHA-256 values in the lock. Add, remove and update resolve the whole graph again. Exact versions, `*`, caret, tilde and whitespace-separated comparisons such as `">=1.0.0 <2.0.0"` are supported for stable three-part versions. Quote the entire argument when it contains spaces or shell operators. Pre-releases and dependency cycles are rejected.

For a third-party header library, obtain its SHA-256 independently from a trusted publisher. Run `fpm import tools.zip --sha256 HEX` with the real 64 hex digits. Then run `fpm add local-tools`. Use this ZIP layout.

- A root `package.json` containing `{"name":"local-tools","version":"1.0.0","description":"Card utilities","dependencies":{"freslest-sdk":"^0.1.0"}}`.
- At least one `.hpp` or `.h` file under `include/`, for example `include/local/tools.hpp`. Use `#include <local/tools.hpp>` in C++.

FPM caps library ZIPs at 4 MiB compressed and expanded, with 128 entries. It rejects traversal, absolute paths, duplicates, symlinks, scripts and header collisions. Local ZIPs live in the user cache under `freslest-fpm/registry` or `$FPM_HOME/registry` if an absolute override is set. Copy verified ZIPs or import them again to populate a different machine. A lockfile alone cannot restore absent third-party files. The compiler processes headers as C++ input. Review their source and trust the publisher before compiling.

## Publish with a Fres3Party account

`fpm pack` is offline. To use the store's own upload form, choose the ZIP and review its fields there. For the CLI use an existing password account. A preview sends the ZIP to the specified store for validation. Removing `--preview` requests a real publication, including the normal permission, moderation, version and rate-limit checks. No upload occurs on install, check, build or pack.

```sh
fpm publish --mode standalone --store http://127.0.0.1:8787 --user yourname --preview
fpm publish --mode hosted --store https://fres3party.cladthrush8.chatgpt.site --user yourname --preview
```

Use `standalone` for the independently installed service and `hosted` for the website's P-256 publisher protocol. Choose a trusted HTTPS origin. Plain HTTP is limited to loopback. FPM prompts with echo disabled or accepts `--password-stdin` from a secret manager. Never place passwords on the command line. Standalone uses a short-lived in-memory cookie jar. Hosted sign-in unlocks the publisher key locally and authorizes a temporary device. FPM asks the server to end the session after use. Social-only login and legacy ownership tokens require the web interface.

The server signs accepted packages. Use Fres3Party on a paired device to install the release. The ZIP is a store submission. Never flash it as a system update.

## Troubleshooting

| Diagnostic | Next step |
| --- | --- |
| Wrong target | Set `FPM_CXX` to the absolute path of `xtensa-esp32s3-elf-g++`. |
| Lock missing or changed | Run `fpm install` in the app directory. For intentional version changes review and run `fpm update`. |
| Integrity error | Restore the exact package from a trusted source. Run `fpm install` to refresh project headers. |
| Runtime section | Keep the entry constexpr and remove runtime globals and functions. |
| Stale build or ZIP | Review changes, rebuild, then repack. |
| HTTP 409 or 429 | Check the current store version, publisher permissions and cooldown. A regular publisher is normally limited to one release a week. |
| Card works but catalog is unreadable | An older entry with `asset_size=0` may affect the page. See [catalog compatibility](API.md#catalog-compatibility). |

## Build FPM from source

Go 1.25+ is required only to build the CLI. The release build used Go 1.26.5 with CGO disabled. Go provides the ELF parser, ZIP writer, image checks, networking and cryptography in a portable binary. `golang.org/x/term` provides the hidden password prompt. The app language is C++.

```sh
go mod verify
go test ./...
go build -trimpath -o fpm .
```

For Windows output use `-o fpm.exe`. See [verification](TESTING.md) for the target tests.

## License status

The Freslest project has a pending license review. This source tree includes selected device declarations from the owner's project. No new license has been assigned. [Third-party notices](../THIRD_PARTY_NOTICES.txt) apply to the named dependencies.

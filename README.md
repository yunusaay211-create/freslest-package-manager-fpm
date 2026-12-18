# Freslest Package Manager · FPM 0.2.0

Build small applications for Freslest OS locally. The CLI ships with four restricted language frontends, a bytecode verifier, an offline SDK and a console test runner. The same FPM1 file can be opened in Files or submitted to Fres3Party. A board needs the [FPM-enabled OS build](https://github.com/yunusaay211-create/Freslest-OS-ESP32S3/pull/11). An earlier board reporting version 1.5.4 may have only the card reader.

[Türkçe](docs/TR-VM.md) · [Format and language reference](docs/fpm-format.md) · [Project schema](docs/vm.schema.json) · [Test matrix](docs/VALIDATION.md) · [Legacy C++ cards](docs/CARDS.md)

## First app

Extract the portable archive and put the folder containing fpm or fpm.exe on PATH. Windows x64 is a cross-built candidate. Linux x64 was run locally. The SDK is embedded and optional setup exports a local copy. No account or network is needed to build.

~~~sh
fpm doctor
fpm init MyCounter --lang cpp --counter
cd MyCounter
fpm build --offline
fpm run dist/MyCounter.fpm --keys 1,1,3
~~~

The trace shows 0, 1, 2, 1. Select c, cpp, cs or python. Leave off --counter to start with a greeting. Edit the source and fpm.json before building again. Keep fpm.lock in version control. Both normal and release builds use the same compact representation. The cache key includes source, configuration, SDK hashes and toolchain. A failed build retains the last verified file. Read the exit status and build-report.json before using artifacts.

Use `fpm verify dist/MyCounter.fpm` and `fpm inspect dist/MyCounter.fpm`. Copy it to any folder on a mounted SD or USB volume. The optional `fpm export dist/MyCounter.fpm --to E:\` refuses to overwrite. Select it in Files. Read the identity and permissions. OK runs and FIRE installs. Unsigned local applications remain separate from store releases. Use Back to close. Only run software you trust.

The four languages share a small integer and graphics profile. There is no unrestricted native code, CLR, CPython, JIT or system API. Read the reference for exact statements and quotas. The board runtime is experimental and awaits hardware testing.

## Store

[Fres3Party](https://fres3party.cladthrush8.chatgpt.site/#publish) accepts the .fpm itself. Sign in and select a file to preview. Change application metadata in the project and rebuild. Server policy still applies. Only an explicit confirmation submits a release. You can also preview from the CLI with an existing password account.

~~~sh
fpm publish dist/MyCounter.fpm --mode hosted --store https://fres3party.cladthrush8.chatgpt.site --user yourname --preview
~~~

Use an updated standalone server with --mode standalone. Omitting --preview asks to publish. Only the signed card and asset combination authenticates a paired store. A file downloaded separately is treated as a local developer application. No remote compilation is involved.

## Local source build

With Go 1.25 or newer run `go mod verify`, `go test ./...` and `go build -trimpath -o fpm .`. Use fpm.exe on Windows. The original 0.1.0 card workflow remains available via `fpm init my-card` without --lang and needs Xtensa GCC. VM applications use the bundled compiler.

See [notices](THIRD_PARTY_NOTICES.txt). No new license is assigned. No workflows are included.

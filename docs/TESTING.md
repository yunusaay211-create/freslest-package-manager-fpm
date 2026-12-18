# Local verification

## CLI and C++ tests

Use Go 1.25 or later and an active ESP32-S3 toolchain. The following commands use a Linux shell from the project root.

```sh
go mod verify
go vet ./...
FPM_TEST_S3=1 go test -count=1 -cover ./...
CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-s -w" -o fpm .
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -buildvcs=false -trimpath -ldflags="-s -w" -o fpm.exe .
```

Without `FPM_TEST_S3=1`, the compiler integration case is explicitly skipped. With it enabled, the tests use real S3 GCC, check a calculated line from a second header library, then deliberately compile invalid text and runtime code. Other tests cover range resolution, conflicts, cycles, offline installation, lock and cache tampering, unsafe ZIP entries, malformed PNGs, a stale object, reproducibility and failed publisher requests.

## Store and firmware interoperability

Use a disposable checkout of [Freslest OS](https://github.com/yunusaay211-create/Freslest-OS-ESP32S3/tree/339c191fbe647a98c50c92bb5c3dd7f79d17db28) with Node 24, a host C++17 compiler, cJSON 1.7, OpenSSL libcrypto and mbed TLS 3.6. The example below assumes the checkout is in `../Freslest-OS-ESP32S3`. The Node build writes the store's generated catalog module to that checkout. Run the commands after building the Linux CLI.

```sh
OS=../Freslest-OS-ESP32S3
SOURCE="$OS/OS/freslest/src/freslest"
node "$OS/fres3party/hosted/build.mjs"
g++ -std=c++17 -Wall -Wextra -Werror -I"$SOURCE" -I"$OS/common/usb_update" \
  -I/usr/include/cjson tests/os_parser.cpp "$SOURCE/frestore_package.cpp" \
  -lcjson -lmbedcrypto -lcrypto -o /tmp/fpm-os-parser
node tests/integration.mjs ./fpm "$OS" /tmp/fpm-os-parser
```

With authorized access to the separate website's source, append its root directory as the fourth argument to include the hosted protocol. That checkout must include the assembled worker, web publisher and test fixture. The test uses the standalone server, the real hosted worker with its in-memory test bucket, loopback sockets and temporary credentials. It has no production URL or live credential input. Node is needed only to test the servers.

The test creates an isolated project, compiles the C++ sample, requests a preview, checks that nothing was published, submits the package, tests duplicate-version rejection, verifies the signed catalog and card through the OS parser and compares asset SHA-256. It then changes a byte and requires rejection. The hosted test also exercises the publishing cooldown and verifies that temporary CLI sessions are closed.

## 0.1.0 test scope

- Passed 15 Go tests with the S3 case enabled, plus `go vet` and module verification. Both sample project manifests passed JSON Schema validation.
- Linux x86-64 CLI and Espressif GCC 14.2.0, `esp-14.2.0_20260121`. Confirmed CPU target, compiled card layout, user header imports and repeatable ZIP bytes.
- Standalone server at OS revision `339c191`, hosted worker snapshot `9795b23` and the unchanged 1.5.4 C++ parser on Linux. The standalone server was tested again with the separate catalog fix.
- Windows x64 PE was cross-compiled and inspected. The environment did not allow Wine to create its server socket. No Windows execution or physical ESP32-S3 display, USB, SD or power testing is claimed.
- There were no live store uploads or GitHub Actions builds.

For hardware sign-off, pair a test store with a 1.5.4 board and install a signed sample using internal storage, then SD. Compare the title and lines on ILI9341, ILI9488 and VGA. Verify scrolling with a 20-line card and use BACK to return. Verify the OS refuses a damaged package. Keep the Installer pin configuration unchanged.

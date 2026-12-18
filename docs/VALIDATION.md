# Local acceptance record

Version 0.2.0, Linux x64, Go 1.27.4, ESP-IDF v5.4.4 and Xtensa GCC 14.2.0. Base FPM 6d9900c. Firmware [2825fe1](https://github.com/yunusaay211-create/Freslest-OS-ESP32S3/commit/2825fe1139dd6c86901e947e97bfdacbe6790f9d), standalone integration [5d75bbe](https://github.com/yunusaay211-create/Freslest-OS-ESP32S3/commit/5d75bbe329c9a2d82b6b2fb8e1e7b0597b7066f3). Firmware, host and CLI builds ran locally.

| Plan checks | Result | Evidence |
| --- | --- | --- |
| T01–T16 | PASS in VM profiles | CLI, four source profiles, dependency solver, hostile input, cache, paths, target checks, integrity and repeatability. The app format has no extraction. |
| T17 | BLOCKED for Windows execution | Linux passed. A Windows x64 PE was cross-built and inspected. |
| T18–T34 | BLOCKED on board | Host C++ interpreter executed eight actual packages twelve times each, including input, rendering commands, truncation and single-byte edits. Physical display, insertion, memory and security review remain open. |
| T35–T38 | NOT RUN in production | Disposable standalone and hosted stores exercised account login, preview, submission, duplicate rejection, signature, cooldown, download and execution. No live publication. |
| T39 | PASS on host | The card asset reached the same verifier as a local file. |
| T40–T41 | NOT RUN on board | Legacy signed cards passed local integration. |
| T42–T44 | PASS | Three locally verified OS builds and USB packages. |
| T45–T50 | BLOCKED for hardware | Host probes checked 138 output and board combinations, 80 package checks, and 36 OS rollback interruption cases. |

All four greeting files are 268 bytes. The three C-family counters are 455 bytes and the Python counter is 445. On Linux the C++ Program and Machine objects use 4104 and 672 bytes respectively. These figures exclude OS memory and are not board heap measurements. No physical FPS, start latency or security guarantee is claimed. No Windows or device distribution should be called stable yet.

Run the Go suite with FPM_TEST_S3=1 and a local Xtensa toolchain. For the VM host check use `g++ -std=c++17 -Iruntime tests/vm_host.cpp -lcrypto -o vm_host` then pass the eight compiled examples as arguments. Use the instructions in TESTING.md with both review branches integrated and repeat the Node exercise with FPM_TEST_VM=1 for the executable package path. No production credentials are needed.

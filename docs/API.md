# Card SDK 0.1.0

The reference is [Freslest OS 1.5.4, commit 339c191](https://github.com/yunusaay211-create/Freslest-OS-ESP32S3/tree/339c191fbe647a98c50c92bb5c3dd7f79d17db28). The default branch targets an earlier OS. See the [machine-readable project schema](fpm.schema.json) and [example](../examples/hello-freslest/fpm.json).

## C++ entry

Include `<freslest/card.hpp>` in `src/main.cpp`. Put additional source in headers under `src/`. A single `FRESLEST_CARD(expression)` at namespace scope takes a constant expression returning `freslest::Card`. The helper name `make_card` is a convention. There is no application-supplied runtime entry point.

| C++ calls | Effect at compile time |
| --- | --- |
| `freslest::Card card;` | Initializes an empty `frestore::Card`. |
| `card.line("Hello")` | Appends an ASCII string literal or fixed null-terminated character array, omitting its final terminator. Returns the card by reference. |
| `card.append(buffer, n)` | Appends exactly `n` characters. The caller supplies a readable buffer of this length. |
| `card.valid()` | True for 1–20 valid rows, including blank rows, each up to 45 printable ASCII bytes. |
| `card.data()` | Returns the underlying value. Only count and lines are used in submission. |
| `freslest::number(card, "Score ", 42)` | Optional `freslest-text` header `<freslest/text.hpp>` appends an unsigned 32-bit value in decimal after a label. |

The header-only SDK contains [selected ABI declarations](../registry/freslest-sdk/0.1.0/include/freslest/frestore_card.h) from `OS/freslest/src/freslest/frestore_package.h` and a [constexpr builder](../registry/freslest-sdk/0.1.0/include/freslest/card.hpp). The helper API is provided by FPM. Firmware services are internal.

FPM runs the ESP32-S3 compiler in GNU C++17 mode with exceptions and RTTI disabled. It requires a little-endian Xtensa ELF32 relocatable object. `.fpm.card` is a private build section containing the actual 1048-byte `frestore::Card` layout. Static assertions check the offsets of `count` and `lines`. The CLI rejects extra runtime sections and relocations into the card. The object stays in `.fpm/build`. The store only receives the standard submission ZIP.

## Manifest and assets

`fpm.json` mirrors Fres3Party’s JSON and adds build settings. The CLI rejects unknown and duplicate fields. `id` accepts 1–24 lowercase letters, digits or hyphens, starting with a letter or digit. Use portable file names. `version` is an increasing integer from 1 through 999999. Header libraries use three-part versions independently. Categories 1–4 mean Tools, Education, Media and Games. Use printable ASCII for name (34), developer (29), description (96) and optional release notes (512).

Set `entry` to `card`, `target` to `esp32s3`, `abi` to 1 and `min_os` to the minimum supported OS, starting at 1.5. The template targets 1.5.4. Keep all three displays and an empty permissions list. Set `targets` to a nonempty subset of `internal`, `sd` and `usb`. Only build-time dependencies are resolved. The generated `manifest.json` uses `dependencies: []`, the compiled `lines` and store-facing fields. Screens, permissions, compiler settings, local paths to source and the lockfile stay on the developer machine.

Optional `icon`, `screenshots` (up to four) and `asset` paths are relative to the project and must start with `assets/`. A picture must be a valid PNG at most 2 MiB and 2 million pixels. The asset is one data file, such as `assets/guide.txt`. It is stored and verified. ABI 1 has no application API to open it. Avoid executables and firmware. Use unique paths. The store accepts a ZIP up to 32 MiB, 40 MiB expanded, 32 entries and a single JSON manifest up to 12 KiB. FPM uses uncompressed ZIP entries in stable order and includes `SHA256SUMS.txt` for the submitted files. The adjacent SHA-256 covers the whole ZIP. The store signs the device card and catalog separately.

## Device lifecycle and boundaries

| Area | Source under `OS/freslest/` and behavior |
| --- | --- |
| Entry and exit | `src/freslest/apps.cpp` dispatches built-ins. `frestoreEnter`, `frestoreLoop`, `frestoreExit` and `frestoreOpenInstalled` are OS calls. `party::readInstalled` checks the installed card. |
| Display and input | `src/freslest/frestore.cpp` uses `fmui::mono` and the display dimensions for text. Buttons and wheel scroll vertically. Back returns to the list. `gfx.h`, `input.h` and `usb_input.h` are internal. |
| Audio, network and filesystem | `audio_manager.h`, `wifi_manager.h`, `party_storage.cpp` and `storage_init.h` are firmware interfaces. ABI 1 exposes no audio playback, sockets, raw storage or arbitrary file access. |
| Memory and GPIO | The OS owns the card buffer and ESP-IDF heap/PSRAM allocation. The card has no allocator or GPIO calls. Only the Installer may change pin mappings. |

Design for the narrowest logical viewport. ILI9341 uses a 320×240 landscape panel, ILI9488 uses 480×320, VGA uses 640×480. Physical and logical dimensions can differ due to scaling. The renderer uses one row per line, with 12-pixel side margins and approximately six pixels per character. Short lines survive narrow views. Avoid conveying information by color. Firmware themes and the LCD or VGA output profile control the palette.

The reference board has 16 MB flash and 8 MB PSRAM. Applications cannot reserve that memory. The signed card must fit 4096 bytes. `party_policy.h` caps internal card plus asset at 500 KiB. Space checks reserve another 8192 bytes internally or 98304 bytes on SD/USB. FPM uses a conservative signed-size estimate. Only the board knows live free space. USB storage is unavailable while native USB is in device mode. SD and internal installation remain available when mounted with enough space.

## Catalog compatibility

Both evaluated stores originally serialized `asset_size: 0` in the signed catalog for apps without data. The OS 1.5.4 parser requires a positive size if the field exists. One inconsistent entry can prevent a whole catalog page from opening. FPM packages a readable `assets/card.txt` export when no asset was selected. It keeps explicit user assets unchanged. [Draft PR 10](https://github.com/yunusaay211-create/Freslest-OS-ESP32S3/pull/10) proposes omitting the zero field in the repository’s two store backends. The separately deployed site needs its own equivalent change for older packages. No site deployment is part of FPM.

## Native application support

Interactive external C++ applications require a versioned OS execution interface, a reviewed loader or other isolated runtime, lifecycle events, resource and permission limits, and matching store validation. The existing ABI cannot enforce those contracts. No raw GPIO, firmware updater, private network configuration or key material should become an application API. This release preserves the existing card ABI and adds no firmware app.

# ESP32-S3 compiler · Derleyici

FPM 0.1.0 was tested against Espressif GCC 14.2.0, build `esp-14.2.0_20260121`, as pinned in the [ESP-IDF v5.4.4 tool manifest](https://github.com/espressif/esp-idf/blob/v5.4.4/tools/tools.json). The CLI does not fetch or execute an installer. Keep the extracted compiler directory intact so it can find its headers and assembler.

| System | Official download | SHA-256 |
| --- | --- | --- |
| Windows x64 | [ZIP](https://github.com/espressif/crosstool-NG/releases/download/esp-14.2.0_20260121/xtensa-esp-elf-14.2.0_20260121-x86_64-w64-mingw32.zip) | `82cbe0353c2e7c96acc8755c854aaa2d93d346c6a378fc692e60b3912c560108` |
| Linux x86-64 | [tar.xz](https://github.com/espressif/crosstool-NG/releases/download/esp-14.2.0_20260121/xtensa-esp-elf-14.2.0_20260121-x86_64-linux-gnu.tar.xz) | `da31f36d79d4e99f24e55a90a71e65d5694714f16199960bf7885724b706a48c` |

On Windows, run PowerShell inside the extracted CLI directory. Adjust the compiler path to your installation. These variables affect only this terminal.

```powershell
$env:Path = "$PWD;$env:Path"
$env:FPM_CXX = "C:\Espressif\xtensa-esp-elf\bin\xtensa-esp32s3-elf-g++.exe"
fpm --version
fpm doctor
```

Linux, with the CLI in the current directory and the compiler extracted in your home directory.

```sh
chmod +x fpm
export PATH="$PWD:$PATH"
export FPM_CXX="$HOME/xtensa-esp-elf/bin/xtensa-esp32s3-elf-g++"
fpm --version
fpm doctor
```

**Türkçe** · Önce indirdiğin arşivin SHA-256 değerini tablodakiyle karşılaştır. Windows için `Get-FileHash -Algorithm SHA256`, Linux için `sha256sum` kullanabilirsin. Arşivi tüm klasörleriyle çıkar. Komutlardaki yolu kendi klasörüne göre düzenle. ESP-IDF terminalinde derleyici zaten bulunuyorsa `FPM_CXX` atamasını atlayabilirsin. Derleyicinin tamamını sakla. Yalnızca `g++.exe` dosyasını taşımak yetmez.

# FPM 0.1.0 ile ilk C++ kartın

FPM, C++ kodunu Espressif’in ESP32-S3 derleyicisiyle işler. Kodun hesapladığı metni Fres3Party’nin kabul ettiği ZIP’e dönüştürür. Freslest OS 1.5.4, imzalı kartı açar ve satırları gösterir. Bu sürümde karta yüklenen C++ kodu cihazda döngüye girmez. Hesaplama derleme sırasında biter. Kaydırma ve geri dönüş işini OS yapar.

## 1. Hazırlık

Linux x86-64 dağıtımı yerel olarak test edildi. Windows x64 için üretilen `fpm.exe` çapraz derlemedir. Windows üzerinde çalıştırma testi yapılmadı. [Derleyici indirme bağlantıları, SHA-256 değerleri ve ortam ayarları](TOOLCHAIN.md) ayrı bir sayfada.

Mevcut bir ESP-IDF 5.4.4 kurulumunda ESP32-S3 terminalini açabilirsin. Diğer seçenek, Espressif derleyici arşivini tüm klasörleriyle çıkarmak. Normal Windows MinGW derleyicisi masaüstü hedefi üretir. FPM, ESP32-S3 hedefini kontrol eder. Uygulama yazmak için Go, Python, JavaScript veya OS kaynak kodu gerekmez.

Windows PowerShell’de `fpm.exe` dosyasının olduğu klasörde başla. İkinci satırdaki yolu kendi kurulumuna göre değiştir.

```powershell
$env:Path = "$PWD;$env:Path"
$env:FPM_CXX = "C:\Espressif\xtensa-esp-elf\bin\xtensa-esp32s3-elf-g++.exe"
fpm --version
fpm doctor
```

Linux terminalinde `fpm` dosyasının olduğu klasörden başla.

```sh
chmod +x fpm
export PATH="$PWD:$PATH"
export FPM_CXX="$HOME/xtensa-esp-elf/bin/xtensa-esp32s3-elf-g++"
fpm --version
fpm doctor
```

## 2. Uygulama oluştur

```sh
fpm init ilk-kartim
cd ilk-kartim
fpm install
```

`fpm.json` içinde `name`, `developer` ve `description` alanlarını düzenle. İlk değer olarak uygulama kimliği geliştirici alanına da yazılır. `src/greeting.hpp` içindeki mesajı değiştir.

```cpp
#pragma once
inline constexpr char greeting[] = "Merhaba Freslest!";
```

`src/main.cpp` bu mesajı karta ekler. `constexpr` sayesinde C++ işlemleri derleme sırasında tamamlanır. Mağaza ve OS yalnızca yazdırılabilir ASCII karakterleri kabul eder. Örneğin cihaz metninde `Merhaba dunya!` kullanabilirsin. Boş satırlar dahil en çok 20 satır, her satırda en çok 45 karakter yazabilirsin.

```sh
fpm check
fpm build
fpm pack
```

`check` geçici bir hedef derlemesiyle C++ ve paket alanlarını denetler. `build` doğrulanmış nesneyi kaydeder. `pack` son derlemeyi kullanır. Kaynak veya manifest değişmişse yeniden derlemeni ister. `dist/ilk-kartim-v1.zip` mağazaya sunulacak dosyadır. Yanındaki `.sha256` dosyası bütünlük kontrolü içindir. ZIP’i Installer’a veya OS Update ekranına verme.

## 3. Kütüphane kullan

```sh
fpm search text
fpm add freslest-text
fpm list
```

Şimdi `src/main.cpp` dosyasını aşağıdaki örnekle değiştirebilirsin.

```cpp
#include <freslest/text.hpp>
#include "greeting.hpp"

constexpr freslest::Card make_card() {
    freslest::Card card;
    card.line(greeting);
    freslest::number(card, "7 x 8 = ", 7 * 8);
    return card;
}

FRESLEST_CARD(make_card());
```

`fpm build` ve `fpm pack` komutlarını yeniden çalıştır. Kartın ikinci satırında `7 x 8 = 56` görünür. `fpm update` uyumlu sürümleri yerel kayıttan seçer. Kütüphaneyi kaldırmak için önce onu kullanan satırları düzenle, sonra `fpm remove freslest-text` çalıştır.

`fpm.lock` seçilen sürümleri ve SHA-256 değerlerini kaydeder. Projeyi taşırken bu dosyayı da götür. Başka bir geliştiricinin başlık paketini kullanırken güvenilir bir kanaldan aldığın özeti `fpm import araclar.zip --sha256 OZET` komutunda kullan. `OZET` yerine gerçek 64 haneli değeri yaz. [Yerel paket yapısı](../README.md#dependencies) ve [API sınırları](API.md) kaynak paketinde bulunuyor.

## 4. Yayın önizlemesi ve cihaz

ZIP’i web mağazasının yayın ekranında seçebilirsin. CLI üzerinden göndermek için mevcut Fres3Party kullanıcı adınla uygun komutu seç. Bu iki örnek de paketi seçtiğin sunucuya **önizleme amacıyla gönderir**. Kullanıcı adını değiştir. Parolayı yalnızca gizli istemde gir.

```sh
fpm publish --mode standalone --store http://127.0.0.1:8787 --user kullanici --preview
fpm publish --mode hosted --store https://fres3party.cladthrush8.chatgpt.site --user kullanici --preview
```

Gerçek yayın için seçtiğin komuttan `--preview` seçeneğini kaldır. FPM önce sunucunun paket kontrolünü çalıştırır. Sunucu sahiplik, sürüm, kota ve moderasyon kurallarını uygular. HTTP 409 alırsan mevcut sürümü kontrol et. Yeni sürüm için `version` değerini artır, yeniden derle ve paketle. HTTP 429 gelirse hesabın yayın bekleme süresini kontrol et. Şifreli Fres3Party hesabı desteklenir. Yalnızca sosyal giriş kullanan hesaplarda web arayüzünü kullan.

Yayın kabul edildiğinde mağaza kartı imzalar. Eşleştirilmiş ESP32-S3 üzerinde Fres3Party’yi aç, uygulamayı seç ve depolama hedefini belirle. Uygulamayı açıp yukarı/aşağı ve BACK işlevlerini sınayabilirsin. Bu sürüm fiziksel kartta denenmedi.

## Sorun giderme

| Belirti | Çözüm |
| --- | --- |
| `fpm` komutu bulunamıyor | Terminale CLI klasörünü PATH ile ekle. Sürüm çıktısı `fpm 0.1.0` olmalı. |
| Wrong target | `FPM_CXX` yolunu ESP32-S3 derleyicisine yönlendir. |
| SHA-256 mismatch | Özgün başlık paketini geri yükle, ardından `fpm install` çalıştır. |
| Runtime section | Kodunu `constexpr` fonksiyonlara taşı. Harici yürütülebilir program yüklenemiyor. |
| Katalog açılmıyor | Başka bir uygulamanın sıfır boyutlu ek kaydı sayfayı etkileyebilir. [Uyumluluk açıklamasına](API.md#catalog-compatibility) bak. |

GPIO düzeni yalnız Installer’da belirlenir. Kart uygulamaları GPIO, ses, dosya sistemi veya ağ çağrısı yapamaz. ILI9488, ILI9341 ve VGA için aynı metin kartı kullanılır.

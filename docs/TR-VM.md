# FPM ile ilk uygulaman

Windows arşivini aç. fpm.exe dosyasının olduğu klasörde PowerShell aç. Komutların başındaki .\ ve ..\ yolları sayesinde PATH değişikliği gerekmiyor.

~~~powershell
.\fpm.exe doctor
.\fpm.exe init Sayac --lang cpp --counter
cd Sayac
..\fpm.exe build --offline
..\fpm.exe run dist\Sayac.fpm --keys 1,1,3
..\fpm.exe inspect dist\Sayac.fpm
~~~

Linux x64 için aynı klasörde gerekirse `chmod +x fpm` çalıştır. Sırasıyla `./fpm` ve `../fpm` kullan. Windows dosyası yerelde çapraz derlendi. Gerçek Windows oturumunda henüz çalıştırılmadı.

## Dört başlangıç projesi

Boş bir dizinde şu komutlardan birini seç. Aynı adlı dizin varsa FPM üzerine yazmaz.

~~~sh
fpm init MerhabaCpp --lang cpp
fpm init MerhabaC --lang c
fpm init MerhabaCs --lang cs
fpm init MerhabaPy --lang python
~~~

Oluşan dizine gir. C++ için src/main.cpp, C için src/main.c, C# için src/Main.cs veya Python için src/main.py dosyasını düzenle. Örneğin C++ uygulaması şöyle yazılabilir.

~~~cpp
#include <freslest.hpp>

void app_main() {
    int toplam = 0;
    int i = 1;
    while (i <= 5) {
        toplam += i;
        i++;
    }
    Freslest::print("1 ile 5 arasindaki toplam");
    Freslest::number(toplam);
}
~~~

`fpm build` ile dist altında tek .fpm oluşur. Örnek 15 yazdırır. İnternet, GitHub Actions, Visual Studio veya ayrı Python kurulumu gerekmez. C#, Python, C ve C++ bu sürümde sınırlı profil kullanır. Desteklenmeyen sözdiziminde derleme durur. Daha önceki başarılı dosya kalabilir. Çıkış kodu ve build-report.json sonucunu kontrol et.

## Cihaz ve mağaza

1. FPM desteği olan Freslest OS 1.5.4 sürümünü yükle. Normal bir .fpm dosyasını USB güncelle menüsüne verme.
2. Paketi SD karta veya FAT biçimli USB belleğe kopyala. USB için yerel host modu açık olmalı. Dosyalar içinde paketi seç. Kaynağı ve istenen izinleri incele.
3. OK çalıştırır. Sol ve sağ kurulum konumunu değiştirir. FIRE kurar. BACK uygulamayı kapatır. Yerel bir uygulamayı değiştirmeden önce mevcut kopyayı kaldır. İmzasız dosyalarda SHA-256 yalnız bütünlüğü kontrol eder.
4. Fres3Party’de hesabınla oturum açıp Publish an app alanına .fpm dosyasını bırak. Yayın öncesi açıklama ve sürümü kontrol et. Yetki ve yayın aralıkları geçerlidir. Örnekler otomatik yayımlanmaz.

## Komutlar

| Komut | İşlev |
| --- | --- |
| fpm setup --lang cpp | Dahili SDK ve örneği yerel önbelleğe çıkarır. |
| fpm doctor | Derleyicileri çalıştırır ve dört örneğin çıktısını denetler. |
| fpm check | Kalıcı paket üretmeden proje ve kodu denetler. |
| fpm install / list | Kilitli bağımlılıkları kurar veya kontrol eder. |
| fpm search freslest | Yerel kütüphaneleri arar. |
| fpm add freslest-colors | C ve C++ için colors.h sabitlerini ekler. |
| fpm remove freslest-colors | Doğrudan bağımlılığı kaldırır. |
| fpm update | İzin verilen sürümleri yeniden çözer ve kilidi yeniler. |
| fpm build --clean --release | Önbellekten bağımsız, sıkı boyut sınırlarına sahip çıktı üretir. |
| fpm pack | Güncel ve doğrulanmış son çıktıyı yeniden paketler. |
| fpm clean | Yalnız VM derleme önbelleğini temizler. |
| fpm run | Son .fpm dosyasının metin ve çizim komutlarını gösterir. |
| fpm export dist/Sayac.fpm --to E:\ | Var olan hedefe yazar ve tekrar okur. |
| fpm verify / inspect | Dosya adıyla kullanılır. Bütünlüğü ve paket bilgilerini denetler. |

## SDK sınırları

C için freslest_ öneki, C++ için Freslest::, C# için UI. ve büyük harfle başlayan metot, Python için freslest. kullanılır. print metin, number sayı, clear temizleme, rect dikdörtgen, key tuş bekleme, ticks sayaç, delay bekleme işlevini yürütür. key için fpm.json içindeki permissions dizisine graphics sonrasında input ekle. Sırasıyla OK, yukarı, aşağı, sol, sağ ve FIRE tuşları 1–6 değerlerini üretir. BACK sisteme ayrılmıştır.

Uygulama tek girişli, 32 tamsayı değişkeni ve 16 elemanlı işlem yığını ile sınırlıdır. En fazla 8 metin satırı ve 8 dikdörtgen gösterilebilir. 1024 komut içinde tuş veya zaman beklemeyen uzun döngü durur. Her paket en çok 4096 bayttır. Sistem ve pin ayarları, ağ, ses, keyfi dosya erişimi, yeni sınıf tanımları, standart masaüstü kütüphaneleri ve sınırsız Python modülleri bu profilde yoktur. Gerçek kart üzerinde doğrulama bekleniyor.

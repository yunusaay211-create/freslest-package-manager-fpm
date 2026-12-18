// Link against the unchanged OS implementation and its crypto/JSON dependencies.
#include "frestore_package.h"
#include "../runtime/fpm_vm.h"
#include <mbedtls/sha256.h>
#include <cassert>
#include <cstddef>
#include <cstring>
#include <fstream>
#include <iostream>
#include <iterator>
#include <string>

static_assert(sizeof(frestore::Card) == 1048);
static_assert(offsetof(frestore::Card, count) == 100);
static_assert(offsetof(frestore::Card, lines) == 126);
static_assert(frestore::MaxLines == 20 && frestore::LineBytes == 45);
static_assert(frestore::InternalPackageLimit == 512000 && frestore::PackageBytes == 4096);
std::string read(const char* path) {
    std::ifstream f(path, std::ios::binary);
    assert(f.good());
    return {std::istreambuf_iterator<char>(f), std::istreambuf_iterator<char>()};
}
int main(int argc, char** argv) {
    assert(argc == 5);
    auto key = read(argv[1]), catalog = read(argv[2]), data = read(argv[3]);
    frestore::App apps[frestore::MaxApps]{};
    unsigned count = 0;
    assert(frestore::parseCatalog(catalog.data(), catalog.size(), key.c_str(), apps, count));
    assert(count == 1 && !std::strcmp(apps[0].id, "hello-freslest"));
    assert(frestore::matches(data.data(), data.size(), apps[0]));
    frestore::Card card{};
    assert(frestore::parseCard(data.data(), data.size(), key.c_str(), card));
    assert(card.version == 1 && card.count == 4 && card.category == frestore::Education);
    auto asset = read(argv[4]);
    unsigned char digest[32];
    assert(asset.size() > 0 && asset.size() == card.assetSize && card.assetSize == apps[0].assetSize);
    assert(mbedtls_sha256(reinterpret_cast<const unsigned char*>(asset.data()), asset.size(), digest, 0) == 0);
    assert(!std::memcmp(digest, card.assetDigest, sizeof(digest)));
    assert(card.targetMask == 7 && !std::strcmp(card.minimumOs, "1.5.4"));
    if(!std::strcmp(card.lines[0],"FPM1 / Freslest VM")){
        fpm::Program p{};
        assert(p.read(argv[4]) && p.version()==card.version && !strcmp(p.id(),card.id));
        fpm::Machine vm{};vm.begin();vm.tick(p,0,0);
        assert(vm.state==fpm::Machine::Done && !strcmp(vm.lines[0],"Merhaba Freslest!"));
        std::cout << "VM1 signed asset executed. ";
    }else{
        assert(!std::strcmp(card.lines[0], "Hello Freslest!"));
        assert(!std::strcmp(card.lines[3], "Press BACK to return."));
    }
    data.back() ^= 1;
    assert(!frestore::matches(data.data(), data.size(), apps[0]));
    assert(!frestore::parseCard(data.data(), data.size(), key.c_str(), card));
    std::cout << "OS: catalog, SHA-256, ECDSA, ABI 1 and tamper rejection passed\n";
}

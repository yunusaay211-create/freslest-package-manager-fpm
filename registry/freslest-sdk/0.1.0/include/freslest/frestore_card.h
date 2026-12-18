// Selected ABI 1 declarations from OS/freslest/src/freslest/frestore_package.h
// Freslest OS 339c191fbe647a98c50c92bb5c3dd7f79d17db28. See docs/API.md.
#pragma once
#include <stddef.h>
#include <stdint.h>

namespace frestore {
constexpr unsigned MaxApps = 16, CatalogBytes = 12288, PackageBytes = 4096;
constexpr uint32_t MaxAssetBytes = UINT32_MAX - PackageBytes;
constexpr uint32_t InternalPackageLimit = 500 * 1024;
constexpr unsigned OsManifestBytes = 768;
constexpr unsigned MaxLines = 20, LineBytes = 45;
struct Card {
    char id[25], name[35];
    uint32_t version;
    uint32_t assetSize;
    uint8_t assetDigest[32];
    unsigned count;
    uint8_t category, targetMask;
    char minimumOs[20];
    char lines[MaxLines][LineBytes + 1];
};
enum Category : uint8_t { Tools, Education, Media, Games, CategoryCount };
}

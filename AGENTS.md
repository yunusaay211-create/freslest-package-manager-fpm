# FPM development

- Build, test and package locally. Never run GitHub Actions. Group related edits before rebuilding. Keep logs short.
- Keep the C++17 card backend. Test the four restricted VM source profiles and the shared interpreter. Use the ESP32-S3 compiler for firmware and native card checks. Verify the actual firmware ABI, display profiles, storage limits and store protocol before changing the SDK or templates. Keep English device text and English and Turkish quick starts.
- Keep GPIO configuration exclusive to the Installer. Never package firmware or grant runtime access to private OS APIs. Do not present native runtime loading as supported while the store accepts ABI 1 cards only.
- Keep credentials, signing keys, caches, binaries and live account data out of Git. Validate paths, hashes, dependency locks and local packages. Do not execute library scripts.
- Run Go checks, real S3 tests and offline store integration as described in docs/TESTING.md before sending changes. Report platform and hardware testing honestly. Keep OS or store changes on separate review branches.
- Never publish a store app automatically. Follow the owner's release instructions for each repository. Do not assign an unapproved license.

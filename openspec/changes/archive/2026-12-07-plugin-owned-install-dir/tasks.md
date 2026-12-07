## 1. Release binaries

- [x] 1.1 `make dist VERSION=…` builds the four platform binaries and `checksums.txt`
- [x] 1.2 Tag-triggered release workflow with the plugin-version check
- [x] 1.3 Test that the plugin version equals the newest release-notes version

## 2. Plugin install

- [x] 2.1 Tests for platform detection, checksum verification, atomic replacement, version reuse, the Go fallback environment and the missing-Go message
- [x] 2.2 Launcher downloads, verifies and installs into `~/.<product>/bin`, with the contained Go fallback
- [x] 2.3 Launcher lookup order for non-quickstart commands
- [x] 2.4 Mod autostart runs the recorded CLI path

## 3. Docs and release

- [x] 3.1 README, docs, site and quickstart skill no longer require Go or mention `~/go`
- [x] 3.2 RELEASE.md release steps, version lock and v1.2.0 notes; plugin 1.2.0
- [x] 3.3 Inventory of other home-directory writes reported to the owner

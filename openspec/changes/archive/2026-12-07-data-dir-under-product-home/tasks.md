## 1. Data directory

- [x] 1.1 Default data directory is `~/.<product>/data`
- [x] 1.2 `Agent.Replace` and plist override reading

## 2. Move

- [x] 2.1 Tests: fresh install, plain move, every interruption point, digest and integrity failures, concurrent movers, running detached server, installed and loaded LaunchAgent
- [x] 2.2 Move with locks, stop, copy, verify, backup rename, switch, retarget and restart
- [x] 2.3 Run it from `main` with the fallback warning

## 3. Plugin, docs and release

- [x] 3.1 Launcher and mod lookup with the legacy fallback
- [x] 3.2 Docs, release notes v1.2.2 and plugin 1.2.2

## 4. Product folder cleanup

- [x] 4.1 Tests: receipt in the product folder, adopting a legacy receipt, plugin CLI detection, removing the CLI and read-only Go cache, removing locks and the journal, keeping receipts for rules elsewhere, removing the empty product folder but not themes or an unfinished move
- [x] 4.2 Permission receipt in the product folder with adoption of the legacy receipt
- [x] 4.3 Uninstall from the plugin's CLI and product-folder cleanup
- [x] 4.4 Docs and release notes

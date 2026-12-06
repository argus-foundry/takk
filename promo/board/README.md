# Real board scene (57.0-85.0, 28 s)

Deterministic 1080p capture of the real Takk Decide UI with injected motion.

## Run

```sh
TAKK_BIN=../bin/takk NODE_PATH=/path/to/node_modules board/run.sh
```

- `run.sh` runs `capture.mjs` (about 3 minutes for 840 frames) and then `encode.sh`.
- Output goes to `out/real/frame_%05d.png`, `out/real_1080p.mp4`, `out/board.gif` and `out/real_events.json`.
- Partial capture for checking a stretch: `node board/capture.mjs --frames=100-215 --out=out/test` (all interactions and animation clocks still run for the skipped frames, so the shown frames are identical to the full run; `real_events.json` is only written by a full run).
- GIF window: `GIF_START=4.5 GIF_LEN=5.5 board/encode.sh`.

## What each file does

- `seed.mjs` starts a throwaway `takk serve` from `$TAKK_BIN` (or `promo/takk`) on a free port with a fresh data dir in `promo/run/` (HOME, XDG_CONFIG_HOME and TAKK_DATA_DIR all point there, so no real data is touched), seeds three demo boards (Checkout redesign, Data migration, Docs sweep) and returns the scoped launch URL. `node board/seed.mjs` runs it standalone until Ctrl-C.
- `capture.mjs` drives Chromium (Playwright 1.59.1, 1920x1080, scale 1). Each frame k is `t = k/30`. The overlay (intro stagger, captions, cursor, ripples, terminal inset, vignette, fade) is a pure function of `t`. The product's own CSS and WAAPI animations are paused and set to `(k - firstSeenFrame) * 33.3 ms` via `document.getAnimations()`, so folds and slides are smooth and clock-independent. Real mouse and keyboard actions fire when `t` crosses their scripted time. The script is the `buildScript()` list at the top; edit durations there to re-time the story.
- `encode.sh` makes the mp4 (h264, yuv420p, 30 fps, crf 16) and the GIF (960 px, 12 fps, palettegen/paletteuse).

## Gotchas

- ES modules ignore `NODE_PATH`; the scripts resolve Playwright through `createRequire` from `NODE_PATH`.
- The Decide page has a strict CSP; the browser context uses `bypassCSP` so the overlay style tag can load. The product's CSS is untouched.
- Native tooltips (`#tip`) are hidden in the capture; they flicker on hover.
- A real answer click folds the card instantly; the "Mark read" label on an FYI is a read toggle, not a response. The FYI is answered with "Dismiss".
- The active tab is shared across boards, so the script clicks the tab it needs after switching boards.
- The textarea caret blink is wall-clock and the only known source of frame-to-frame variance; everything else was identical across runs.
- Submit waits for the real server round trip without advancing animation clocks.
- The capture kills its server in a `finally`; `run.sh` checks nothing is left running.

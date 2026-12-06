# Takk promo video and site screenshots

Source for the Takk promo video and for the screenshots on the product site (`docs/index.html`).

- The cut on the site is `docs/site/video/takk-promo.mp4`. It is a 720p web encode of the full 1080p render, kept under 15 MB.
- Rendered media goes to `promo/out/`, which git ignores. Nothing here downloads anything.
- The source in this folder may be newer than the cut on the site. Rebuild and re-encode to bring them back in line.

## What you need

- Node 20 or later.
- ffmpeg with libx264 and the AAC encoder.
- A `node_modules` folder that has `playwright` (with its Chromium) and, for the site screenshots, `sharp`. Point `NODE_PATH` at it. These scripts install nothing.
- A Takk binary. Run `make build` at the repository root and set `TAKK_BIN=bin/takk`, or copy the binary to `promo/takk` (git ignores it).

## Rebuild the video

Run these from the repository root. Each step writes under `promo/out/`.

1. Pixel story and end card: `NODE_PATH=/path/to/node_modules promo/build-story.sh` writes `out/story.mp4` and `out/endcard.mp4`.
2. Real board scene: `TAKK_BIN=bin/takk NODE_PATH=/path/to/node_modules promo/board/run.sh` writes `out/real_1080p.mp4`, `out/board.gif` and `out/real_events.json`. It runs a throwaway server with demo data under `promo/run/`. See [board/README.md](board/README.md).
   - The capture script is written against the Decide UI as it was when the cut was made (it clicks "Take the recommendations", which the 1.1.0 UI no longer has). With a binary from a current `make build` it stops at about 11.2 s with `no target for ... Take the recommendations`. To re-capture, use a binary from the same era as the cut, or update the script's selectors for the current UI first.
3. Score and sound effects: `node promo/audio/synth.mjs` writes `out/audio/mix.wav`. See [audio/README.md](audio/README.md). Then `node promo/audio/loopcheck.mjs` confirms no stretch of the score is a near copy of an earlier one.
4. Assemble: `promo/assemble.sh` joins the three video segments, muxes the score and writes `out/takk-promo.mp4` at 1080p.

`timeline.json` holds the scene and event times every step reads.

### Web encode for the site

```sh
promo/encode-web.sh                      # uses promo/out/takk-promo.mp4
promo/encode-web.sh /path/to/takk-promo.mp4 [poster-seconds]
```

It writes `docs/site/video/takk-promo.mp4` (720p H.264 and AAC, faststart) and `docs/site/video/takk-promo-poster.jpg`. The story is drawn at 320×180, so 720p is an exact 4× scale and area scaling keeps its pixel edges sharp. The script raises the CRF until the file is under 15 MB. The poster is taken 70% of the way through the pixel board scene in `timeline.json`, once the answer and its note are on screen. The script refuses a cut that is older than its source or whose length differs from the timeline's `total`, because that means a render is still running.

### Import a new cut's source

When the promo is edited in another working folder, bring its source here with the cut:

```sh
node promo/import.mjs /path/to/takk-promo
promo/encode-web.sh /path/to/takk-promo/out/takk-promo.mp4
```

`import.mjs` copies `story/`, `board/`, `audio/`, `timeline.json` and the two top-level scripts, then removes personal paths and adds `TAKK_BIN` and the theme option to `board/seed.mjs`. It never copies `out/`, `run/`, `node_modules/` or a binary. It fails if a patch no longer applies or a personal path remains.

## Site screenshots

```sh
make build
TAKK_BIN=bin/takk NODE_PATH=/path/to/node_modules node promo/screenshots/shots.mjs
```

`shots.mjs` starts a demo server per theme (Prism for dark, Sparse for light) with fake boards and agents from `board/seed.mjs`. It never reads your own board data. It writes WebP files to `docs/site/img/`: Decide on a desktop window and on a phone.

The Claude desktop app shots come from real captures of the app, which can't be scripted. `NODE_PATH=/path/to/node_modules node promo/screenshots/desktop-crops.mjs /path/to/captures` crops them: it rebuilds the chat column from the prompt, the agent's summary, the status band and the composer, so tool-use notes and debug lines stay off the page, and cuts the four theme tiles from the Decide pane.

The Argus shots (`argus-tabs.webp`, `argus-decide.webp`) come from Argus's own test server (`cmd/argus-test-server` in the Argus repository), seeded with the same fake boards and run on loopback with an in-memory database. They are not scripted here, because the server lives in the Argus repository.

To check the site itself, run `NODE_PATH=/path/to/node_modules node promo/screenshots/site-check.mjs`. It serves `docs/` on loopback and takes desktop and phone screenshots in dark and light, in `promo/out/site/`. It fails on a console error, a missing image, a broken local link or a page that scrolls sideways. Links to the rendered docs (`quickstart.html` and the like) are skipped, because they exist only once GitHub Pages renders the Markdown.

## Audio provenance

The score and sound effects are original. `audio/synth.mjs` synthesizes all of them from note data and seeded noise. There are no samples, no voice and no third-party recordings, so no audio file is checked in and no licence applies beyond this repository's. The script is deterministic, so the same inputs give a byte-identical `mix.wav`.

## Not checked in

- `out/`: every rendered frame, segment, mix and the 46 MB full-quality cut.
- The Takk binary the original capture used. Build your own with `make build`.

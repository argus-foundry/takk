#!/bin/sh
# Web encode of the promo for the product site: 720p H.264 + AAC with faststart, under 15 MB, plus a poster JPG.
# usage: promo/encode-web.sh [full-cut.mp4] [poster-seconds]
#   defaults: promo/out/takk-promo.mp4; poster 70% into the pixel-board scene from timeline.json, else 75% in.
# Writes docs/site/video/takk-promo.mp4 and docs/site/video/takk-promo-poster.jpg.
set -eu
HERE=$(cd "$(dirname "$0")" && pwd)
SRC=${1:-$HERE/out/takk-promo.mp4}
OUT=$HERE/../docs/site/video
LIMIT=15000000
[ -f "$SRC" ] || { echo "encode failed: no cut at $SRC (build it with promo/assemble.sh)"; exit 1; }
# A source file newer than the cut means a render is in flight or the cut is stale.
ROOT=$(cd "$(dirname "$SRC")/.." && pwd)
if [ -f "$ROOT/timeline.json" ]; then
  NEWER=$(find "$ROOT/timeline.json" "$ROOT/story" "$ROOT/board" "$ROOT/audio" "$ROOT"/*.sh -type f -newer "$SRC" 2>/dev/null | head -3)
  [ -z "$NEWER" ] || { echo "encode failed: $SRC is older than its source ($(echo $NEWER)); wait for the render or rebuild"; exit 1; }
fi
DUR=$(ffprobe -v error -show_entries format=duration -of csv=p=0 "$SRC")
if [ -f "$ROOT/timeline.json" ]; then
  TOTAL=$(node -p 'require(process.argv[1]).total' "$ROOT/timeline.json")
  awk -v a="$DUR" -v b="$TOTAL" 'BEGIN { exit !((a - b) ^ 2 < 0.25) }' ||
    { echo "encode failed: the cut is ${DUR}s but timeline.json says ${TOTAL}s; wait for the render or rebuild"; exit 1; }
fi
# Poster: 70% of the way through the pixel board scene (the answer and note are on screen) when timeline.json has one, otherwise 75% of the way in.
SCENE=""
[ -f "$ROOT/timeline.json" ] && SCENE=$(node -p 'const s = require(process.argv[1]).scenes.find(s => s.id === "pixboard"); s ? (s.start + 0.7 * (s.end - s.start)).toFixed(2) : ""' "$ROOT/timeline.json")
POSTER=${2:-${SCENE:-$(awk -v d="$DUR" 'BEGIN { printf "%.2f", d * 0.75 }')}}
mkdir -p "$OUT"
TMP=$OUT/.takk-promo.tmp.mp4
for CRF in 22 23 24 25 26; do
  # The story is drawn at 320x180, so 720p is an exact 4x scale; area scaling keeps its pixel edges sharp.
  ffmpeg -y -loglevel error -i "$SRC" -vf scale=1280:720:flags=area \
    -c:v libx264 -preset slow -crf "$CRF" -pix_fmt yuv420p -profile:v high \
    -c:a aac -b:a 128k -ac 2 -movflags +faststart "$TMP"
  SIZE=$(wc -c < "$TMP" | tr -d ' ')
  [ "$SIZE" -le "$LIMIT" ] && break
done
[ "$SIZE" -le "$LIMIT" ] || { rm -f "$TMP"; echo "encode failed: $SIZE bytes at crf $CRF, expected at most $LIMIT"; exit 1; }
mv "$TMP" "$OUT/takk-promo.mp4"
ffmpeg -y -loglevel error -ss "$POSTER" -i "$SRC" -frames:v 1 -vf scale=1280:720:flags=area -q:v 3 "$OUT/takk-promo-poster.jpg"
echo "web: $SIZE bytes, crf $CRF, ${DUR}s; poster at ${POSTER}s -> $OUT"

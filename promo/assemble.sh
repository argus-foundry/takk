#!/usr/bin/env bash
# Join story + real board (pixelize dissolve) + end card, and mux the score. Output: out/takk-promo.mp4
set -euo pipefail
cd "$(dirname "$0")"
for f in out/story.mp4 out/real_1080p.mp4 out/endcard.mp4 out/audio/mix.wav; do [ -f "$f" ] || { echo "missing: $f (expected one of the step outputs)"; exit 1; }; done
ffmpeg -y -loglevel error -i out/story.mp4 -i out/real_1080p.mp4 -i out/endcard.mp4 -i out/audio/mix.wav -filter_complex "\
[0:v]fps=30,setpts=PTS-STARTPTS[s];[1:v]fps=30,setpts=PTS-STARTPTS[r];[2:v]fps=30,setpts=PTS-STARTPTS[e];\
[s][r]xfade=transition=pixelize:duration=0.8:offset=50.5[sr];[sr][e]concat=n=2:v=1:a=0[v]" \
  -map "[v]" -map 3:a -c:v libx264 -crf 16 -preset slow -pix_fmt yuv420p -c:a aac -b:a 192k -shortest out/takk-promo.mp4
echo "video: $(ffprobe -v error -show_entries format=duration -of csv=p=0 out/takk-promo.mp4)s -> $(pwd)/out/takk-promo.mp4"

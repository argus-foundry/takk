#!/bin/sh
# frames -> out/real_1080p.mp4 (h264, yuv420p, 30fps, crf 16) and out/board.gif (960px, 12fps).
# usage: board/encode.sh [framesdir]   GIF window: GIF_START (default 4.5s) for GIF_LEN (default 5.5s).
set -eu
HERE=$(cd "$(dirname "$0")/.." && pwd)
FR=${1:-$HERE/out/real}
GS=${GIF_START:-4.5}; GL=${GIF_LEN:-5.5}
[ -f "$FR/frame_01079.png" ] || { echo "encode failed: expected 1080 frames in $FR (frame_01079.png missing)"; exit 1; }
ffmpeg -y -loglevel error -framerate 30 -i "$FR/frame_%05d.png" -c:v libx264 -preset slow -crf 16 -pix_fmt yuv420p -r 30 -movflags +faststart "$HERE/out/real_1080p.mp4"
ffmpeg -y -loglevel error -framerate 30 -ss "$GS" -t "$GL" -i "$FR/frame_%05d.png" -vf "fps=12,scale=960:-1:flags=lanczos,palettegen=stats_mode=diff" "$HERE/out/palette.png" 2>/dev/null || true
# -ss on an image sequence is a seek in frames: use start_number instead for exactness
START=$(python3 -c "import sys;print(int(float(sys.argv[1])*30))" "$GS")
ffmpeg -y -loglevel error -framerate 30 -start_number "$START" -t "$GL" -i "$FR/frame_%05d.png" -vf "fps=12,scale=960:-1:flags=lanczos,palettegen=stats_mode=diff" "$HERE/out/palette.png"
ffmpeg -y -loglevel error -framerate 30 -start_number "$START" -t "$GL" -i "$FR/frame_%05d.png" -i "$HERE/out/palette.png" -lavfi "fps=12,scale=960:-1:flags=lanczos[x];[x][1:v]paletteuse=dither=bayer:bayer_scale=4" "$HERE/out/board.gif"
rm -f "$HERE/out/palette.png"
ffprobe -v error -show_entries stream=width,height,r_frame_rate,pix_fmt,codec_name,duration -of csv=p=0 "$HERE/out/real_1080p.mp4"
ls -l "$HERE/out/real_1080p.mp4" "$HERE/out/board.gif" | awk '{print $5, $9}'

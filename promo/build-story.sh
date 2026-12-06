#!/usr/bin/env bash
# Render the pixel story (native 320x180 frames) and encode the story and end-card segments at 1080p.
set -euo pipefail
cd "$(dirname "$0")"
export NODE_PATH="${NODE_PATH:-$(pwd)/node_modules}"
rm -rf out/story_frames && mkdir -p out
node story/render.cjs frames out/story_frames
enc() { ffmpeg -y -loglevel error -framerate 30 -start_number "$1" -i out/story_frames/frame_%05d.png -frames:v "$2" -vf "scale=1920:1080:flags=neighbor,format=yuv420p" -c:v libx264 -crf 14 -preset medium "$3"; }
enc 0 1539 out/story.mp4
enc 2595 180 out/endcard.mp4
echo "story: $(ffprobe -v error -show_entries format=duration -of csv=p=0 out/story.mp4)s, endcard: $(ffprobe -v error -show_entries format=duration -of csv=p=0 out/endcard.mp4)s"

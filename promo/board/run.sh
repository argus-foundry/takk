#!/bin/sh
# One command: seed a throwaway board, capture 840 frames, encode mp4 + gif. Exits non-zero with a one-line reason on failure.
set -eu
HERE=$(cd "$(dirname "$0")/.." && pwd)
: "${NODE_PATH:?set NODE_PATH to a node_modules folder that has playwright}"
export NODE_PATH
node "$HERE/board/capture.mjs" "$@"
[ $# -gt 0 ] && exit 0
"$HERE/board/encode.sh"
pgrep -f "$HERE/takk serve" >/dev/null && { echo "run failed: a takk server is still running"; exit 1; } || true

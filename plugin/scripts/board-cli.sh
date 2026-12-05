#!/bin/sh
set -eu

# Distribution metadata for locating or installing the branded CLI.
module=github.com/argus-foundry/takk
name=${module##*/}
command=$1
shift

if [ "$command" = mcp ] || [ "$command" = claude-permissions ] || [ "$command" = open ]; then
    data_dir=${TAKK_DATA_DIR:-}
    if [ -z "$data_dir" ] && [ -n "${HOME:-}" ]; then
        case "$(uname -s)" in
            Darwin) data_dir="$HOME/Library/Application Support/$name" ;;
            *) data_dir="${XDG_CONFIG_HOME:-$HOME/.config}/$name" ;;
        esac
    fi
    if [ -n "$data_dir" ] && [ -r "$data_dir/cli-path" ]; then
        cli=$(cat "$data_dir/cli-path")
        case "$cli" in
            /*) if [ -f "$cli" ] && [ -x "$cli" ]; then exec "$cli" "$command" "$@"; fi ;;
        esac
    fi
fi

if command -v "$name" >/dev/null 2>&1; then
    exec "$name" "$command" "$@"
fi

checkout=false
if [ -f go.mod ] && [ -d "cmd/$name" ] && grep -Fxq "module $module" go.mod; then
    checkout=true
fi

if [ "$command" = quickstart ] && [ "$checkout" = true ]; then
    exec ./quickstart.sh --offer-service=false "$@"
fi
if [ "$checkout" = true ] && [ -x "bin/$name" ]; then
    exec "bin/$name" "$command" "$@"
fi

if command -v go >/dev/null 2>&1; then
    bin_dir=$(go env GOBIN)
    if [ -z "$bin_dir" ]; then
        go_path=$(go env GOPATH)
        bin_dir=${go_path%%:*}/bin
    fi
    if [ "$command" = quickstart ]; then
        go install "$module/cmd/$name@latest"
    fi
    if [ -x "$bin_dir/$name" ]; then
        exec "$bin_dir/$name" "$command" "$@"
    fi
elif [ "$command" = quickstart ]; then
    printf '%s\n' 'Go is required. Install Go from https://go.dev/dl/, then rerun quickstart.' >&2
    exit 1
fi

printf '%s\n' 'The board CLI is missing. Run the quickstart skill, then reload the plugin.' >&2
exit 1

#!/bin/sh
set -eu

# Distribution metadata for locating or installing the branded CLI.
module=github.com/argus-foundry/takk
name=${module##*/}
command=$1
shift

# The plugin installs the release that matches its own version into a folder
# the product owns, never the user's Go path.
manifest="$(dirname -- "$0")/../.claude-plugin/plugin.json"
version=$(sed -n 's/^[[:space:]]*"version"[[:space:]]*:[[:space:]]*"\([^"]*\)".*/\1/p' "$manifest" 2>/dev/null | head -n 1)
home_dir=
managed=
if [ -n "${HOME:-}" ]; then
    home_dir="$HOME/.$name"
    managed="$home_dir/bin/$name"
fi
download_file=
checksums_file=
stage_dir=
reason=

say() {
    printf '%s\n' "$*" >&2
}

cleanup() {
    rm -rf "$download_file" "$checksums_file" "$stage_dir"
    download_file=
    checksums_file=
    stage_dir=
}
trap cleanup EXIT
trap 'cleanup; exit 130' INT TERM

if [ "$command" = mcp ] || [ "$command" = claude-permissions ] || [ "$command" = open ]; then
    data_dir=${TAKK_DATA_DIR:-}
    if [ -z "$data_dir" ] && [ -n "${HOME:-}" ]; then
        # The CLI moves the pre-1.2.2 folder here on its first run.
        data_dir="$home_dir/data"
        case "$(uname -s)" in
            Darwin) legacy="$HOME/Library/Application Support/$name" ;;
            *) legacy="${XDG_CONFIG_HOME:-$HOME/.config}/$name" ;;
        esac
        if [ ! -d "$data_dir" ] && [ -d "$legacy" ]; then
            data_dir=$legacy
        fi
    fi
    if [ -n "$data_dir" ] && [ -r "$data_dir/cli-path" ]; then
        cli=$(cat "$data_dir/cli-path")
        case "$cli" in
            /*) if [ -f "$cli" ] && [ -x "$cli" ]; then exec "$cli" "$command" "$@"; fi ;;
        esac
    fi
fi

# Succeeds when $1 is an executable that reports the plugin's version.
reports_version() {
    [ -f "$1" ] && [ -x "$1" ] && [ "$("$1" --version 2>/dev/null || true)" = "$name v$version" ]
}

platform() {
    case "$(uname -s)" in
        Darwin) os=darwin ;;
        Linux) os=linux ;;
        *) return 1 ;;
    esac
    case "$(uname -m)" in
        x86_64 | amd64) arch=amd64 ;;
        arm64 | aarch64) arch=arm64 ;;
        *) return 1 ;;
    esac
    printf '%s-%s\n' "$os" "$arch"
}

sha256() {
    if command -v sha256sum >/dev/null 2>&1; then
        sha256sum "$1" | awk '{ print $1 }'
    elif command -v shasum >/dev/null 2>&1; then
        shasum -a 256 "$1" | awk '{ print $1 }'
    else
        return 1
    fi
}

fetch() {
    curl -fsSL --proto '=https' --tlsv1.2 --retry 2 --connect-timeout 10 -o "$2" "$1"
}

# Downloads the release binary for this platform, verifies it and renames it
# over the managed binary. Sets reason on failure.
download() {
    if ! target=$(platform); then
        reason="there is no published binary for $(uname -s)/$(uname -m)"
        return 1
    fi
    if ! command -v curl >/dev/null 2>&1; then
        reason="curl is not installed"
        return 1
    fi
    asset="$name-$target"
    base="https://$module/releases/download/v$version"
    download_file="$home_dir/bin/.$asset.download.$$"
    checksums_file="$home_dir/bin/.checksums.download.$$"
    if ! fetch "$base/$asset" "$download_file" || ! fetch "$base/checksums.txt" "$checksums_file"; then
        reason="$asset could not be downloaded from the v$version release"
        return 1
    fi
    want=$(awk -v file="$asset" '$2 == file || $2 == "*" file { print $1; exit }' "$checksums_file")
    got=$(sha256 "$download_file" || true)
    if [ -z "$want" ] || [ "$want" != "$got" ]; then
        reason="the checksum of $asset did not match the release"
        return 1
    fi
    chmod 755 "$download_file"
    if ! reports_version "$download_file"; then
        reason="$asset did not report v$version"
        return 1
    fi
    if ! mv -f "$download_file" "$managed"; then
        reason="$managed could not be replaced"
        return 1
    fi
    download_file=
}

# Builds the same version with Go, keeping its paths and caches inside the
# managed folder, then renames the result over the managed binary.
go_install() {
    command -v go >/dev/null 2>&1 || return 1
    say "Could not download the board CLI: $reason. Building v$version with Go instead."
    stage_dir="$home_dir/bin/.go-install.$$"
    mkdir -p "$stage_dir"
    GOBIN="$stage_dir" \
        GOPATH="$home_dir/go" \
        GOMODCACHE="$home_dir/go/pkg/mod" \
        GOCACHE="$home_dir/go/cache" \
        GOFLAGS="${GOFLAGS:+$GOFLAGS }-modcacherw" \
        go install "$module/cmd/$name@v$version" >&2 || return 1
    [ -f "$stage_dir/$name" ] && [ -x "$stage_dir/$name" ] || return 1
    if ! mv -f "$stage_dir/$name" "$managed"; then
        reason="$managed could not be replaced"
        return 1
    fi
}

# Makes the managed binary match the plugin's version, or exits.
provision() {
    if [ -z "$managed" ] || [ -z "$version" ]; then
        say 'The board CLI cannot be installed: HOME or the plugin version is not set.'
        exit 1
    fi
    if reports_version "$managed"; then
        return 0
    fi
    mkdir -p "$home_dir/bin"
    if download; then
        say "Installed the board CLI v$version at $managed."
        return 0
    fi
    cleanup
    if go_install; then
        cleanup
        say "Installed the board CLI v$version at $managed."
        return 0
    fi
    cleanup
    if [ -f "$managed" ] && [ -x "$managed" ]; then
        say "Could not install the board CLI v$version: $reason. Continuing with the installed CLI."
        return 0
    fi
    found=$(platform || printf '%s/%s' "$(uname -s)" "$(uname -m)")
    if command -v go >/dev/null 2>&1; then
        say "Could not install the board CLI v$version for $found: $reason, and the Go build failed. Check your network, then rerun quickstart."
    else
        say "Could not install the board CLI v$version for $found: $reason. Go can build it instead: Install Go from https://go.dev/dl/, then rerun quickstart."
    fi
    exit 1
}

checkout=false
if [ -f go.mod ] && [ -d "cmd/$name" ] && grep -Fxq "module $module" go.mod; then
    checkout=true
fi

if [ "$command" = quickstart ]; then
    if [ "$checkout" = true ]; then
        exec ./quickstart.sh --offer-service=false "$@"
    fi
    provision
    cleanup
    exec "$managed" quickstart "$@"
fi

if [ -n "$managed" ] && [ -f "$managed" ] && [ -x "$managed" ]; then
    exec "$managed" "$command" "$@"
fi
if command -v "$name" >/dev/null 2>&1; then
    exec "$name" "$command" "$@"
fi
if [ "$checkout" = true ] && [ -x "bin/$name" ]; then
    exec "bin/$name" "$command" "$@"
fi

printf '%s\n' 'The board CLI is missing. Run the quickstart skill, then reload the plugin.' >&2
exit 1

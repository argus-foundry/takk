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
retry='rerun quickstart'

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
    curl -fsSL --proto '=https' --tlsv1.2 --retry 2 --connect-timeout 10 --max-time 300 -o "$2" "$1"
}

# Prints the release that $1 reports, such as 1.2.0, or fails.
release_of() {
    [ -f "$1" ] && [ -x "$1" ] || return 1
    reported=$("$1" --version 2>/dev/null) || return 1
    printf '%s\n' "$reported" | sed -n "s/^$name v\([0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)$/\1/p" | grep .
}

# Succeeds when release $1 is older than release $2.
older() {
    awk -v a="$1" -v b="$2" 'BEGIN {
        split(a, x, "."); split(b, y, ".")
        for (i = 1; i <= 3; i++) {
            if (x[i] + 0 < y[i] + 0) exit 0
            if (x[i] + 0 > y[i] + 0) exit 1
        }
        exit 1
    }'
}

# Succeeds when the managed binary is the plugin's release or a newer one.
is_current() {
    have=$(release_of "$managed") || return 1
    ! older "$have" "$version"
}

# Puts the new binary $1 in place. Over a working one it asks the new binary
# to do it, which also restarts an older server and goes back on failure; set
# swap_failed then, so nothing tries the same release again. A missing or
# broken binary is simply replaced.
swap_failed=false
data_option=
install_staged() {
    if release_of "$managed" >/dev/null; then
        if ! "$1" apply-update ${data_option:+--data-dir "$data_option"} "$managed" >&2; then
            swap_failed=true
            reason="the new binary could not replace the installed one"
            return 1
        fi
    elif ! mv -f "$1" "$managed"; then
        reason="$managed could not be replaced"
        return 1
    fi
}

# Downloads the release binary for this platform, verifies it and installs it
# as the managed binary. Sets reason on failure.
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
    install_staged "$download_file" || return 1
    download_file=
}

# Builds the same version with Go, keeping its paths and caches inside the
# managed folder, then installs the result as the managed binary.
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
    install_staged "$stage_dir/$name"
}

# Makes the managed binary match the plugin's version, or exits.
provision() {
    if [ -z "$managed" ] || [ -z "$version" ]; then
        say 'The board CLI cannot be installed: HOME or the plugin version is not set.'
        exit 1
    fi
    if is_current; then
        return 0
    fi
    mkdir -p "$home_dir/bin"
    if download; then
        say "Installed the board CLI v$version at $managed."
        return 0
    fi
    cleanup
    if [ "$swap_failed" = false ] && go_install; then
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
        say "Could not install the board CLI v$version for $found: $reason, and the Go build failed. Check your network, then $retry."
    else
        say "Could not install the board CLI v$version for $found: $reason. Go can build it instead: Install Go from https://go.dev/dl/, then $retry."
    fi
    exit 1
}

# Succeeds when the plugin is turned off for this session.
disabled() {
    case "$(printf '%s' "${TAKK_PLUGIN_DISABLED:-}" | awk '{ print tolower($1) }')" in
        1 | true | yes) return 0 ;;
        *) return 1 ;;
    esac
}

# Runs in the background: brings an older managed binary to the plugin's
# release, or records why it could not in the data directory.
upgrade() {
    trap cleanup EXIT
    trap 'exit 1' HUP INT TERM
    mkdir -p "$home_dir/bin"
    if download; then
        return 0
    fi
    cleanup
    if [ "$swap_failed" = false ] && go_install; then
        return 0
    fi
    # apply-update records its own, more exact, reason.
    case "$(cat "$data_dir/update-error" 2>/dev/null)" in
        "v$version "*) ;;
        *) printf 'v%s %s\n' "$version" "$reason" > "$data_dir/update-error" ;;
    esac
    say "Could not update the board CLI to v$version: $reason. The installed CLI is still in use."
}

# A release that failed to install is not tried again by the next sessions for
# an hour. Quickstart and the update command still try at once.
failed_recently() {
    case "$(cat "$data_dir/update-error" 2>/dev/null)" in
        "v$version "*) [ -n "$(find "$data_dir/update-error" -mmin -60 2>/dev/null)" ] ;;
        *) return 1 ;;
    esac
}

# The binary follows the plugin. This never delays the launch: the installed
# CLI serves this session while a newer one is fetched behind it. Only the
# managed binary follows; a checkout or other recorded CLI is left alone.
follow_plugin() {
    [ -n "$managed" ] && [ -n "$version" ] && [ -n "$data_dir" ] || return 0
    [ -f "$managed" ] && [ -x "$managed" ] || return 0
    if disabled; then
        return 0
    fi
    if [ -r "$data_dir/cli-path" ]; then
        recorded=$(cat "$data_dir/cli-path")
        if [ -x "$recorded" ] && [ ! "$recorded" -ef "$managed" ]; then
            return 0
        fi
    fi
    have=$(release_of "$managed") || return 0
    mkdir -p "$data_dir"
    data_option=${TAKK_DATA_DIR:-}
    if [ -f "$data_dir/update-pending" ]; then
        "$managed" apply-update ${data_option:+--data-dir "$data_option"} "$managed" </dev/null >>"$data_dir/update.log" 2>&1 &
    elif older "$have" "$version" && ! failed_recently; then
        (upgrade) </dev/null >>"$data_dir/update.log" 2>&1 &
    elif [ -r "$data_dir/update-error" ]; then
        failed=$(sed -n '1s/^v\([0-9.]*\) .*/\1/p' "$data_dir/update-error")
        older "$have" "$failed" || rm -f "$data_dir/update-error"
    fi
}

data_dir=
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
    if [ "$command" = mcp ]; then
        follow_plugin
    fi
    if [ -n "$data_dir" ] && [ -r "$data_dir/cli-path" ]; then
        cli=$(cat "$data_dir/cli-path")
        case "$cli" in
            /*) if [ -f "$cli" ] && [ -x "$cli" ]; then exec "$cli" "$command" "$@"; fi ;;
        esac
    fi
fi

checkout=false
if [ -f go.mod ] && [ -d "cmd/$name" ] && grep -Fxq "module $module" go.mod; then
    checkout=true
fi

if [ "$command" = quickstart ]; then
    if [ "$checkout" = true ]; then
        exec ./quickstart.sh --offer-service=false "$@"
    fi
    previous=
    for arg in "$@"; do
        case "$arg" in --data-dir=* | -data-dir=*) data_option=${arg#*=} ;; esac
        case "$previous" in --data-dir | -data-dir) data_option=$arg ;; esac
        previous=$arg
    done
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

# A fresh install: Claude Code starts this server before quickstart can run and
# does not start a failed one again, so install the CLI now and serve from it.
# Standard input holds the client's first request, so nothing here may read it.
if [ "$command" = mcp ] && ! disabled; then
    retry='run /reload-plugins in Claude Code'
    provision </dev/null
    cleanup
    exec "$managed" mcp "$@"
fi

printf '%s\n' 'The board CLI is missing. Run the quickstart skill, then run /reload-plugins in Claude Code.' >&2
exit 1

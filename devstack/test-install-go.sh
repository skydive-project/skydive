#!/bin/bash
# Offline test: run with bash devstack/test-install-go.sh.
set -e

is_service_enabled() { return 1; }
unset GO_VERSION
source "$(dirname "$0")/plugin.sh"

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export TMPDIR="$tmp"
GOROOT="$tmp/go root"
STACK_USER=stack
mkdir -p "$tmp/release/go/bin"
touch "$tmp/release/go/bin/go"
chmod +x "$tmp/release/go/bin/go"
tar -C "$tmp/release" -czf "$tmp/release.tar.gz" go

# Replace DevStack's system operations and serve a local tarball.
sudo() { [[ $1 == mkdir ]] && "$@"; }
safe_chown() { :; }
safe_chmod() { :; }
uname() { echo "$machine"; }
curl() {
    echo "${!#}" >> "$tmp/requests"
    [[ $1 == -*f* ]] || return 1
    while [[ $# -gt 0 && $1 != -o ]]; do shift; done
    [[ $# -ge 2 ]] || return 1
    cp "$tmp/release.tar.gz" "$2"
    return "$status"
}

machine=x86_64
status=22
if install_go; then echo 'Download error ignored' >&2; exit 1; fi
[[ ! -e "$GOROOT/bin/go" ]]
grep -Fxq 'https://go.dev/dl/go1.21.13.linux-amd64.tar.gz' "$tmp/requests"

# A failed run left the directory in place. Retrying must still install Go.
# An extraction that leaves a partial executable must not prevent a retry.
tar() {
    mkdir -p "$2/go/bin"
    touch "$2/go/bin/go"
    chmod +x "$2/go/bin/go"
    return 1
}
status=0
if install_go; then echo 'Extraction error ignored' >&2; exit 1; fi
unset -f tar
[[ ! -e "$GOROOT/bin/go" ]]

machine=aarch64
status=0
GO_VERSION=1.22.12
install_go
grep -Fxq 'https://go.dev/dl/go1.22.12.linux-arm64.tar.gz' "$tmp/requests"
[[ -x "$GOROOT/bin/go" && $(command -v go) == "$GOROOT/bin/go" ]]
install_go
[[ $(wc -l < "$tmp/requests") -eq 3 ]]

# DevStack sources the script. The final unstack check must not hide failure.
is_service_enabled() { return 0; }
wget() { :; }
unzip() { :; }
DEST="$tmp"
GOROOT="$tmp/failed"
status=22
if source "$(dirname "$0")/plugin.sh" stack pre-install; then
    echo 'Pre-install error ignored' >&2
    exit 1
fi

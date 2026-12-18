#!/bin/sh
# Validate the unit without installing it or starting any services.
set -eu
cd "$(dirname "$0")"
unit=skydive-allinone.service
grep -Fxq 'ExecStart=/usr/local/bin/skydive allinone' "$unit"
grep -Fxq 'Environment=SKYDIVE_ANALYZER_LISTEN=127.0.0.1:8082' "$unit"
grep -Fxq 'Environment=SKYDIVE_AGENT_LISTEN=127.0.0.1:8081' "$unit"
grep -Fxq 'Environment=SKYDIVE_ETCD_LISTEN=127.0.0.1:12379' "$unit"

# systemd-analyze checks that the executable exists, even for a source checkout.
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
sed 's|^ExecStart=/usr/local/bin/skydive |ExecStart=/bin/true |' "$unit" > "$tmp/$unit"
systemd-analyze verify "$tmp/$unit"

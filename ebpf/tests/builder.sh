#!/bin/sh
# Exercise architecture selection offline. No Docker daemon is needed.
set -eu
cd "$(dirname "$0")/.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
printf '%s\n' '#!/bin/sh' 'echo "$TEST_ARCH"' > "$tmp/uname"
chmod +x "$tmp/uname"
export PATH="$tmp:$PATH"
unset EBPF_BUILDER_MODE
check_builder() {
    arch=$1
    expected=$2
    shift 2
    output=$(TEST_ARCH="$arch" make -n docker-ebpf-build DOCKER_EBPF_BUILDER_IMAGE=test/builder:local "$@")
    echo "$output" | grep -Fq "docker $expected"
    echo "$output" | grep -Fq 'docker run'
    if echo "$output" | grep -Fq 'test/builder:local:latest'; then exit 1; fi
}

check_builder x86_64 'pull test/builder:local'
check_builder aarch64 'build -t test/builder:local'
check_builder ppc64le 'build -t test/builder:local'
check_builder s390x 'build -t test/builder:local'
check_builder aarch64 'pull test/builder:local' EBPF_BUILDER_MODE=pull
check_builder x86_64 'build -t test/builder:local' EBPF_BUILDER_MODE=build

#!/bin/sh
# Go tests of the current folder with a temporary HOME, so nothing touches the
# configuration of whoever runs them. Usage: scripts/test.sh [go test arguments]
set -u
GOPATH=$(go env GOPATH) GOCACHE=$(go env GOCACHE) GOMODCACHE=$(go env GOMODCACHE)
# A short path: the tests open Unix sockets inside, and those allow about 100 letters.
scratch=$(mktemp -d /tmp/yXXXXXX) && mkdir "$scratch/h" || exit 1
trap 'chmod -R u+w "$scratch"; rm -rf "$scratch"' EXIT
trap 'exit 130' INT TERM
[ $# -gt 0 ] || set -- ./...
env -u XDG_CONFIG_HOME -u XDG_DATA_HOME -u XDG_STATE_HOME -u XDG_CACHE_HOME -u CLAUDE_CONFIG_DIR \
  HOME="$scratch/h" TMPDIR="$scratch" GOPATH="$GOPATH" GOCACHE="$GOCACHE" GOMODCACHE="$GOMODCACHE" go test "$@"

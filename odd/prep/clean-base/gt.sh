#!/bin/bash
# gt.sh <dir> <out> <procs> <packages...> : go test with an isolated HOME and a system-only PATH
J=/home/engineer1ck/.claude/jobs/7b66a715/tmp; D=$1; O=$2; P=$3; shift 3
H=$(mktemp -d $J/iso/home/XXXX); T=$(mktemp -d $J/iso/tmp/XXXX); cd "$D" || exit 9
env -i HOME=$H TMPDIR=$T PATH=/usr/bin:/bin LANG=C.UTF-8 GOFLAGS=-mod=readonly GOPROXY=off GOTOOLCHAIN=local GOMODCACHE=/home/engineer1ck/go/pkg/mod GOCACHE=/home/engineer1ck/.cache/go-build DO_NOT_TRACK=1 GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.invalid GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.invalid nice -n 10 go test -p $P -timeout 20m "$@" > $O 2>&1; echo "EXIT $?" >> $O

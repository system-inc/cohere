#!/bin/bash
# Keeps a job's Go build cache to what this run's build read, before the cache is saved (#sre66t7).
#
#     go-cache-prune.sh mark     after the cache is restored, before anything builds
#     go-cache-prune.sh prune    after the build, before the cache is saved
#
# The repository's Actions cache has 10 GB, and a Go build cache restored and saved release after release keeps every
# generation of every package it ever compiled, until GitHub evicts whole caches to make room, the Swift scratches
# among them. Go marks an entry it reads by moving the entry's modification time forward, but only when that time is
# more than an hour old, so `mark` first sets every restored entry's time far back: any entry this run's build reads
# is then marked, and a new one is written with the current time. `prune` deletes the entries still carrying the old
# time, and prints the cache's size before and after. An entry a later build needs again is compiled again, since
# Go's cache is keyed by content; nothing stale can be read.
set -euo pipefail

cache=$(go env GOCACHE)
if command -v cygpath > /dev/null; then
    cache=$(cygpath -u "$cache")
fi
if [ ! -d "$cache" ]; then
    echo "there is no Go build cache at $cache, so there is nothing to $1"
    exit 0
fi
long_ago=200001010000

size() {
    du -sk "$cache" | cut -f1
}

case "${1:-}" in
    mark)
        find "$cache" -type f -path "$cache/[0-9a-f][0-9a-f]/*" -exec touch -t "$long_ago" {} +
        echo "marked the restored Go cache at $cache ($(($(size) / 1024)) MB) as unread"
        ;;
    prune)
        before=$(size)
        reference=$(mktemp)
        touch -t "$long_ago" "$reference"
        # An entry this run read or wrote is newer than the reference; one it never touched is not.
        find "$cache" -type f -path "$cache/[0-9a-f][0-9a-f]/*" ! -newer "$reference" -delete
        after=$(size)
        echo "pruned the Go cache at $cache to what this run read: $((before / 1024)) MB to $((after / 1024)) MB"
        ;;
    *)
        echo "usage: go-cache-prune.sh mark|prune" >&2
        exit 2
        ;;
esac

#!/bin/bash
# Proves each staged cohere-swift names the commit it was built from, was built from a tree the staging read
# as clean, and left no commit stamp behind.
#
#     check-swift-provenance.sh <checkout> <platform> [<platform> ...]
#     check-swift-provenance.sh "$GITHUB_WORKSPACE" darwin-arm64 darwin-x64
#
# <checkout> is the tree the release built cohere-swift in, and each platform's package is read from ./dist.
# The module's tests start no swift or git (#9q210cs), so the release's own build is where this is held. Each
# case prints `PASS` or `FAIL`:
#
# - The stamp reached the binary: cohere-swift's provenance names <checkout>'s `HEAD`. The release writes the
#   commit into ReleaseStamp.generated.swift and builds with `COHERE_RELEASE_STAMP`, and a build without it says
#   `dev`.
# - The stamp is no modification: <checkout> is clean as `git status --porcelain` reads it, and the provenance
#   says sourceTreeModified false. The stamp is written into the tree before the staging reads the tree's state
#   and is gitignored, so a read that counted it would say true. A checkout modified now fails rather than
#   passing unjudged: a cohere-swift built from it says modified, which no release should ship.
# - The stamp is gone from <checkout> after the build.
#
# What it cannot hold: that a tracked file edited after a build is read by the next build, which only editing
# and building again proves. SwiftPM's shared manifest cache answers from an earlier evaluation of
# the same manifest, and the release turns it off with `--manifest-cache none`. The release builds each binary
# once, from one tree, so proving it here would take another build of cohere-swift, minutes on a runner.
set -euo pipefail

checkout=$1
shift

commit=$(git -C "$checkout" rev-parse HEAD)
modified=$(git -C "$checkout" status --porcelain)
stamp="$checkout/swift_language/Sources/CohereSwift/Command/ReleaseStamp.generated.swift"
failed=0

for platform in "$@"; do
    binaries="dist/cohere-$platform/bin"
    # The contract the cohere beside it speaks, read as the release reads it, so cohere-swift answers its
    # provenance rather than refusing the flag.
    contract=$("$binaries/cohere" --version | sed -n 's/^ *swift contract: *//p')
    record=$("$binaries/cohere-swift" --contract "$contract" --version | head -1)
    echo "$platform: $record"
    # A record jq cannot read gives empty answers, which fail both cases below by name.
    built_from=$(printf '%s' "$record" | jq -r '.commit' 2>/dev/null || true)
    tree_modified=$(printf '%s' "$record" | jq -r '.sourceTreeModified' 2>/dev/null || true)

    if [ "$built_from" = "$commit" ]; then
        echo "PASS $platform: the stamp reached the binary, which names $commit"
    else
        echo "FAIL $platform: the binary names \"$built_from\", and this release builds $commit"
        failed=1
    fi

    if [ -n "$modified" ]; then
        echo "FAIL $platform: the checkout is modified now, so whether the stamp counted as a modification cannot be told:"
        echo "$modified"
        failed=1
    elif [ "$tree_modified" = false ]; then
        echo "PASS $platform: built from a clean tree with the stamp written, and it says the tree was clean"
    else
        echo "FAIL $platform: built from a clean tree with the stamp written, and it says sourceTreeModified \"$tree_modified\""
        failed=1
    fi
done

if [ -e "$stamp" ]; then
    echo "FAIL the stamp was left in the checkout after the build: $stamp"
    failed=1
else
    echo "PASS the stamp is gone from the checkout after the build"
fi

exit "$failed"

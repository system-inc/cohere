#!/bin/bash
# Proves the Mac package npm serves of a release on the Mac it is for (#rgqvfkz).
#
#     check-installed-mac.sh <version> <platform> <project> <tagged>
#     check-installed-mac.sh 0.2.1483 darwin-arm64 "$RUNNER_TEMP/consumer" "$GITHUB_WORKSPACE/tagged"
#
# <project> is where npm installed that version, and <tagged> a checkout of the tag it was released from, which says
# what it should be. release.yml proves the same of the package it staged, before it publishes; this proves what a user
# gets, on the Mac GitHub is shortest of, so it runs after publishing and as often as it takes to get one. Four things
# hold, each said by a line of its own:
#
#   what it is     the binary runs, and names the version, the tag's commit, the Go its changelog names, and the
#                  profile the tag holds
#   one pair       cohere-swift is of the same version and commit, and speaks the contract cohere does
#   Go             check-go-engine.sh: it finds a planted finding, and keeps the standard library between runs
#   Swift          check-swift-packages.sh: the compiler runs, and reports a planted type error
#
# It needs jq, a Go toolchain for the third and Xcode for the fourth. Every one is tried, whichever fails, so that one
# run says all that is wrong.
set -euo pipefail

version=$1
platform=$2
project=$(cd "$3" && pwd -P)
tagged=$(cd "$4" && pwd -P)
scripts=$(cd "$(dirname "$0")" && pwd -P)

failures=0
# expect <what> <wanted> <got> says whether a thing the package names is what the tag holds.
expect() {
    if [ -n "$2" ] && [ "$2" = "$3" ]; then
        echo "PASS $1 is $2"
    else
        echo "FAIL $1 is \"$3\", want \"$2\""
        failures=$((failures + 1))
    fi
}

# The proofs below read a package as release.yml stages it, from ./dist, so the installed one is laid out that way.
stage=$(mktemp -d)
# Gone when the script ends, stopped or not, since a developer's machine keeps its temporary folder for days. A file
# still held open is left, and never changes what the script says.
trap 'cd / && rm -rf "${stage:?}" || true' EXIT
mkdir "$stage/dist"
cp -R "$project/node_modules/@system-inc/cohere-$platform" "$stage/dist/"
binaries="$stage/dist/cohere-$platform/bin"

said=$("$binaries/cohere" --version 2>&1) || true
# named <field> prints what --version says of the field, whose lines are indented. A go: line at the margin is not one.
named() {
    printf '%s\n' "$said" | sed -n "s/^  *$1: *//p" | head -n 1
}
commit=$(git -C "$tagged" rev-parse HEAD)
expect "the version" "cohere $version" "$(printf '%s\n' "$said" | head -n 1)"
expect "the commit" "${commit:0:12}" "$(named commit)"
expect "the Go" "go$(bash "$scripts/release-go-version.sh" "$version" "$tagged/CHANGELOG.md" 2> /dev/null)" "$(named go)"
expect "the profile" "default.pgo, sha256 $(shasum -a 256 "$tagged/command/cohere/default.pgo" | cut -c 1-12)" \
    "$(named profile)"

contract=$(named "swift contract")
record=$("$binaries/cohere-swift" --contract "${contract:-none}" --version 2> /dev/null | head -n 1) || true
# recorded <field> prints a field of cohere-swift's provenance, and nothing when it gave none jq can read.
recorded() {
    printf '%s' "$record" | jq -r ".$1 // empty" 2> /dev/null || true
}
expect "cohere-swift's contract" "$contract" "$(recorded contract)"
expect "cohere-swift's version" "$version" "$(recorded version)"
expect "cohere-swift's commit" "$commit" "$(recorded commit)"

cd "$stage"
if bash "$scripts/check-go-engine.sh" "$platform"; then
    echo "PASS the installed package checks Go"
else
    echo "FAIL the installed package does not check Go as it must"
    failures=$((failures + 1))
fi
if bash "$scripts/check-swift-packages.sh" "$tagged" "$platform:--no-fix"; then
    echo "PASS the installed package checks Swift"
else
    echo "FAIL the installed package does not check Swift as it must"
    failures=$((failures + 1))
fi

if [ "$failures" -gt 0 ]; then
    echo "$failures proofs of $version failed on $platform"
    exit 1
fi
echo "every proof of $version passed on $platform"

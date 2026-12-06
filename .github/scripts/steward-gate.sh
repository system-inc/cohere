#!/bin/bash
# Keeps the release gate's steward between runs, and says when it may be run (#9h6mg67).
#
#     steward-gate.sh fresh <directory>     exit 0 when <directory>/steward was built from what `HEAD` holds
#     steward-gate.sh record <directory>    after a build of it there, write what it was built from
#     steward-gate.sh prove <directory>     after record, show fresh refusing each way a build goes stale
#
# release.yml's first job asks `steward binaries-changed` whether a release is due. Compiling steward to ask took
# 135 s of a 2.8-minute gate (0.2.632), and the answer itself takes about 2 s from git alone. So the job keeps the
# binary in GitHub's cache, beside the list of what it was built from: every directory of this repository that
# `go list -deps` names for it, the compiler's gitlink for any directory inside the compiler, the module and workspace
# files that pin everything else it links, and this script, so a change to how freshness is judged is judged again.
# Each is read as git's object at a revision, a tree for a directory, so an edit anywhere under one moves it. Those
# objects and the machine's system and architecture make the fingerprint.
#
# fresh runs the kept binary only when the fingerprint at `HEAD` is the one recorded beside it. A record that is
# missing, empty or unreadable, a path `HEAD` doesn't hold, or a binary that isn't there is stale, never fresh: an
# input this can't read is one it hasn't shown unchanged. The Go that built it isn't in the fingerprint, since reading
# it would need Go; go.mod is, so a new Go minor rebuilds, and a newer patch of the same minor doesn't.
set -euo pipefail

if [ "$#" -ne 2 ]; then
    echo "usage: steward-gate.sh fresh|record|prove <directory>" >&2
    exit 2
fi
verb=$1
directory=$2
script=.github/scripts/steward-gate.sh

digest() {
    if command -v sha256sum > /dev/null; then
        sha256sum | cut -d' ' -f1
    else
        shasum -a 256 | cut -d' ' -f1
    fi
}

# fingerprint <revision> <inputs file> prints the fingerprint of the inputs at revision, or fails naming the first
# path the revision doesn't hold.
fingerprint() {
    local revision=$1 inputs=$2 path object
    if [ ! -s "$inputs" ]; then
        echo "no inputs are recorded at $inputs" >&2
        return 1
    fi
    {
        uname -sm
        while IFS= read -r path; do
            if ! object=$(git rev-parse --verify --quiet "$revision:$path"); then
                echo "$revision holds no $path" >&2
                return 1
            fi
            printf '%s %s\n' "$object" "$path"
        done < "$inputs"
    } | digest
}

# fresh <directory> says whether the kept binary may answer for `HEAD`, and why not when it may not.
fresh() {
    local kept=$1 recorded now
    if [ ! -x "$kept/steward" ] || [ ! -s "$kept/fingerprint" ]; then
        echo "no steward is kept at $kept"
        return 1
    fi
    recorded=$(cat "$kept/fingerprint")
    if ! now=$(fingerprint HEAD "$kept/inputs"); then
        echo "the kept steward's inputs can't be read at HEAD, so it's rebuilt"
        return 1
    fi
    if [ "$now" != "$recorded" ]; then
        echo "what steward is built from moved since the kept one was built, so it's rebuilt"
        return 1
    fi
    echo "the kept steward was built from what HEAD holds (fingerprint ${now:0:12})"
}

# record <directory> writes the inputs of a steward just built into it, and their fingerprint at `HEAD`.
record() {
    local kept=$1 root submodules listed relative inside submodule
    root=$(pwd -P)
    submodules=$(git config --file .gitmodules --get-regexp '^submodule\..*\.path$' | cut -d' ' -f2)
    {
        # Every platform a release runs steward on: the gate and the Linux jobs run this binary, and release.yml's
        # steward-darwin-x64 cross-builds the Intel Mac's under the same fingerprint, so an input only one platform
        # reads still moves it (#dypwb4p).
        for platform in linux/amd64 darwin/amd64 darwin/arm64; do
            GOOS=${platform%/*} GOARCH=${platform#*/} CGO_ENABLED=0 \
                go list -deps -f '{{if not .Standard}}{{.Dir}}{{end}}' ./command/steward
        done | sort -u | while IFS= read -r listed; do
            listed=$(cd "$listed" && pwd -P)
            case "$listed" in
                "$root") relative=. ;;
                "$root"/*) relative=${listed#"$root"/} ;;
                # A module from the module cache, which go.mod and go.sum pin.
                *) continue ;;
            esac
            inside=""
            for submodule in $submodules; do
                case "$relative" in
                    "$submodule" | "$submodule"/*) inside=$submodule ;;
                esac
            done
            printf '%s\n' "${inside:-$relative}"
        done
        for file in go.mod go.sum go.work go.work.sum "$script"; do
            if git cat-file -e "HEAD:$file" 2> /dev/null; then
                printf '%s\n' "$file"
            fi
        done
    } | sort -u > "$kept/inputs"
    fingerprint HEAD "$kept/inputs" > "$kept/fingerprint"
    echo "steward is built from $(wc -l < "$kept/inputs" | tr -d ' ') paths, fingerprint $(cut -c1-12 "$kept/fingerprint")"
}

failures=0
pass() { echo "PASS $1"; }
fail() {
    echo "FAIL $1"
    failures=$((failures + 1))
}

# prove <directory> shows, against the record just written, that fresh says yes only for what it should.
prove() {
    local kept=$1 scratch changed parent
    scratch=$(mktemp -d)
    trap 'rm -f "$scratch/steward" "$scratch/inputs" "$scratch/fingerprint"; rmdir "$scratch"' RETURN

    if fresh "$kept" > /dev/null; then
        pass "the binary just built and recorded is fresh"
    else
        fail "the binary just built and recorded is not fresh"
    fi

    if fresh "$scratch" > /dev/null; then
        fail "a directory holding no record reads as fresh"
    else
        pass "a directory holding no record is stale"
    fi

    cp "$kept/steward" "$kept/fingerprint" "$scratch/"
    : > "$scratch/inputs"
    if fresh "$scratch" > /dev/null; then
        fail "an empty record reads as fresh"
    else
        pass "an empty record is stale"
    fi

    { cat "$kept/inputs"; echo "a/path/no/commit/holds"; } > "$scratch/inputs"
    fingerprint HEAD "$kept/inputs" > "$scratch/fingerprint"
    if fresh "$scratch" > /dev/null; then
        fail "a record naming a path HEAD doesn't hold reads as fresh"
    else
        pass "a record naming a path HEAD doesn't hold is stale"
    fi

    # The newest commit that moved one of the inputs, against its parent: built at the parent, the binary
    # would be stale at HEAD. Read from the history, so it's a real change to a real input.
    changed=$(xargs git log -1 --format=%H HEAD -- < "$kept/inputs")
    parent=$(git rev-parse --verify --quiet "$changed^" || true)
    if [ -z "$parent" ]; then
        fail "no commit in this history moved an input and has a parent, so staleness is unshown"
    elif [ "$(fingerprint "$parent" "$kept/inputs" 2> /dev/null || echo unreadable)" = "$(cat "$kept/fingerprint")" ]; then
        fail "built at ${parent:0:12}, before ${changed:0:12} moved an input, a binary would read as fresh"
    else
        pass "built at ${parent:0:12}, before ${changed:0:12} moved an input, a binary is stale"
    fi

    if [ "$failures" -gt 0 ]; then
        echo "$failures of the gate's freshness proofs failed"
        return 1
    fi
}

case "$verb" in
    fresh) fresh "$directory" ;;
    record) record "$directory" ;;
    prove) prove "$directory" ;;
    *)
        echo "usage: steward-gate.sh fresh|record|prove <directory>" >&2
        exit 2
        ;;
esac

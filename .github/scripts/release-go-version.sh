#!/bin/bash
# Prints the Go a release of cohere is built with, read from that version's section of CHANGELOG.md, and says on
# standard error when go.dev lists a newer one (#v68jygt, #c5e2s7p).
#
#     release-go-version.sh <version> [<changelog>] [<release listing>]
#     release-go-version.sh 0.2.0
#
# A released cohere lists packages in process only when the user's go is the exact patch the release was
# built with, and otherwise falls back to go list children, about 3 s of wall at cohere's root (#10jd42n). The
# newest patch is the one most users who keep up run, so a cut builds with it, and its changelog names it so a
# user can match it. The changelog is the one place the version is written: release.yml installs exactly what
# this prints, so the notes and the binary cannot disagree. go.mod names only the minor, and gets no toolchain
# line, since that would send every developer's go to download one.
#
# The section is the release's series, `## 0.2` for 0.2.N (#xf57an5): a release is cut for every merge that
# changes a binary, so no release has a section of its own, and a prerelease rehearsal reads its release's series.
# It holds a line that opens `Built with go1.<minor>.<patch>`, checked against go.dev's listing of stable releases,
# unless a file of that listing is given, which is how the script is tried without the network.
#
# A Go go.dev doesn't list as stable is refused, since a release names what a user can install. A newer patch or
# minor on go.dev never holds a release back: cohere moves to a new Go by a change that moves every pin together and
# integrates on it (#c5e2s7p), so until that lands, the release goes out on the last Go it was proven on, and this
# says which newer one is waiting.
set -euo pipefail

version=${1:?the version, like 0.2.0}
changelog=${2:-CHANGELOG.md}
listing=${3:-}

release=${version%%-*}
series=${release%.*}
section=$(awk -v heading="## $series" '
    index($0, "## ") == 1 { inside = ($0 == heading) ; next }
    inside { print }
' "$changelog")
if [ -z "$section" ]; then
    echo "release-go-version: $changelog has no section \`## $series\`, so there is no Go named to build $version with" >&2
    exit 1
fi
named=$(printf '%s\n' "$section" | sed -n 's/^Built with \(go1\.[0-9][0-9]*\.[0-9][0-9]*\)\([^0-9].*\)\{0,1\}$/\1/p')
case $(printf '%s\n' "$named" | grep -c .) in
    1) ;;
    0)
        echo "release-go-version: the \`## $series\` section of $changelog names no Go. Add a line \`Built with go1.N.P.\` naming the newest patch on go.dev/dl, which release.yml then installs" >&2
        exit 1
        ;;
    *)
        echo "release-go-version: the \`## $series\` section of $changelog names more than one Go ($(printf '%s' "$named" | tr '\n' ' ')), so which one builds it is not said" >&2
        exit 1
        ;;
esac

if [ -n "$listing" ]; then
    stable=$(jq -r '.[] | select(.stable) | .version' "$listing")
else
    stable=$(curl --fail --silent --show-error --retry 3 'https://go.dev/dl/?mode=json&include=all' | jq -r '.[] | select(.stable) | .version')
fi
minor=${named%.*}
newest=$(printf '%s\n' "$stable" | grep -E "^${minor//./\\.}\.[0-9]+$" | sort -t. -k3,3n | tail -n 1)
if [ -z "$newest" ]; then
    echo "release-go-version: go.dev lists no stable $minor patch, so $named, which $changelog names, is not one either" >&2
    exit 1
fi
if ! printf '%s\n' "$stable" | grep -qxF "$named"; then
    echo "release-go-version: $changelog builds $version with $named, which go.dev doesn't list as stable" >&2
    exit 1
fi
latest=$(printf '%s\n' "$stable" | grep -E '^go1\.[0-9]+\.[0-9]+$' | sort -t. -k2,2n -k3,3n | tail -n 1)
if [ "$named" != "$newest" ]; then
    echo "release-go-version: $version builds with $named, and go.dev lists $newest, which waits for the change that moves cohere to it" >&2
elif [ "$named" != "$latest" ]; then
    echo "release-go-version: $version builds with $named, and go.dev lists $latest, which waits for the change that moves cohere to it" >&2
fi
printf '%s\n' "${named#go}"

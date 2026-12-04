#!/bin/bash
# Picks the version a release of cohere publishes, 0.2.N, and says which rule picked it (#bk1rvy9).
#
#     release-version.sh                          in a checkout with main's history and tags: prints N, then why
#     release-version.sh choose <number> [<last>] the rule alone: the highest merged pull request and the last release
#     release-version.sh check                    the rule's cases, each compared with what choose prints
#
# N is the highest pull request number merged into main, when that is above the last release. The queue merges out of
# number order, so a merge can bring no higher number than the last release: #588 merged after 0.2.612 was out, and
# #674 after 0.2.708. Such a merge's binaries still changed, so it still publishes, as the next number above the last
# release, and versions stay unique and increasing. Before this, it published nothing and its change waited, silently,
# for the next higher-numbered merge.
#
# The last release is the highest 0.2.N among the repository's tags and the versions npm serves, so a release whose
# page and tag were never made (0.2.644, Dec 3) is still counted, and its number is never published twice: npm refuses
# a version it has, and the run would fail at publish. release.yml's plan runs `check` before it picks, so a rule that
# stopped holding its cases fails the release that would have used it.
set -euo pipefail

# choose prints the N a release takes, a tab, and the rule that picked it, from the highest merged pull request number
# and the last release's N, empty when nothing has been released.
choose() {
    local number=$1 last=${2:-}
    if [ -z "$last" ] || [ "$number" -gt "$last" ]; then
        printf '%s\t%s\n' "$number" "pull request #$number, the highest merged, is above the last release"
    else
        printf '%s\t%s\n' "$((last + 1))" "pull request #$number, the highest merged, is no higher than the last \
release, 0.2.$last, so this release is the next number above it"
    fi
}

check() {
    local failed=0 number last expected got
    # Each case is the highest merged pull request, the last release (- for none), and the N it must take.
    while read -r number last expected; do
        [ "$last" = - ] && last=
        got=$(choose "$number" "$last" | cut -f1)
        if [ "$got" != "$expected" ]; then
            echo "release-version: #$number after 0.2.${last:-nothing} chose $got, where it must take $expected" >&2
            failed=1
        fi
    done <<'CASES'
720 717 720
712 717 718
713 718 719
588 612 613
717 717 718
1 - 1
CASES
    # The third row is the second of two lower merges in a row: 712 took 718, so 713 takes 719.
    if [ "$failed" -ne 0 ]; then
        exit 1
    fi
    echo "release-version: every case takes the number it must"
}

highest_released() {
    local tags published
    tags=$(git tag --list 'v0.2.*' | sed -n 's/^v0\.2\.\([0-9][0-9]*\)$/\1/p')
    if ! published=$(npm view @system-inc/cohere versions --json 2> /dev/null); then
        echo "release-version: npm didn't answer which versions of @system-inc/cohere it serves, so the last release" \
            "can't be told and nothing is picked" >&2
        exit 1
    fi
    published=$(printf '%s\n' "$published" | sed -n 's/^[[:space:]]*"0\.2\.\([0-9][0-9]*\)",\{0,1\}$/\1/p')
    printf '%s\n%s\n' "$tags" "$published" | grep . | sort -n | tail -n 1 || true
}

case ${1:-} in
    choose)
        choose "${2:?the highest merged pull request number}" "${3:-}"
        ;;
    check)
        check
        ;;
    "")
        # The queue's merge commits on the first-parent line, so a commit a pull request brought along never counts.
        number=$(git log --first-parent --format=%s HEAD |
            sed -n 's/^Merge pull request #\([0-9][0-9]*\) .*/\1/p' | sort -n | tail -n 1)
        if [ -z "$number" ]; then
            echo "release-version: main's first-parent history holds no merged pull request, so there is no N" >&2
            exit 1
        fi
        choose "$number" "$(highest_released)"
        ;;
    *)
        echo "release-version: unknown command $1; it takes choose, check or nothing" >&2
        exit 2
        ;;
esac

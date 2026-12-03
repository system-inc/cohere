#!/bin/bash
# Makes a published version's tag and GitHub release, and can be run again until it has (#2hh3684).
#
#     release-page.sh latest <version>                  prints true when <version> is the newest release, else false
#     release-page.sh check-sums <version>              refuses ./dist/SHA256SUMS unless npm serves the same file
#     release-page.sh create <version> <commit|--tag>   the page, made once, or found already made the same
#
# release.yml's release-page job runs `create` after npm has the packages, in a job of its own, so a page that fails
# is finished by re-running that job alone, never by publishing again: npm refuses a version twice. On 0.2.644 the
# page step got HTTP 403 "Resource not accessible by integration" after npm had every package, and the run ended
# with no tag, no page and no installs, so the page was made by hand. Run from the directory holding ./dist.
#
# create refuses, before it makes anything, a ./dist/SHA256SUMS that differs from the copy inside the dispatcher npm
# serves for the version: the page's checksums are the ones a reader checks an install against, so they must be the
# ones the install carries. It marks the release Latest only when no release is newer, so a page made late for an
# older version never takes Latest from a newer one, which the hand repair of 0.2.644 did. Each attempt that fails
# prints gh's whole answer, so a cause can be named from the log rather than guessed.
set -euo pipefail

repository=${GITHUB_REPOSITORY:-system-inc/cohere}

# release_tags prints every tag of a release, not a prerelease, as `v<major>.<minor>.<patch>`, from the repository's
# own tags.
release_tags() {
    gh api --paginate "repos/$repository/git/matching-refs/tags/v" --jq '.[].ref' |
        sed -n 's|^refs/tags/\(v[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)$|\1|p'
}

latest() {
    local version=$1 newest
    newest=$({ release_tags; echo "v$version"; } | sort -t. -k1.2,1n -k2,2n -k3,3n | tail -n 1)
    if [ "$newest" = "v$version" ]; then
        echo true
    else
        echo false
    fi
}

# check_sums waits up to wait seconds for npm to serve the version's dispatcher, then compares its SHA256SUMS with
# ./dist's. npm has served a version 12 minutes after publishing it (0.2.611), so the wait is long.
check_sums() {
    local version=$1 wait=${PAGE_NPM_WAIT_SECONDS:-1800} scratch waited=0
    if [ ! -s dist/SHA256SUMS ]; then
        echo "there is no dist/SHA256SUMS here to make a page from"
        return 1
    fi
    scratch=$(mktemp -d)
    until (cd "$scratch" && npm pack "@system-inc/cohere@$version" --silent > packed 2> /dev/null); do
        if [ "$waited" -ge "$wait" ]; then
            echo "npm doesn't serve @system-inc/cohere@$version after ${wait} s, so its checksums can't be compared"
            return 1
        fi
        sleep 20
        waited=$((waited + 20))
    done
    tar -xzf "$scratch/$(cat "$scratch/packed")" -C "$scratch" package/SHA256SUMS
    if ! cmp -s dist/SHA256SUMS "$scratch/package/SHA256SUMS"; then
        echo "dist/SHA256SUMS differs from the one npm serves inside @system-inc/cohere@$version, so no page is made:"
        diff dist/SHA256SUMS "$scratch/package/SHA256SUMS" || true
        return 1
    fi
    echo "dist/SHA256SUMS is the one npm serves inside @system-inc/cohere@$version"
}

create() {
    local version=$1 target=$2 made sums is_latest attempt answer where
    if made=$(gh release view "v$version" --repo "$repository" --json tagName --jq .tagName 2> /dev/null); then
        # Made by an earlier attempt: the same page if its checksums are these, which is all a re-run needs.
        sums=$(mktemp)
        gh release download "v$version" --repo "$repository" --pattern SHA256SUMS --output "$sums" --clobber
        if cmp -s dist/SHA256SUMS "$sums"; then
            echo "the release $made is already made with these checksums"
            return 0
        fi
        echo "the release $made already exists with other checksums, so it is left as it is"
        return 1
    fi

    check_sums "$version"
    is_latest=$(latest "$version")
    if [ "$target" = "--tag" ]; then
        where=(--verify-tag)
    else
        where=(--target "$target")
    fi
    for attempt in 1 2 3; do
        if answer=$(gh release create "v$version" dist/SHA256SUMS "${where[@]}" \
            --repo "$repository" \
            --title "cohere $version" \
            --notes-file dist/release-notes.md \
            --latest="$is_latest" 2>&1); then
            echo "$answer"
            echo "made the release v$version (Latest: $is_latest)"
            return 0
        fi
        echo "attempt $attempt of 3 to make the release v$version failed, in gh's words:"
        echo "$answer"
        if [ "$attempt" -lt 3 ]; then
            sleep $((attempt * 30))
        fi
    done
    echo "no release v$version after 3 attempts; re-run this job alone to try again"
    return 1
}

case "${1:-}" in
    latest)
        [ "$#" -eq 2 ] || { echo "usage: release-page.sh latest <version>" >&2; exit 2; }
        latest "$2"
        ;;
    check-sums)
        [ "$#" -eq 2 ] || { echo "usage: release-page.sh check-sums <version>" >&2; exit 2; }
        check_sums "$2"
        ;;
    create)
        [ "$#" -eq 3 ] || { echo "usage: release-page.sh create <version> <commit|--tag>" >&2; exit 2; }
        create "$2" "$3"
        ;;
    *)
        echo "usage: release-page.sh latest|check-sums|create ..." >&2
        exit 2
        ;;
esac

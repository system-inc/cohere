#!/bin/bash
# Deletes main's Actions caches that a newer one of the same family has superseded, keeping the newest two (#sre66t7).
#
#     cache-supersede.sh [--dry-run]
#
# A family is a cache key with its commit and its content hashes taken off the end: a key's trailing 40-hex commit,
# then its trailing 64-hex hash, so `go-darwin-arm64-1.27.4-<go.sum>-<commit>` and every other commit's copy are one
# family, and `cohere-swift-darwin-x64-<toolchain>-<Package.resolved>-<commit>` is one family per runner image. The
# repository has 10 GB of cache, and old generations left in it push out the ones a release restores, the Swift
# scratches first. Two are kept per family whose keys name a commit, so a release still running can always restore
# the copy it found when it started. Only main's caches are read: a branch's caches are the branch's own.
set -euo pipefail

dry_run=false
if [ "${1:-}" = "--dry-run" ]; then
    dry_run=true
fi
repository=${GITHUB_REPOSITORY:-system-inc/cohere}

listing=$(mktemp)
gh api --paginate "repos/$repository/actions/caches?ref=refs/heads/main&per_page=100" \
    --jq '.actions_caches[] | "\(.created_at)\t\(.id)\t\(.size_in_bytes)\t\(.key)"' > "$listing"

# Newest first: each family keeps its newest two, or its newest one when that key names no commit, since every
# release then restores that same key and an older copy is never the one a running release found.
# Perl, not awk: the awk on a runner, and on a Mac, reads `{40}` as text rather than a count.
superseded=$(sort -r "$listing" |
    perl -F'\t' -lane '($family = $F[3]) =~ s/-[0-9a-f]{40}$//; $family =~ s/-[0-9a-f]{64}$//;
        $keep{$family} //= ($F[3] =~ /-[0-9a-f]{40}$/) ? 2 : 1;
        print join("\t", @F[1, 2, 3]) if ++$seen{$family} > $keep{$family}')

total=$(awk -F'\t' '{ sum += $3 } END { print int(sum / 1048576) }' "$listing")
freed=0
count=0
while IFS=$'\t' read -r id bytes key; do
    [ -z "$id" ] && continue
    if [ "$dry_run" = true ]; then
        echo "would delete $key ($((bytes / 1048576)) MB)"
    else
        gh api -X DELETE "repos/$repository/actions/caches/$id" > /dev/null
        echo "deleted $key ($((bytes / 1048576)) MB)"
    fi
    freed=$((freed + bytes / 1048576))
    count=$((count + 1))
done <<< "$superseded"
echo "main's caches held $total MB; $count superseded, $freed MB, leaving $((total - freed)) MB"

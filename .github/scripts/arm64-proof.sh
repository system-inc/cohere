#!/bin/bash
# Holds a release until its darwin-arm64 package, built on an Intel Mac, has been proven on an Apple silicon one
# (#wb3mv9z).
#
#     arm64-proof.sh prove <run id> [--post]   on an Apple silicon Mac: proves the package that release run built, and
#                                              with --post says so on its commit, which lets the run publish it
#     arm64-proof.sh wait <tar>                in release.yml: waits for that word about this very file
#     arm64-proof.sh check                     the cases of both, each against a stand-in GitHub and Apple
#
# GitHub's Apple silicon Macs run short, and a release that got none published nothing: on Dec 23, 25 of 57 asks were
# refused. Its Intel Macs build the same package, sign it and have Apple notarize it, but can't run it, and a binary
# nobody ran must never reach npm. So while the repository variable `ARM64_ON_INTEL` is `true`, release.yml builds it on
# Intel and stops before npm until somebody has run it.
#
# The word is a commit status on the release's commit, named for the run, holding the sha256 of the tar the run built.
# Only one the prover's account wrote counts, and publish compares the file it is about to publish with that sha256, so
# what was proven is what ships. No runner of ours is registered with GitHub, and no secret leaves it.
#
# `prove` is what release.yml's Apple silicon build proves of itself, through check-installed-mac.sh: the binary runs
# and names its version, commit, Go and profile, both binaries speak one contract, and Go and Swift are each checked
# with a planted finding. It reads the signature and Apple's notarization too. It needs gh, jq, Xcode, and the Go the
# release is built with, first on PATH.
#
# A failure it posts ends the release, so it posts one only for a package that is wrong. When Apple or GitHub couldn't
# be asked, it says so, posts nothing and exits 3, and the release goes on waiting for somebody to prove it again.
set -euo pipefail

repository=${GITHUB_REPOSITORY:-system-inc/cohere}
prover=kirkouimet
artifact=platform-darwin-arm64

# context_of prints the name of the status that speaks for a run.
context_of() {
    echo "arm64-proof/$1"
}

# statuses_of prints a commit's statuses of one name that the prover wrote, the newest first: each one's state and what
# it says. Replaced in check.
statuses_of() {
    gh api "repos/$repository/commits/$1/statuses?per_page=100" \
        --jq ".[] | select(.context == \"$2\" and .creator.login == \"$prover\") | [.state, .description] | @tsv"
}

# pause waits between reads. Replaced in check by nothing.
pause() {
    sleep "$1"
}

sum_of() {
    shasum -a 256 "$1" | cut -d' ' -f1
}

# wait_for_proof returns 0 once the newest word about the run is that this file passed, and 1 when it is that it
# failed, or speaks of another file, or when none came in the time given.
wait_for_proof() {
    local tar=$1 attempts=${2:-240} interval=${3:-15} sum context attempt state said
    sum=$(sum_of "$tar")
    context=$(context_of "${GITHUB_RUN_ID:?}")
    echo "waiting for $context on ${GITHUB_SHA:?}, about $sum"
    echo "on an Apple silicon Mac: bash .github/scripts/arm64-proof.sh prove $GITHUB_RUN_ID --post"
    for ((attempt = 1; attempt <= attempts; attempt++)); do
        state=""
        # A read GitHub failed is asked again, as an answer that hasn't come.
        IFS=$'\t' read -r state said < <(statuses_of "$GITHUB_SHA" "$context") || true
        case "$state" in
            success)
                if [[ "$said" == *"$sum"* ]]; then
                    echo "proven on Apple silicon: $said"
                    return 0
                fi
                echo "the proof speaks of another file, so this one is not published: $said"
                return 1
                ;;
            failure | error)
                echo "it failed on Apple silicon, so it is not published: $said"
                return 1
                ;;
        esac
        [ "$attempt" -eq "$attempts" ] || pause "$interval"
    done
    echo "no proof came in $((attempts * interval / 60)) minutes, so nothing is published"
    return 1
}

# signed_here says whether a binary's own signature holds, by a Developer ID certificate. It asks nobody.
# Replaced in check.
signed_here() {
    codesign --verify --strict "$1" && [[ "$(codesign -dvv "$1" 2>&1)" == *"Authority=Developer ID Application: "* ]]
}

# gatekeeper_accepts says whether this Mac takes a binary as notarized. It asks Apple, and says "rejected" both of one
# Apple never notarized and of one it couldn't ask about. Replaced in check.
gatekeeper_accepts() {
    [[ "$(spctl -a -vv -t install "$1" 2>&1)" == *"source=Notarized Developer ID"* ]]
}

# ticket_answer prints what Apple's notary service says of a binary's ticket, from where Apple's own stapler reads it,
# or nothing when it couldn't be asked. Replaced in check.
ticket_answer() {
    local hash
    hash=$(codesign -dvvv "$1" 2>&1 | sed -n 's/^CDHash=//p')
    curl -s --fail --max-time 20 -H 'Content-Type: application/json' \
        --data "{\"records\":[{\"recordName\":\"2/2/$hash\"}]}" \
        https://api.apple-cloudkit.com/database/1/com.apple.gk.ticket-delivery/production/public/records/lookup || true
}

# notarization_of returns 0 for a binary that is signed and that this Mac takes as notarized, 1 for one that isn't
# signed or that Apple still holds no ticket for at the third look, and 3 when three looks couldn't tell. Only
# Gatekeeper's yes is a pass: Apple's record says no more than whether its refusal means anything. One look without a
# ticket refuses nothing, since a package is proven within minutes of Apple accepting it, and its ticket can come after.
notarization_of() {
    local binary=$1 name attempt ticket
    name=$(basename "$binary")
    if ! signed_here "$binary"; then
        echo "FAIL $name is not signed by a Developer ID certificate"
        return 1
    fi
    for attempt in 1 2 3; do
        [ "$attempt" -eq 1 ] || pause 20
        if gatekeeper_accepts "$binary"; then
            echo "PASS $name is signed, and notarized by Apple"
            return 0
        fi
        ticket=$(ticket_answer "$binary")
    done
    if [[ "$ticket" == *NOT_FOUND* ]]; then
        echo "FAIL $name is signed, and Apple holds no notarization of it"
        return 1
    fi
    echo "UNKNOWN $name is signed, and this Mac couldn't learn from Apple whether it is notarized"
    return 3
}

# fetch_commit fetches one commit of the repository into a checkout. Replaced in check.
fetch_commit() {
    # A connection that stands still for 30 seconds is dead, and git would wait on it for good.
    GIT_HTTP_LOW_SPEED_LIMIT=1000 GIT_HTTP_LOW_SPEED_TIME=30 \
        git -C "$1" fetch -q --depth 1 "https://github.com/$repository" "$2"
}

# fetch_patiently fetches a commit, three tries in all, and returns 3 when none finished.
fetch_patiently() {
    local attempt
    for attempt in 1 2 3; do
        [ "$attempt" -eq 1 ] || pause 10
        ! fetch_commit "$1" "$2" || return 0
    done
    echo "UNKNOWN $2 couldn't be fetched from GitHub in three tries"
    return 3
}

prove() {
    local run=$1 post=${2:-} scripts scratch commit version tar sum package status=0 unknown=0 answer
    if [ "$(uname -sm)" != "Darwin arm64" ]; then
        echo "this is $(uname -sm), and the package must be run on an Apple silicon Mac"
        exit 1
    fi
    scripts=$(cd "$(dirname "$0")" && pwd -P)
    scratch=$(mktemp -d)
    # shellcheck disable=SC2064
    trap "cd / && rm -rf '${scratch:?}' || true" EXIT
    commit=$(gh api "repos/$repository/actions/runs/$run" \
        --jq 'select(.head_branch == "main" and .event == "push") | .head_sha')
    if [ -z "$commit" ]; then
        echo "run $run is not a push to main, so it is no release"
        exit 1
    fi
    gh run download "$run" -R "$repository" --name "$artifact" --dir "$scratch"
    tar=$scratch/$artifact.tar
    sum=$(sum_of "$tar")
    echo "run $run built $sum from $commit"

    # Laid out as npm installs it, beside a checkout of the commit, which says what the package should be.
    mkdir -p "$scratch/unpacked" "$scratch/home" "$scratch/project/node_modules/@system-inc"
    tar -xf "$tar" -C "$scratch/unpacked"
    package=$scratch/project/node_modules/@system-inc/cohere-darwin-arm64
    mv "$scratch/unpacked/dist/cohere-darwin-arm64" "$package"
    version=$(jq -r .version "$package/package.json")
    git init -q "$scratch/tagged"
    fetch_patiently "$scratch/tagged" "$commit" || exit 3
    git -C "$scratch/tagged" checkout -q FETCH_HEAD

    for binary in cohere cohere-swift; do
        answer=0
        notarization_of "$package/bin/$binary" || answer=$?
        case "$answer" in
            0) ;;
            3) unknown=1 ;;
            *) status=1 ;;
        esac
    done
    # With a home of its own, so nothing this Mac's user keeps stands in for what a new user has.
    HOME=$scratch/home bash "$scripts/check-installed-mac.sh" "$version" darwin-arm64 "$scratch/project" \
        "$scratch/tagged" || status=1

    if [ "$status" -eq 0 ] && [ "$unknown" -ne 0 ]; then
        echo "nothing here is wrong, and not all of it could be asked, so nothing is posted: prove it again"
        return 3
    fi
    if [ "$post" = --post ]; then
        local state=success
        [ "$status" -eq 0 ] || state=failure
        gh api --method POST "repos/$repository/statuses/$commit" -f state="$state" -f context="$(context_of "$run")" \
            -f description="$version darwin-arm64 $sum" --jq '"said \(.state) as \(.creator.login): \(.description)"'
    fi
    return "$status"
}

check() {
    local failed=0 scratch sum
    scratch=$(mktemp -d)
    echo package > "$scratch/tar"
    sum=$(sum_of "$scratch/tar")
    # expect <case> <exit> <reads> <the answer to each read, in turn, the last one repeated>...
    expect() {
        local name=$1 wanted=$2 reads=$3 got=0
        shift 3
        : > "$scratch/reads"
        (
            export GITHUB_RUN_ID=7 GITHUB_SHA=abc
            answers=("$@")
            pause() { :; }
            statuses_of() {
                echo "$1 $2" >> "$scratch/reads"
                local n
                n=$(wc -l < "$scratch/reads")
                [ "$n" -le "${#answers[@]}" ] || n=${#answers[@]}
                printf '%b' "${answers[$((n - 1))]}"
            }
            wait_for_proof "$scratch/tar" 4 15
        ) > "$scratch/log" || got=$?
        if [ "$got" -ne "$wanted" ] || [ "$(wc -l < "$scratch/reads")" -ne "$reads" ] ||
            grep -qv '^abc arm64-proof/7$' "$scratch/reads"; then
            echo "arm64-proof: $name exited $got after $(wc -l < "$scratch/reads") reads, want $wanted after $reads" >&2
            failed=1
        fi
    }
    expect "a proof of this file" 0 1 "success\t0.2.9 darwin-arm64 $sum\n"
    expect "a proof that comes later" 0 3 "" "" "success\t0.2.9 darwin-arm64 $sum\n"
    expect "a proof of another file" 1 1 "success\t0.2.9 darwin-arm64 ${sum/[0-9a-f]/x}\n"
    expect "a file that failed" 1 1 "failure\t0.2.9 darwin-arm64 $sum\n"
    expect "a second proof that failed, after one that passed" 1 1 "failure\t0.2.9 $sum\nsuccess\t0.2.9 $sum\n"
    expect "a proof still being made" 0 2 "pending\t0.2.9 $sum\n" "success\t0.2.9 $sum\n"
    expect "no proof at all" 1 4 ""

    # expect_notarization <case> <exit> <signed here: true or false> <looks> <Gatekeeper and Apple at each look, as
    # yes, no:<Apple's answer>, the last one repeated>...
    expect_notarization() {
        local name=$1 wanted=$2 signed=$3 looks=$4 got=0
        shift 4
        : > "$scratch/reads"
        (
            answers=("$@")
            look=""
            pause() { :; }
            signed_here() { "$signed"; }
            gatekeeper_accepts() {
                echo look >> "$scratch/reads"
                local n
                n=$(wc -l < "$scratch/reads")
                [ "$n" -le "${#answers[@]}" ] || n=${#answers[@]}
                look=${answers[$((n - 1))]}
                [ "$look" = yes ]
            }
            ticket_answer() { echo "${look#no:}"; }
            notarization_of "$scratch/cohere"
        ) > "$scratch/log" || got=$?
        if [ "$got" -ne "$wanted" ] || [ "$(wc -l < "$scratch/reads")" -ne "$looks" ]; then
            echo "arm64-proof: $name exited $got after $(wc -l < "$scratch/reads") looks, want $wanted after $looks" >&2
            failed=1
        fi
    }
    expect_notarization "a notarized binary" 0 true 1 yes
    expect_notarization "a binary with no signature of ours" 1 false 0 yes
    expect_notarization "one Apple never notarized" 1 true 3 'no:"serverErrorCode" : "NOT_FOUND"'
    expect_notarization "one whose ticket came after the first look" 0 true 2 'no:"serverErrorCode" : "NOT_FOUND"' yes
    expect_notarization "one with no ticket yet when the line dropped" 3 true 3 'no:"serverErrorCode" : "NOT_FOUND"' no:
    expect_notarization "one Apple couldn't be asked about once" 0 true 2 no: yes
    expect_notarization "one Apple never could be asked about" 3 true 3 no:
    expect_notarization "one with a ticket this Mac never read" 3 true 3 'no:"recordType" : "DeveloperIDTicket"'

    # expect_fetch <case> <exit> <tries> <the try that finishes, or 0 for none>
    expect_fetch() {
        local name=$1 wanted=$2 tries=$3 finishes=$4 got=0
        : > "$scratch/reads"
        (
            pause() { :; }
            fetch_commit() {
                echo fetch >> "$scratch/reads"
                [ "$(wc -l < "$scratch/reads")" -eq "$finishes" ]
            }
            fetch_patiently "$scratch" abc
        ) > "$scratch/log" || got=$?
        if [ "$got" -ne "$wanted" ] || [ "$(wc -l < "$scratch/reads")" -ne "$tries" ]; then
            echo "arm64-proof: $name exited $got after $(wc -l < "$scratch/reads") tries, want $wanted after $tries" >&2
            failed=1
        fi
    }
    expect_fetch "a fetch that finishes" 0 1 1
    expect_fetch "a fetch that stalled once" 0 2 2
    expect_fetch "a fetch that never finishes" 3 3 0
    rm "$scratch/tar" "$scratch/reads" "$scratch/log"
    rmdir "$scratch"
    if [ "$failed" -ne 0 ]; then
        exit 1
    fi
    echo "arm64-proof: only a proof of the very file lets it through, and only a package that is wrong is refused"
}

case ${1:-} in
    prove) prove "${2:?the release run whose package to prove}" "${3:-}" ;;
    wait) wait_for_proof "${2:?the tar the run built}" ;;
    check) check ;;
    *)
        echo "usage: arm64-proof.sh prove <run id> [--post] | wait <tar> | check" >&2
        exit 2
        ;;
esac

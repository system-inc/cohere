#!/bin/bash
# Holds a release's cached runs to its cold ones over a generated project of 3,000 files, and keeps a release whose
# cached runs differ off npm (#48wbdaj).
#
#     cached-walk.sh walk <version> <cohere> <proof> <write> <folder>   walks the project made from the version's number
#     cached-walk.sh hold <version>                                     refuses the publish when that walk differed
#     cached-walk.sh check                                              its cases, each against stand-ins
#
# The seed is the version's last number, so each release walks a history none before it has, and anyone can make it
# again: `write --folder <new> --size 3000 --seed <number> --commits 4`, then the walk below over it.
#
# Only a difference stops a release, and any the walk wrote down does, however it ended. A walk that found none and
# ended any other way than whole, its runner lost, out of memory or out of time, checked nothing: `hold` says so as a
# warning on the run and lets the release go on, since the planted cases are still to run on what npm serves. Its job
# ends green all the same, since release-retry.sh leaves a release alone when a job failed in its own work, and a walk
# that checked nothing is no reason to.
#
# So no job needs the walk's: a lost runner would then stop the publish. The walk's job ends in one of two steps
# instead, each run on its verdict alone (release.yml), and `hold` asks GitHub which of them ran. When GitHub can't be
# asked, whether a cached run differs isn't known, so nothing is published.
set -euo pipefail

repository=${GITHUB_REPOSITORY:-system-inc/cohere}
run=${GITHUB_RUN_ID:-}
walk_job="cached-walk"
size=3000
commits=4

# The steps the walk's job ends in, one for each verdict.
agreed_step="Every cached run agreed"
differed_step="A cached run differed"

# walk_read prints the walk's job in every attempt of this run, the oldest first: its status, its conclusion and which
# verdict's step ran, a line each, or nothing before it is listed. Replaced in check.
walk_read() {
    gh api --paginate --slurp "repos/$repository/actions/runs/$run/jobs?filter=all&per_page=100" | jq -r "
        [.[].jobs[]] | sort_by(.run_attempt)[] | select(.name == \"$walk_job\")
        | (.steps | map(select(.conclusion == \"success\") | .name)) as \$ran
        | [.status, (.conclusion // \"none\"),
            (if (\$ran | index(\"$differed_step\")) then \"Differs\"
             elif (\$ran | index(\"$agreed_step\")) then \"Agrees\" else \"Nothing\" end)] | join(\" \")"
}

# verdict names what the walk came to for the steps after it, where there are any.
verdict() {
    if [ -n "${GITHUB_OUTPUT:-}" ]; then
        echo "verdict=$1" >> "$GITHUB_OUTPUT"
    fi
}

# checked_nothing says why the walk has no answer, as a warning on the run.
checked_nothing() {
    echo "::warning title=The cached walk checked nothing::$1"
}

# found_difference says whether the walk in a folder wrote down a step that differs. It writes each as it goes, so one
# is there however the walk ended.
found_difference() {
    [ -f "$1/steps.jsonl" ] && grep -qE '"outcome": ?"Differs"' "$1/steps.jsonl"
}

# walk exits 1 on a difference alone, one met before the walk ran out of time or was killed included: a cache that
# answers wrong makes the walk slower, since each difference is looked into, so its walk is the likeliest to be cut off.
# It exits 0 when every cached run agrees and when nothing was checked, and says which: only the first writes a verdict.
walk() {
    local version=$1 cohere=$2 proof=$3 write=$4 folder=$5 seed code=0 needed
    seed=${version##*.}
    echo "cohere $version over a generated project of $size files, seed $seed, $commits commits"
    for needed in "$cohere" "$proof" "$write"; do
        if [ ! -x "$needed" ]; then
            checked_nothing "$needed isn't there, so a step before the walk failed"
            return 0
        fi
    done
    if ! "$write" --folder "$folder/project" --size "$size" --seed "$seed" --commits "$commits"; then
        checked_nothing "the generated project couldn't be written"
        return 0
    fi
    # Its own limit, under the job's: a job GitHub ends says nothing of why. The first walk on GitHub took 804 seconds,
    # and a slower runner's has to end too, or it checked nothing.
    timeout "${WALK_SECONDS:-1500}" "$proof" --repository "$folder/project" --commits "$commits" --bare \
        --cohere "$cohere" --binary "$cohere" --work "$folder/walk" || code=$?
    if [ "$code" -ne 0 ] && [ "$code" -ne 1 ] && found_difference "$folder/walk"; then
        echo "the walk ended with $code, after it had found a difference"
        code=1
    fi
    case "$code" in
        0)
            echo "every cached run agrees with its cold run"
            verdict Agrees
            ;;
        1)
            echo "a cached run differs from its cold run, so cohere $version is not to be published"
            verdict Differs
            return 1
            ;;
        *)
            checked_nothing "the walk ended with $code, which is no answer (124 is out of time, 137 was killed)"
            ;;
    esac
}

# hold exits 1 when the walk differed, or when GitHub can't say whether it did. It waits for a walk still going, up to
# HOLD_SECONDS, and never past it. A difference in any attempt of the run counts: failed jobs run again walk again too,
# and the publish beside them would go on without waiting for as long as a walk takes.
hold() {
    local version=$1 status="" conclusion="" came="" answer waited=0
    while true; do
        if answer=$(walk_read); then
            # The newest attempt's, which is the last line.
            read -r status conclusion came <<< "${answer##*$'\n'}" || true
            if [[ $'\n'"$answer"$'\n' == *" Differs"$'\n'* ]]; then
                echo "::error title=A cached run differs::cohere $version answers otherwise from its cache than without" \
                    "it, over the generated project of $size files from seed ${version##*.}. Nothing is published." \
                    "The $walk_job job's log says where."
                return 1
            fi
            if [ "$came" = Agrees ]; then
                echo "every cached run of cohere $version agreed with its cold run over the generated project"
                return 0
            fi
        else
            status=unread
        fi
        if [ "$status" = completed ] || { [ "$status" != unread ] && [ "$waited" -ge "${HOLD_SECONDS:-600}" ]; }; then
            echo "::warning title=The cached walk checked nothing::The walk of cohere $version over a generated project" \
                "of $size files is ${status:-not listed} (${conclusion:-none}) and gave no answer, so its cached runs" \
                "were held to nothing at that size. The release goes on."
            return 0
        fi
        if [ "$waited" -ge "${HOLD_SECONDS:-600}" ]; then
            echo "::error title=The cached walk can't be read::GitHub didn't say how the walk of cohere $version ended," \
                "so whether a cached run differs isn't known. Nothing is published: run this job again."
            return 1
        fi
        sleep "${HOLD_STEP_SECONDS:-15}"
        waited=$((waited + ${HOLD_STEP_SECONDS:-15}))
    done
}

check() {
    local folder failures=0
    folder=$(mktemp -d)
    printf '#!/bin/bash\nexit "${WRITE_CODE:-0}"\n' > "$folder/write"
    # The proof's stand-in writes the one step PROOF_STEP names, sleeps when it is told to, and ends.
    printf '%s\n' '#!/bin/bash' 'mkdir -p "${@: -1}"' \
        'echo "{\"tree\":\"one\",\"outcome\":\"${PROOF_STEP:-Agrees}\"}" > "${@: -1}/steps.jsonl"' \
        '[ -n "${PROOF_SLEEP:-}" ] && exec sleep "$PROOF_SLEEP"' 'exit "${PROOF_CODE:-0}"' > "$folder/proof"
    chmod +x "$folder/write" "$folder/proof"

    # expect <what> <wanted code> <wanted words> <command...>
    expect() {
        local what=$1 wanted=$2 words=$3 said code=0
        shift 3
        said=$("$@" 2>&1) || code=$?
        if [ "$code" -ne "$wanted" ] || [[ "$said" != *"$words"* ]]; then
            echo "FAIL $what: exit $code, want $wanted, saying \"$words\":"
            echo "$said"
            failures=$((failures + 1))
        fi
    }
    walked() { (export "$@"; walk 0.2.77 "$folder/proof" "$folder/proof" "$folder/write" "$folder"); }
    unset GITHUB_OUTPUT
    local nothing="::warning title=The cached walk checked nothing"
    expect "a walk that agrees" 0 "every cached run agrees" walked PROOF_CODE=0
    expect "a walk names its seed" 0 "seed 77," walked PROOF_CODE=0
    expect "a walk that differs" 1 "not to be published" walked PROOF_CODE=1
    expect "a walk that proved nothing" 0 "$nothing" walked PROOF_CODE=2
    expect "a walk killed for its memory" 0 "$nothing" walked PROOF_CODE=137
    expect "a walk out of time" 0 "$nothing" walked PROOF_SLEEP=5 WALK_SECONDS=1
    expect "a walk out of time after a difference" 1 "not to be published" \
        walked PROOF_SLEEP=5 WALK_SECONDS=1 PROOF_STEP=Differs
    expect "a walk killed after a difference" 1 "not to be published" walked PROOF_CODE=137 PROOF_STEP=Differs
    expect "a project that can't be written" 0 "$nothing" walked WRITE_CODE=1
    expect "a package that never came" 0 "$nothing" \
        walk 0.2.77 "$folder/cohere" "$folder/proof" "$folder/write" "$folder"

    # held <what GitHub says of the walk's job, or fails>
    held() {
        (
            read_now=$1
            walk_read() { [ "$read_now" != fails ] && echo "$read_now"; }
            export HOLD_SECONDS=1 HOLD_STEP_SECONDS=1
            hold 0.2.77
        )
    }
    expect "a difference" 1 "A cached run differs" held "completed failure Differs"
    expect "a difference whose job is still ending" 1 "A cached run differs" held "in_progress none Differs"
    expect "a difference whose job was then lost" 1 "A cached run differs" held "completed cancelled Differs"
    expect "a difference in the first attempt, the second still going" 1 "A cached run differs" \
        held $'completed failure Differs\nin_progress none Nothing'
    expect "a difference in the first attempt, the second agreeing" 1 "A cached run differs" \
        held $'completed failure Differs\ncompleted success Agrees'
    expect "a lost runner in the first attempt, the second agreeing" 0 "agreed with its cold run" \
        held $'completed failure Nothing\ncompleted success Agrees'
    expect "an agreement in the first attempt, the second still going" 0 "$nothing" \
        held $'completed success Agrees\nin_progress none Nothing'
    expect "a walk that agreed" 0 "agreed with its cold run" held "completed success Agrees"
    expect "a walk that ended with no verdict" 0 "$nothing" held "completed success Nothing"
    expect "a lost runner" 0 "$nothing" held "completed failure Nothing"
    expect "a walk GitHub stopped" 0 "$nothing" held "completed cancelled Nothing"
    expect "a walk still going past the wait" 0 "$nothing" held "in_progress none Nothing"
    expect "a walk never listed" 0 "not listed" held ""
    expect "a GitHub that never answers" 1 "can't be read" held fails

    # The verdict a step after the walk reads, which is none when nothing was checked.
    local code wanted
    for code in "0 verdict=Agrees" "1 verdict=Differs" "2 "; do
        wanted=${code#* }
        : > "$folder/output"
        (export PROOF_CODE="${code%% *}" GITHUB_OUTPUT="$folder/output"
            walk 0.2.77 "$folder/proof" "$folder/proof" "$folder/write" "$folder") > /dev/null 2>&1 || true
        if [ "$(cat "$folder/output")" != "$wanted" ]; then
            echo "FAIL a proof that exits ${code%% *} writes \"$(cat "$folder/output")\", want \"$wanted\""
            failures=$((failures + 1))
        fi
    done

    rm "$folder/write" "$folder/proof" "$folder/output" "$folder/walk/steps.jsonl"
    rmdir "$folder/walk" "$folder"
    if [ "$failures" -ne 0 ]; then
        echo "$failures of the cached walk's cases failed"
        return 1
    fi
    echo "the cached walk's cases passed"
}

case "${1:-}" in
    walk)
        shift
        walk "$@"
        ;;
    hold)
        shift
        hold "$@"
        ;;
    check) check ;;
    *)
        echo "cached-walk.sh walk <version> <cohere> <proof> <write> <folder> | hold <version> | check"
        exit 2
        ;;
esac

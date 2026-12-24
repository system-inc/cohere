#!/bin/bash
# Ends a release whose machine died, so the release after it doesn't wait out the dead job's limit (#qzzyqpd).
#
#     lost-machine.sh watch [<run id>] [--dry-run]    reads a run's jobs until its Mac work ends, or until one is lost
#     lost-machine.sh end [<run id>]                  ends a run whose machine can't answer
#     lost-machine.sh check                           its cases, each over a run's jobs as GitHub lists them
#
# A step's own time limit is kept by the machine it runs on, so it means nothing once that machine is gone. GitHub ends
# such a job from outside, 10 minutes past the job's limit: 90 minutes for a Mac build. Two Intel Macs died that way on
# the evening of Dec 23 (51450144656, 51461971275), and each held every release behind it until a person stopped it.
#
# From outside, a dead machine is a step that stays open. Only a step that moves files is read that way: each has five
# minutes and then ends itself, so one still open after eight has nobody left to end it. In 46 releases none of 2,357
# such steps took longer than five minutes. A build is never judged, since a cold one takes most of an hour, and neither
# is a proof. Two readings in a row must name the same step, in case GitHub's list was behind the job.
#
# release.yml's `lost-machine` job runs this beside the builds, on Ubuntu. What it finds goes on that job as an error,
# and the run is ended by `force-cancel`, since an ordinary cancel asks the machine, which isn't there. GitHub then takes
# 6 or 7 minutes to end it. release-retry.sh knows the error by the words in `machine_died`, and runs the release again
# unless a newer one is waiting. It never ends a run that is publishing: publish needs every job this watches, so while
# one of them stands open, nothing has been published.
set -euo pipefail

repository=${GITHUB_REPOSITORY:-system-inc/cohere}
# How long a step that moves files may stay open, and how long this watches before leaving the run to GitHub: longer
# than a Mac build and the Intel proofs may take together.
silence=${LOST_MACHINE_SILENCE_SECONDS:-480}
longest=${LOST_MACHINE_WATCH_SECONDS:-6600}
pause=${LOST_MACHINE_PAUSE_SECONDS:-45}
# The last job a Mac runs before the publish. Whatever way the builds before it end, GitHub lists it as ended too.
last_job=${LOST_MACHINE_LAST_JOB:-darwin-x64}
moves_files='^(Set up job|Set up Node|Run actions/(cache|checkout|download-artifact|setup-go|setup-node|upload-artifact)|Check out|Download|Restore|Upload)'
machine_died="A machine died under this release"

# jobs_of prints a run's jobs as GitHub lists them. Replaced in check.
jobs_of() {
    gh api "repos/$repository/actions/runs/$1/jobs?filter=latest&per_page=100"
}

# end_run ends a run whose machine can't answer. Replaced in check.
end_run() {
    gh api --method POST "repos/$repository/actions/runs/$1/force-cancel" > /dev/null
}

# rest waits between two readings. Replaced in check.
rest() {
    sleep "$pause"
}

# open_too_long reads a run's jobs and names the first step that moves files and has stayed open too long.
open_too_long() {
    jq -r --arg moves "$moves_files" --argjson silence "$silence" '
        [.jobs[] | select(.status == "in_progress") | .name as $job | .steps[]
            | select(.status == "in_progress" and .started_at != null and (.name | test($moves)))
            | select((now - (.started_at | fromdateiso8601)) > $silence)
            | "\($job), at \"\(.name)\" since \(.started_at)"] | first // empty'
}

# ending_of prints how the last job ended, or nothing while it hasn't.
ending_of() {
    jq -r --arg last "$last_job" '[.jobs[] | select(.name == $last and .status == "completed") | .conclusion] | first // empty'
}

watch() {
    local run=$1 dry_run=${2:-} jobs ending found named="" started=$SECONDS
    while [ $((SECONDS - started)) -lt "$longest" ]; do
        # GitHub's list fails under load now and then, so a failed reading is no reading, and the next one asks again.
        if ! jobs=$(jobs_of "$run") || ! found=$(open_too_long <<< "$jobs") || ! ending=$(ending_of <<< "$jobs"); then
            echo "reading run $run's jobs failed, so this asks again"
            rest
            continue
        fi
        if [ "$ending" = success ]; then
            echo "$last_job ended well, so no Mac is left to watch"
            return 0
        fi
        if [ -n "$ending" ]; then
            # Failing here has GitHub run this again with the jobs that failed, so the next attempt is watched as well.
            # The job is allowed to fail, so the release's own answer isn't changed.
            echo "$last_job ended $ending, so this release needs another attempt, and that one needs watching too"
            return 1
        fi
        if [ -n "$found" ] && [ "$found" = "$named" ]; then
            echo "::error title=$machine_died::$machine_died: $found. This run is ended here, and release-retry.yml runs it again unless a newer release is waiting."
            if [ "$dry_run" = --dry-run ]; then
                echo "would end run $run"
                return 0
            fi
            if [ -n "${GITHUB_OUTPUT:-}" ]; then
                echo "died=true" >> "$GITHUB_OUTPUT"
            fi
            return 0
        fi
        named=$found
        rest
    done
    echo "run $run is still going after $longest s, so what is left of it is GitHub's to end"
}

check() {
    local failed=0 old recent
    old=$(jq -nr 'now - 600 | floor | todate')
    recent=$(jq -nr 'now - 60 | floor | todate')
    # job <name> <status> <conclusion, or null> <step> <the step's status> <when it started>
    job() {
        jq -nc --arg name "$1" --arg status "$2" --argjson conclusion "$3" --arg step "$4" --arg open "$5" --arg at "$6" \
            '{name: $name, status: $status, conclusion: $conclusion, steps: [{name: $step, status: $open, started_at: $at}]}'
    }
    # expect <case> <what it says> <exit code> <readings, a line of jobs each, the last repeated>
    expect() {
        local name=$1 want=$2 code=$3 readings=$4 said status=0
        said=$(
            unset GITHUB_OUTPUT
            # The cases' own, whatever the environment asks of a real watch.
            silence=480
            last_job=darwin-x64
            longest=2
            step=0
            jobs_of() {
                # In a subshell of the watch, so the reading is counted in rest, which runs in the watch itself.
                local line
                line=$(sed -n "$((step + 1))p" <<< "$readings")
                [ -n "$line" ] || line=$(tail -1 <<< "$readings")
                [ "$line" != unreadable ] || return 1
                jq -c '{jobs: .}' <<< "$line"
            }
            rest() {
                step=$((step + 1))
                [ "$step" -lt 6 ] || longest=0
            }
            watch 7 --dry-run
        ) || status=$?
        if [ "$status" -ne "$code" ] || ! grep -Fq "$want" <<< "$said"; then
            echo "lost-machine: $name exited $status, wanted $code and \"$want\", and said:" >&2
            echo "$said" >&2
            failed=1
        fi
    }
    local gone slow building brief proof other passed skipped broke
    gone=$(job "build-mac (darwin-x64)" in_progress null "Run actions/checkout@v4" in_progress "$old")
    other=$(job "build-mac (darwin-x64)" in_progress null "Run actions/cache@v4" in_progress "$old")
    slow=$(job "build-mac (darwin-x64)" in_progress null "Run actions/checkout@v4" in_progress "$recent")
    building=$(job "build-mac (darwin-x64)" in_progress null "Stage this Mac's platform package" in_progress "$old")
    proof=$(job arm64-proven in_progress null "Wait until an Apple silicon Mac has proven it" in_progress "$old")
    brief=$(job "build-mac (darwin-x64)" in_progress null "Run actions/checkout@v4" completed "$old")
    passed=$(job darwin-x64 completed '"success"' "Set up job" completed "$old")
    skipped=$(job darwin-x64 completed '"skipped"' "Set up job" completed "$old")
    broke=$(job darwin-x64 completed '"failure"' "Set up job" completed "$old")
    expect "a checkout open for ten minutes" "$machine_died: build-mac (darwin-x64), at \"Run actions/checkout@v4\"" 0 "[$gone]"
    expect "a checkout open for ten minutes beside a build" "would end run 7" 0 "[$building,$gone]"
    expect "a checkout open for one minute" "still going" 0 "[$slow]"
    expect "a build open for ten minutes" "still going" 0 "[$building]"
    expect "a wait for our own Mac open for ten minutes" "still going" 0 "[$proof]"
    expect "a checkout that ended" "still going" 0 "[$brief]"
    expect "a step seen once and then gone" "still going" 0 "[$gone]"$'\n'"[$building]"
    expect "two steps, each seen once" "still going" 0 "[$gone]"$'\n'"[$other]"$'\n'"[$building]"
    expect "a reading that failed" "$machine_died" 0 "unreadable"$'\n'"[$gone]"
    expect "a run whose last Mac job passed" "ended well" 0 "[$passed]"
    expect "a run whose Mac build failed" "ended skipped" 1 "[$skipped]"
    expect "a run whose last Mac job failed" "ended failure" 1 "[$broke]"
    # The retry tells a run this ended from one a person stopped by these words alone.
    if ! grep -Fxq "machine_died=\"$machine_died\"" "$(dirname "$0")/release-retry.sh"; then
        echo "lost-machine: release-retry.sh doesn't look for \"$machine_died\", so it would leave such a run ended" >&2
        failed=1
    fi
    if [ "$failed" -ne 0 ]; then
        exit 1
    fi
    echo "lost-machine: a run is ended only for a step that moves files and never closed"
}

case ${1:-} in
    watch)
        shift
        case ${1:-} in
            "" | --dry-run) watch "${GITHUB_RUN_ID:?lost-machine.sh needs a run id, or GITHUB_RUN_ID}" "${1:-}" ;;
            *) watch "$1" "${2:-}" ;;
        esac
        ;;
    end) end_run "${2:-${GITHUB_RUN_ID:?lost-machine.sh needs a run id, or GITHUB_RUN_ID}}" ;;
    check) check ;;
    *)
        echo "usage: lost-machine.sh watch [<run id>] [--dry-run] | end [<run id>] | check" >&2
        exit 2
        ;;
esac

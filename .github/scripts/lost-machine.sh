#!/bin/bash
# Tells when a machine died under a release, so the release after it doesn't wait out the dead job's limit (#qzzyqpd).
#
#     lost-machine.sh watch [<run id>]    reads a run's jobs until its Mac work ends, or until a machine is lost
#     lost-machine.sh check               its cases, each over a run's jobs as GitHub lists them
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
# release.yml's `lost-machine` job runs this beside the builds, on Ubuntu, and hands `died` to `end-lost-release`, which
# ends the run. They are two jobs because GitHub drops what a job said and its log when the run is ended under it, and
# this one's words are the reason. A run is never ended while it publishes: publish needs every job watched here, so
# while one of them stands open, nothing has been published. The cached walk is the one job beside them that publish
# doesn't need, so it is passed over: with its machine lost the release goes on, and ending the run for it would throw
# away the builds, or cut a publish off with some packages out and some not.
#
# It exits 0 only when there is nothing left to watch for, and 1 when the release needs another attempt, so GitHub runs
# it again with the jobs that failed. The job may fail without changing the release's own answer.
set -euo pipefail

repository=${GITHUB_REPOSITORY:-system-inc/cohere}
# How long a step that moves files may stay open, and how long this watches before leaving the run to GitHub: longer
# than a Mac build and the Intel proofs may take together.
silence=${LOST_MACHINE_SILENCE_SECONDS:-480}
longest=${LOST_MACHINE_WATCH_SECONDS:-6600}
pause=${LOST_MACHINE_PAUSE_SECONDS:-45}
# The last job a Mac runs before the publish. Whatever way the builds before it end, GitHub lists it as ended too.
last_job=${LOST_MACHINE_LAST_JOB:-darwin-x64}
# The jobs publish doesn't need, as a JSON list of names.
not_needed='["cached-walk"]'
moves_files='^(Set up job|Set up Node|Run actions/(cache|checkout|download-artifact|setup-go|setup-node|upload-artifact)|Check out|Download|Restore|Upload)'

# jobs_of prints a run's jobs as GitHub lists them. Replaced in check.
jobs_of() {
    gh api "repos/$repository/actions/runs/$1/jobs?filter=latest&per_page=100"
}

# rest waits between two readings. Replaced in check.
rest() {
    sleep "$pause"
}

# open_too_long reads a run's jobs and names the first step that moves files and has stayed open too long, in a job
# publish needs.
open_too_long() {
    jq -r --arg moves "$moves_files" --argjson silence "$silence" --argjson passed_over "$not_needed" '
        [.jobs[] | select(.status == "in_progress") | .name as $job
            | select($passed_over | index($job) | not) | .steps[]
            | select(.status == "in_progress" and .started_at != null and (.name | test($moves)))
            | select((now - (.started_at | fromdateiso8601)) > $silence)
            | "\($job), at \"\(.name)\" since \(.started_at)"] | first // empty'
}

# ending_of prints how the last job ended, or nothing while it hasn't.
ending_of() {
    jq -r --arg last "$last_job" '[.jobs[] | select(.name == $last and .status == "completed") | .conclusion] | first // empty'
}

watch() {
    local run=$1 jobs ending found named="" started=$SECONDS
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
            echo "$last_job ended $ending, so this release needs another attempt, and that one needs watching too"
            return 1
        fi
        if [ -n "$found" ] && [ "$found" = "$named" ]; then
            echo "::error title=A machine died::A machine died under this release: $found. The run is ended, and" \
                "release-retry.yml runs it again unless a newer release is waiting."
            echo "died=true" >> "${GITHUB_OUTPUT:-/dev/null}"
            return 1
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
            watch 7
        ) || status=$?
        if [ "$status" -ne "$code" ] || ! grep -Fq "$want" <<< "$said"; then
            echo "lost-machine: $name exited $status, wanted $code and \"$want\", and said:" >&2
            # Without the marks that would make GitHub read a case's error as this job's own.
            sed 's/^::/    /' <<< "$said" >&2
            failed=1
        fi
    }
    local gone slow building brief proof other walk passed skipped broke
    gone=$(job "build-mac (darwin-x64)" in_progress null "Run actions/checkout@v4" in_progress "$old")
    other=$(job "build-mac (darwin-x64)" in_progress null "Run actions/cache@v4" in_progress "$old")
    slow=$(job "build-mac (darwin-x64)" in_progress null "Run actions/checkout@v4" in_progress "$recent")
    building=$(job "build-mac (darwin-x64)" in_progress null "Stage this Mac's platform package" in_progress "$old")
    proof=$(job arm64-proven in_progress null "Wait until an Apple silicon Mac has proven it" in_progress "$old")
    walk=$(job cached-walk in_progress null "Run actions/checkout@v4" in_progress "$old")
    brief=$(job "build-mac (darwin-x64)" in_progress null "Run actions/checkout@v4" completed "$old")
    passed=$(job darwin-x64 completed '"success"' "Set up job" completed "$old")
    skipped=$(job darwin-x64 completed '"skipped"' "Set up job" completed "$old")
    broke=$(job darwin-x64 completed '"failure"' "Set up job" completed "$old")
    expect "a checkout open for ten minutes" "died under this release: build-mac (darwin-x64), at \"Run actions/checkout@v4\"" 1 "[$gone]"
    expect "a checkout open for ten minutes beside a build" "A machine died" 1 "[$building,$gone]"
    expect "a checkout open for one minute" "still going" 0 "[$slow]"
    expect "a build open for ten minutes" "still going" 0 "[$building]"
    expect "a wait for our own Mac open for ten minutes" "still going" 0 "[$proof]"
    expect "the cached walk's checkout open for ten minutes beside a build" "still going" 0 "[$building,$walk]"
    expect "a Mac's checkout open beside the cached walk's" "this release: build-mac (darwin-x64)" 1 "[$walk,$gone]"
    expect "a checkout that ended" "still going" 0 "[$brief]"
    expect "a step seen once and then gone" "still going" 0 "[$gone]"$'\n'"[$building]"
    expect "two steps, each seen once" "still going" 0 "[$gone]"$'\n'"[$other]"$'\n'"[$building]"
    expect "a reading that failed" "A machine died" 1 "unreadable"$'\n'"[$gone]"
    expect "a run whose last Mac job passed" "ended well" 0 "[$passed]"
    expect "a run whose Mac build failed" "ended skipped" 1 "[$skipped]"
    expect "a run whose last Mac job failed" "ended failure" 1 "[$broke]"
    if [ "$failed" -ne 0 ]; then
        exit 1
    fi
    echo "lost-machine: a machine is called dead only for a step that moves files and never closed"
}

case ${1:-} in
    watch) watch "${2:-${GITHUB_RUN_ID:?lost-machine.sh needs a run id, or GITHUB_RUN_ID}}" ;;
    check) check ;;
    *)
        echo "usage: lost-machine.sh watch [<run id>] | check" >&2
        exit 2
        ;;
esac

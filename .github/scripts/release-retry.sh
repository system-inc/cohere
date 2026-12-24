#!/bin/bash
# Re-runs a release whose only failure is a machine's: a job GitHub never gave a runner (#sre66t7), or one whose runner
# died under it (#1pc6gwf).
#
#     release-retry.sh run <run id | newest> [--dry-run]    reads one release run, and runs it again if that is why
#     release-retry.sh check                                its cases, each against a stand-in GitHub
#
# release-retry.yml runs it when a release run on main ends. GitHub's macOS arm64 runners are short of capacity, and
# a job no runner takes is ended after 15 minutes with "The job was not acquired by Runner of type hosted even after
# multiple attempts", before any step. Four releases ended that way on Dec 3 and 4 (47164239405, 47173849696,
# 47363263980, 47398271055): build-mac got no Mac, everything after it was skipped, and the merge's change waited for
# the next release. No setting makes GitHub wait longer, so the release is run again instead.
#
# A runner can also die partway through a job, as two Intel Macs did on Dec 23. Nothing on it answers any more, a
# step's own time limit included, so GitHub ends the job from outside, one of two ways:
#   - after 45 minutes without a word, as "The hosted runner lost communication with the server" (51212702965)
#   - 10 minutes past the job's time limit, as "exceeded the maximum execution time", with the step it had reached
#     still open (51262728981). A job that ran out its limit on a live runner has every step closed, and is a job to
#     read, not to run again.
# Both hold every release behind it for as long, so when a step that only moves files never closes, release.yml ends the
# run itself, sooner (#qzzyqpd). GitHub then writes on every job still going that the run "was canceled forcefully by
# @github-actions[bot]", where a person's own name stands when a person did it.
#
# It also runs every fifteen minutes with `newest`, which reads the newest release run on main, because GitHub can
# drop the event that ends a run: 47896459204 failed on Dec 7 with a job no runner took, and no run of release-retry
# started for it. Only the newest run is worth reading, since a newer run releases an older one's changes too.
#
# It re-runs only when all of these hold, and says which one did not otherwise:
#   - the run failed, or was ended by a job's time limit, before its sixth attempt. A newer merge's release asks for a
#     Mac as well, so it is the evening's last one that needs them all: from Dec 15 to 22, 49 asks of 286 got no Mac,
#     and two of those needed more than three asks after it (#rgqvfkz)
#   - every failed or cancelled job of its latest attempt ran no step, lost its runner, or was going when the release
#     ended itself for a lost one, and at least one carries GitHub's own word for any of these, so a job that ran and
#     failed is never retried as if the machine were to blame, nor is a run a person stopped
#   - no newer release run exists on main, since the newer one releases this one's changes too, and a re-run of an
#     older commit entering the release group would hold the newer one back
# `gh run rerun --failed` runs the failed jobs again and every job after them, and keeps the jobs that succeeded,
# whose artifacts the run still holds. Publishing twice is safe: npm-publish.sh skips a package npm already holds, and
# release-page.sh goes on from a page that exists. --dry-run says what it would do and changes nothing, which is how it
# was tried against past runs.
set -euo pipefail

repository=${GITHUB_REPOSITORY:-system-inc/cohere}
no_runner="was not acquired by Runner"
runner_lost="lost communication with the server"
out_of_time="exceeded the maximum execution time"
ended_itself="canceled forcefully by @github-actions[bot]"
# The job that watches for a dead machine. It fails on purpose when a release needs another attempt (lost-machine.sh).
watcher=lost-machine

# newest_run prints the newest release run on main. Replaced in check.
newest_run() {
    gh api "repos/$repository/actions/workflows/release.yml/runs?branch=main&event=push&per_page=1" \
        --jq '.workflow_runs[0].id // empty'
}

# facts_of prints a run's status, attempt, time, branch, event and conclusion. A run still going, such as one the other
# road has just run again, gives its conclusion as an empty field, so it prints none there. Replaced in check.
facts_of() {
    gh api "repos/$repository/actions/runs/$1" \
        --jq '[.status, .run_attempt, .created_at, .head_branch, .event, (.conclusion // "none")] | @tsv'
}

# failed_jobs prints the failed and cancelled jobs of a run's latest attempt: each one's id, how many steps it has, how
# many of those never closed, and its name. Replaced in check.
failed_jobs() {
    gh api --paginate "repos/$repository/actions/runs/$1/jobs?filter=latest&per_page=100" \
        --jq '.jobs[] | select(.conclusion == "failure" or .conclusion == "cancelled")
            | [.id, (.steps | length), ([.steps[] | select(.status != "completed")] | length), .name] | @tsv'
}

# notices_on prints what GitHub wrote on a job. Replaced in check.
notices_on() {
    gh api "repos/$repository/check-runs/$1/annotations" --jq '.[].message'
}

# newer_than prints how many release runs on main started after a time. Replaced in check.
newer_than() {
    gh api "repos/$repository/actions/workflows/release.yml/runs?branch=main&event=push&per_page=20" \
        --jq "[.workflow_runs[] | select(.created_at > \"$1\")] | length"
}

# run_again runs a run's failed jobs again, and every job after them. Replaced in check.
run_again() {
    gh run rerun "$1" --failed -R "$repository"
}

retry() {
    local run=$1 dry_run=${2:-} status attempt created branch event conclusion failed job steps open name notices
    if [ "$run" = newest ]; then
        run=$(newest_run)
        if [ -z "$run" ]; then
            echo "GitHub listed no release run on main, so there is nothing to read"
            return 1
        fi
        echo "the newest release run on main is $run"
    fi

    # The status is read first, and the conclusion only when the run has ended.
    read -r status attempt created branch event conclusion < <(facts_of "$run") || true
    if [ -z "${status:-}" ]; then
        echo "GitHub gave no answer for run $run, so it is left as it is"
        return 1
    fi
    if [ "$status" != completed ]; then
        echo "run $run is $status, on attempt $attempt, so there is nothing to retry yet"
        return 0
    fi
    # A job that ran out its time limit ends the run as cancelled, not failed.
    if [ "$conclusion" != failure ] && [ "$conclusion" != cancelled ]; then
        echo "run $run ended $conclusion, so there is nothing to retry"
        return 0
    fi
    if [ "$branch" != main ] || [ "$event" != push ]; then
        echo "run $run is a $event on $branch, and only a push to main releases"
        return 0
    fi
    if [ "$attempt" -ge 6 ]; then
        echo "run $run has had $attempt attempts, so it is left for a person to read"
        return 0
    fi

    failed=$(failed_jobs "$run")
    if [ -z "$failed" ]; then
        echo "run $run ended $conclusion with no failed or cancelled job, so nothing in it lost a machine"
        return 0
    fi

    local blamed=0
    while IFS=$'\t' read -r job steps open name; do
        [ "$name" != "$watcher" ] || continue
        # An answer GitHub didn't give stops here, by this command's failure, rather than reading as no notice.
        notices=$(notices_on "$job")
        if [ "$steps" -eq 0 ]; then
            if [[ "$notices" == *"$no_runner"* ]]; then
                echo "$name got no runner: GitHub's notice says it $no_runner"
                blamed=$((blamed + 1))
            else
                echo "$name ran no step, without GitHub's notice, as a job cancelled beside one that got no runner"
            fi
        elif [[ "$notices" == *"$runner_lost"* ]]; then
            echo "$name lost its runner: GitHub's notice says it $runner_lost"
            blamed=$((blamed + 1))
        elif [[ "$notices" == *"$out_of_time"* ]] && [ "$open" -gt 0 ]; then
            echo "$name lost its runner: it $out_of_time with $open of its $steps steps never closed"
            blamed=$((blamed + 1))
        elif [[ "$notices" == *"$ended_itself"* ]]; then
            echo "$name was going when the release ended itself for a machine that died"
            blamed=$((blamed + 1))
        else
            echo "$name ran and ended in its own work, or was stopped by hand, so run $run is not run again"
            return 0
        fi
    done <<< "$failed"

    if [ "$blamed" -eq 0 ]; then
        echo "no job of run $run carries GitHub's word that a runner never came or was lost, so it is not run again"
        return 0
    fi
    if [ "$(newer_than "$created")" -ne 0 ]; then
        echo "a newer release run on main exists, which releases run $run's changes too, so it is not run again"
        return 0
    fi
    if [ "$dry_run" = --dry-run ]; then
        echo "would run the failed jobs of run $run again, as attempt $((attempt + 1))"
        return 0
    fi
    run_again "$run"
    echo "ran the failed jobs of run $run again, as attempt $((attempt + 1))"
}

check() {
    local failed=0
    # expect <case> <run again, yes or no> <status> <attempt> <conclusion> <newer runs> <failed jobs> [<branch>]
    # A job's id is the notice it carries: 1 no runner, 2 runner lost, 3 out of time, 4 none, 5 the release
    # ended itself, 6 a person ended it.
    expect() {
        local got status=0 log
        log=$(mktemp)
        (
            newest_run() { echo 7; }
            facts_of() { printf '%s\t%s\t2026-12-23T06:08:05Z\t%s\tpush\t%s\n' "$state" "$tries" "$on" "$ended"; }
            failed_jobs() { printf '%b' "$rows"; }
            notices_on() {
                case $1 in
                    1) echo "The job $no_runner of type hosted even after multiple attempts" ;;
                    2) echo "The hosted runner $runner_lost." ;;
                    3) echo "The job has $out_of_time of 45m0s" ;;
                    4) echo "Process completed with exit code 1." ;;
                    5) echo "The run was $ended_itself." ;;
                    6) echo "The run was canceled forcefully by @kirkouimet." ;;
                esac
            }
            newer_than() { echo "$newer"; }
            run_again() { echo "$1" >> "$log"; }
            state=$3 tries=$4 ended=$5 newer=$6 rows=$7 on=${8:-main}
            retry newest
        ) > /dev/null || status=$?
        got=no
        [ -s "$log" ] && got=yes
        rm -f "$log"
        if [ "$status" -ne 0 ] || [ "$got" != "$2" ]; then
            echo "release-retry: $1 exited $status and ran again: $got, want 0 and $2" >&2
            failed=1
        fi
    }
    local waited='1\t0\t0\tbuild-mac\n' stopped='4\t0\t0\tbuild-other\n' broke='4\t9\t0\tassemble\n'
    local lost='2\t9\t8\tbuild-mac\n' silent='3\t22\t13\tdarwin-x64\n' slow='3\t22\t0\tdarwin-x64\n'
    local dead='5\t30\t22\tbuild-mac\n5\t9\t2\tbuild-other\n' by_hand='6\t30\t22\tbuild-mac\n6\t4\t1\tlost-machine\n'
    local watched='4\t4\t0\tlost-machine\n'
    expect "a job that got no runner" yes completed 1 failure 0 "$waited"
    expect "a job that got no runner, and one cancelled beside it" yes completed 1 failure 0 "$waited$stopped"
    expect "a job that got no runner, and one that failed in its own work" no completed 1 failure 0 "$waited$broke"
    expect "a job whose runner GitHub says was lost" yes completed 1 failure 0 "$lost"
    expect "a job past its limit with steps still open" yes completed 1 cancelled 0 "$silent"
    expect "a job past its limit on a live runner" no completed 1 cancelled 0 "$slow"
    expect "a job that failed in its own work" no completed 1 failure 0 "$broke"
    expect "a lost runner beside a job that failed in its own work" no completed 1 failure 0 "$lost$broke"
    expect "a release that ended itself for a machine that died" yes completed 1 cancelled 0 "$dead$watched"
    expect "one that ended itself, with a job that failed in its own work" no completed 1 cancelled 0 "$dead$broke$watched"
    expect "one that ended itself, with a newer release run" no completed 1 cancelled 1 "$dead$watched"
    expect "a run a person ended while a machine was silent" no completed 1 cancelled 0 "$by_hand"
    expect "a job that got no runner, and the watcher asking to run again" yes completed 1 failure 0 "$waited$watched"
    expect "the watcher alone asking to run again" no completed 1 failure 0 "$watched"
    expect "a run stopped by hand before its jobs started" no completed 1 cancelled 0 "$stopped"
    expect "a run a newer push replaced before it started" no completed 1 cancelled 1 ""
    expect "a newer release run" no completed 1 cancelled 1 "$silent"
    expect "a sixth attempt" no completed 6 failure 0 "$waited"
    expect "a fifth attempt" yes completed 5 failure 0 "$waited"
    expect "a run still going" no in_progress 2 none 0 "$waited"
    expect "a run that passed" no completed 1 success 0 ""
    expect "a run on another branch" no completed 1 failure 0 "$waited" rehearse
    if [ "$failed" -ne 0 ]; then
        exit 1
    fi
    echo "release-retry: every case is run again only when a machine was to blame"
}

case ${1:-} in
    run) retry "${2:?the release run to read, or newest}" "${3:-}" ;;
    check) check ;;
    *)
        echo "usage: release-retry.sh run <run id | newest> [--dry-run] | check" >&2
        exit 2
        ;;
esac

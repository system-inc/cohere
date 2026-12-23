#!/bin/bash
# Runs a release's Apple silicon install again when GitHub gave it no runner, until it has an answer (#tzzyj3b).
#
#     install-retry.sh run [--dry-run]    runs one release's install again, the newest that waits for one
#     install-retry.sh check              its cases, each against a stand-in GitHub
#
# consumer.yml leaves a note on a release whose install on Apple silicon got no runner, naming its run. This reads the
# newest releases for that note and runs the failed jobs of one such run again: the install, and the verdict after it,
# which takes the note off when the install passes, warns when it fails, and leaves the note when no runner came again.
# release-retry.yml runs it after the release's own retry, each time a release ends and on its schedule.
#
# It starts nothing while a release's own Mac build waits for a runner, since those are the same few, and one install at
# most each time, for the same reason. A release that has its Macs, or needs none yet, holds nothing back: on a busy day
# one is always running, and an install that waited for none would never start. A release still waiting a day after it was published is no longer a shortage to
# sit out, so it is tried no more, and this fails as that day passes, naming it, for a person to read. Only then, since
# a schedule that failed every quarter hour from then on would be a failure nobody reads.
set -euo pipefail

repository=${GITHUB_REPOSITORY:-system-inc/cohere}
day=86400
# Two of the quarter hours between scheduled runs, since GitHub starts them late when it's busy and can drop one.
said_for=1800

# releases prints the newest releases that carry the note, newest first: each one's version, the time it was published in
# seconds since 1970, and the run its note names. Replaced in check.
releases() {
    gh api "repos/$repository/releases?per_page=60" --jq '
        .[] | . as $release
        | (.body // "" | capture("> (?<version>[0-9.]+) is not checked on Apple silicon yet[^\n]*/actions/runs/(?<run>[0-9]+)"))
        | select("v" + .version == $release.tag_name)
        | [.version, ($release.published_at | fromdateiso8601), .run] | @tsv'
}

# release_wants_a_mac holds while a Mac build of a release run on main waits for its runner. Replaced in check.
release_wants_a_mac() {
    local going
    for going in $(gh api "repos/$repository/actions/workflows/release.yml/runs?branch=main&per_page=5" \
        --jq '.workflow_runs[] | select(.status == "in_progress") | .id'); do
        if gh api "repos/$repository/actions/runs/$going/jobs?filter=latest&per_page=100" \
            --jq '.jobs[] | select(.status == "queued") | .name' | grep -q '^build-mac '; then
            return 0
        fi
    done
    return 1
}

# status_of prints a run's status. Replaced in check.
status_of() {
    gh api "repos/$repository/actions/runs/$1" --jq .status
}

# got_no_mac holds when the run's Apple silicon install never got a runner, by GitHub's own notice (install-warning.sh).
# One that ran and failed is a failure to read, whatever the page still says. Replaced in check.
got_no_mac() {
    GITHUB_REPOSITORY=$repository bash "$(dirname "$0")/install-warning.sh" never-ran "$1" installed-on-apple-silicon
}

# run_again runs a run's failed jobs again, and every job after them. Replaced in check.
run_again() {
    gh run rerun "$1" --failed -R "$repository"
}

# now is the time in seconds since 1970. Replaced in check.
now() {
    date +%s
}

retry() {
    local dry_run=${1:-} waiting version made run waited overdue=0 started=0
    waiting=$(releases)
    if [ -z "$waiting" ]; then
        echo "no release waits for its Apple silicon install"
        return 0
    fi
    local held=0
    if release_wants_a_mac; then
        held=1
        echo "a release's Mac build waits for a runner, and an install would ask for the same ones, so none is started"
    fi
    while IFS=$'\t' read -r version made run; do
        waited=$(($(now) - made))
        if [ "$waited" -gt "$day" ]; then
            echo "$version has waited over a day for a Mac to install it on, so it is left for a person: run $run"
            if [ "$waited" -le $((day + said_for)) ]; then
                overdue=1
            fi
        elif [ "$held" -eq 1 ] || [ "$started" -eq 1 ]; then
            echo "$version waits for a later try"
        elif [ "$(status_of "$run")" != completed ]; then
            echo "$version is being installed now, in run $run"
            started=1
        elif ! got_no_mac "$run"; then
            echo "$version's install ran, or was stopped by hand, so it is not run again: run $run"
        elif [ "$dry_run" = --dry-run ]; then
            echo "would run $version's install again, in run $run"
            started=1
        else
            run_again "$run"
            echo "ran $version's install again, in run $run"
            started=1
        fi
    done <<< "$waiting"
    return "$overdue"
}

check() {
    local failed=0
    # expect <case> <exit> <runs started> <a release waits for a Mac, yes or no> <status of each run> <releases>
    #     [<runs whose install ran>]
    expect() {
        local got status=0 log
        log=$(mktemp)
        (
            releases() { printf '%b' "$rows"; }
            release_wants_a_mac() { [ "$waits" = yes ]; }
            status_of() { echo "$state"; }
            got_no_mac() { [[ " $ran " != *" $1 "* ]]; }
            run_again() { echo "$1" >> "$log"; }
            now() { echo 1000000; }
            rows=$6 waits=$4 state=$5 ran=${7:-}
            retry
        ) > /dev/null || status=$?
        got=$(tr '\n' ' ' < "$log" | sed 's/ $//')
        rm -f "$log"
        if [ "$status" -ne "$2" ] || [ "$got" != "$3" ]; then
            echo "install-retry: $1 exited $status and started \"$got\", want $2 and \"$3\"" >&2
            failed=1
        fi
    }
    expect "no release waiting" 0 "" no completed ""
    expect "one release waiting" 0 "11" no completed "0.2.9\t999000\t11\n"
    expect "two waiting, the newest alone" 0 "12" no completed "0.2.10\t999500\t12\n0.2.9\t999000\t11\n"
    expect "a release waiting for a Mac holds every install" 0 "" yes completed "0.2.9\t999000\t11\n"
    expect "an install already going is let finish" 0 "" no in_progress "0.2.10\t999500\t12\n0.2.9\t999000\t11\n"
    expect "a day's wait is left, and fails as the day passes" 1 "" no completed "0.2.9\t913000\t11\n"
    expect "a longer wait is left, and fails no more" 0 "" no completed "0.2.9\t900000\t11\n"
    expect "a day's wait doesn't hold a newer one" 1 "12" no completed "0.2.10\t999500\t12\n0.2.9\t913000\t11\n"
    expect "an install that ran and failed is never run again" 0 "" no completed "0.2.9\t999000\t11\n" 11
    expect "nor does it hold an older one that waits" 0 "11" no completed "0.2.10\t999500\t12\n0.2.9\t999000\t11\n" 12
    if [ "$failed" -ne 0 ]; then
        exit 1
    fi
    echo "install-retry: every case starts what it must"
}

case ${1:-} in
    run) retry "${2:-}" ;;
    check) check ;;
    *)
        echo "usage: install-retry.sh run [--dry-run] | check" >&2
        exit 2
        ;;
esac

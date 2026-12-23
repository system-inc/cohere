#!/bin/bash
# Re-runs a release whose only failure is a job GitHub never gave a runner, which it ends at 15 minutes (#sre66t7).
#
#     release-retry.sh <run id | newest> [--dry-run]
#
# release-retry.yml runs it when a release run on main fails. GitHub's macOS arm64 runners are short of capacity, and
# a job no runner takes is ended after 15 minutes with "The job was not acquired by Runner of type hosted even after
# multiple attempts", before any step. Four releases ended that way on Dec 3 and 4 (47164239405, 47173849696,
# 47363263980, 47398271055): build-mac got no Mac, everything after it was skipped, and the merge's change waited for
# the next release. No setting makes GitHub wait longer, so the release is run again instead.
#
# It also runs every fifteen minutes with `newest`, which reads the newest release run on main, because GitHub can
# drop the event that ends a run: 47896459204 failed on Dec 7 with a job no runner took, and no run of release-retry
# started for it. Only the newest run is worth reading, since a newer run releases an older one's changes too.
#
# It re-runs only when all of these hold, and says which one did not otherwise:
#   - the run failed, before its sixth attempt. A newer merge's release asks for a Mac as well, so it is the evening's
#     last one that needs them all: from Dec 15 to 22, 49 asks of 286 got no Mac, and two of those needed more than
#     three asks after it (#rgqvfkz)
#   - every failed or cancelled job of its latest attempt ran no step, and at least one carries GitHub's notice that
#     no runner took it, so a job that ran and failed is never retried as if the machine were to blame
#   - no newer release run exists on main, since the newer one releases this one's changes too, and a re-run of an
#     older commit entering the release group would hold the newer one back
# `gh run rerun --failed` runs the failed jobs again and every job after them, and keeps the jobs that succeeded,
# whose artifacts the run still holds. --dry-run says what it would do and changes nothing, which is how it was tried
# against past runs.
set -euo pipefail

run=$1
dry_run=${2:-}
repository=${GITHUB_REPOSITORY:-system-inc/cohere}
notice="was not acquired by Runner"

if [ "$run" = newest ]; then
    run=$(gh api "repos/$repository/actions/workflows/release.yml/runs?branch=main&event=push&per_page=1" \
        --jq '.workflow_runs[0].id // empty')
    if [ -z "$run" ]; then
        echo "GitHub listed no release run on main, so there is nothing to read"
        exit 1
    fi
    echo "the newest release run on main is $run"
fi

# A run still going, such as one the other road has just run again, gives its conclusion as an empty field, so the
# status is read first and the conclusion is read only when the run has ended.
read -r status attempt created branch event conclusion < <(gh api "repos/$repository/actions/runs/$run" \
    --jq '[.status, .run_attempt, .created_at, .head_branch, .event, (.conclusion // "none")] | @tsv')

if [ -z "${status:-}" ]; then
    echo "GitHub gave no answer for run $run, so it is left as it is"
    exit 1
fi
if [ "$status" != completed ]; then
    echo "run $run is $status, on attempt $attempt, so there is nothing to retry yet"
    exit 0
fi
if [ "$conclusion" != failure ]; then
    echo "run $run ended $conclusion, so there is nothing to retry"
    exit 0
fi
if [ "$branch" != main ] || [ "$event" != push ]; then
    echo "run $run is a $event on $branch, and only a push to main releases"
    exit 0
fi
if [ "$attempt" -ge 6 ]; then
    echo "run $run has had $attempt attempts, so it is left failed for a person to read"
    exit 0
fi

failed=$(gh api --paginate "repos/$repository/actions/runs/$run/jobs?filter=latest&per_page=100" \
    --jq '.jobs[] | select(.conclusion == "failure" or .conclusion == "cancelled") | [.id, (.steps | length), .name] | @tsv')
if [ -z "$failed" ]; then
    echo "run $run failed with no failed or cancelled job, so this can't tell why, and it is left failed"
    exit 0
fi

unacquired=0
while IFS=$'\t' read -r job steps name; do
    if [ "$steps" -ne 0 ]; then
        echo "$name ran $steps steps and failed, so run $run failed in its own work and is left failed"
        exit 0
    fi
    if gh api "repos/$repository/check-runs/$job/annotations" --jq '.[].message' | grep -q "$notice"; then
        echo "$name got no runner: GitHub's notice says it $notice"
        unacquired=$((unacquired + 1))
    else
        echo "$name ran no step, without GitHub's notice, as a job cancelled beside one that got no runner"
    fi
done <<< "$failed"

if [ "$unacquired" -eq 0 ]; then
    echo "no job of run $run carries GitHub's notice that no runner took it, so it is left failed"
    exit 0
fi

newer=$(gh api "repos/$repository/actions/workflows/release.yml/runs?branch=main&event=push&per_page=20" \
    --jq "[.workflow_runs[] | select(.created_at > \"$created\")] | length")
if [ "$newer" -ne 0 ]; then
    echo "a newer release run on main exists, which releases run $run's changes too, so it is not run again"
    exit 0
fi

if [ "$dry_run" = --dry-run ]; then
    echo "would run the failed jobs of run $run again, as attempt $((attempt + 1))"
    exit 0
fi
gh run rerun "$run" --failed -R "$repository"
echo "ran the failed jobs of run $run again, as attempt $((attempt + 1))"

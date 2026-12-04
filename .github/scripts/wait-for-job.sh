#!/bin/bash
# Waits inside a job for another job of the same run to succeed, so a job can start its own work before that one
# ends and take what it makes once it has.
#
#     wait-for-job.sh <job name> [<run id>]
#
# It exits 0 once the named job has ended in success, and 1 the moment it ends any other way, or when the run holds
# two of that name, or after JOB_WAIT_SECONDS (default 1200). A name the run never lists waits out the deadline,
# since a job not listed yet and one that will never be read the same. The run is $GITHUB_RUN_ID unless one is named,
# which is how it is tried against a past run by hand. Jobs are read with filter=latest, so a re-run attempt reads
# the job's newest attempt.
#
# release.yml's darwin-x64 job runs its proofs of the x64 package while assemble makes the dispatcher, then waits
# here for assemble before the install and launcher checks that need it (#sre66t7). GitHub's jobs API has answered
# 502 under load (Dec 4), so a failed read is retried until the deadline rather than taken as an answer.
set -euo pipefail

name=$1
run=${2:-${GITHUB_RUN_ID:?wait-for-job.sh needs a run id, or GITHUB_RUN_ID}}
repository=${GITHUB_REPOSITORY:-system-inc/cohere}
wait=${JOB_WAIT_SECONDS:-1200}
waited=0

while true; do
    if answer=$(gh api --paginate "repos/$repository/actions/runs/$run/jobs?filter=latest&per_page=100" \
        --jq ".jobs[] | select(.name == \"$name\") | .status + \" \" + (.conclusion // \"\")" 2>&1); then
        case "$answer" in
            *$'\n'*)
                echo "run $run holds more than one job named $name, so which to wait for can't be told:"
                echo "$answer"
                exit 1
                ;;
            "completed success")
                echo "$name succeeded after ${waited} s of waiting"
                exit 0
                ;;
            "completed "*)
                echo "$name ended ${answer#completed }, so what this job waited for will never come"
                exit 1
                ;;
            "")
                # GitHub lists a job only once the jobs it needs have ended, so assemble is absent while the
                # Linux and Windows builds it waits for still run (run 47337470039, read mid-run on Dec 4,
                # listed no publish while its proofs ran).
                answer="not listed yet"
                ;;
        esac
    else
        echo "reading run $run's jobs failed, retrying: $answer"
    fi

    if [ "$waited" -ge "$wait" ]; then
        echo "$name hasn't succeeded after ${wait} s (last read: ${answer:-nothing})"
        exit 1
    fi
    sleep 10
    waited=$((waited + 10))
done

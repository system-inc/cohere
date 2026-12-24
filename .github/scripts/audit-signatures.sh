#!/bin/bash
# Runs `npm audit signatures` in the current project, as the README tells a reader to, waiting while npm has not yet
# served the key a fresh release's attestations are signed with.
#
#     audit-signatures.sh run      in a project that installed the release: audits it, waiting up to 10 minutes
#     audit-signatures.sh check    the wait's cases, each against a stand-in npm
#
# npm serves a release's attestations before the key they name: 0.2.1115's audit, about six minutes after publish,
# answered "has attestations but no corresponding public key(s) can be found", and the same audit passed on a Mac a
# little later and on a rerun (#s0vc0je). That answer is a wait, so it is read again every 30 s, for up to 10 minutes,
# and past that exits 3 saying what it waited for: npm is late, and nothing about the release failed (#tzzyj3b). Any
# other failure is the release's, and exits 1 at once.
set -euo pipefail

# The words npm prints when an attestation names a key it doesn't serve yet.
unserved_key="no corresponding public key"

# audit_command runs npm's audit. Replaced in check by a stand-in npm.
audit_command() {
    npm audit signatures
}

# pause waits between reads. Replaced in check by nothing.
pause() {
    sleep "$1"
}

# audit runs the audit until it passes, it fails for another reason, or the attempts run out.
audit() {
    local attempts=${1:-21} interval=${2:-30} attempt output status
    output=$(mktemp)
    for ((attempt = 1; attempt <= attempts; attempt++)); do
        status=0
        audit_command 2>&1 | tee "$output" || status=${PIPESTATUS[0]}
        if [ "$status" -eq 0 ]; then
            rm -f "$output"
            return 0
        fi
        if ! grep -q "$unserved_key" "$output"; then
            rm -f "$output"
            echo "npm audit signatures failed for a reason other than a key npm hasn't served yet"
            return 1
        fi
        if [ "$attempt" -lt "$attempts" ]; then
            echo "npm doesn't serve the key this release's attestations name yet; asked again in $interval s" \
                "(attempt $attempt of $attempts)"
            pause "$interval"
        fi
    done
    rm -f "$output"
    echo "npm served no key for this release's attestations after $attempts reads, $(((attempts - 1) * interval)) s"
    return 3
}

# check_case audits against a stand-in npm that answers the unserved key so many times, then $2, and prints the audit's
# exit, then how many times npm was asked.
check_case() {
    local scratch status=0
    scratch=$(mktemp -d)
    (
        unserved=$1 after=$2
        pause() { :; }
        audit_command() {
            echo x >> "$scratch/asked"
            if [ "$(wc -l < "$scratch/asked")" -le "$unserved" ]; then
                echo "npm error @system-inc/cohere@0.2.9 has attestations but no corresponding public key(s) can be found"
                return 1
            fi
            case $after in
                pass) echo "2 packages have verified attestations" ;;
                tampered)
                    echo "npm error 1 package has an invalid attestation"
                    return 1
                    ;;
            esac
        }
        audit 4 30 > /dev/null
    ) || status=$?
    echo "exit $status asked $(wc -l < "$scratch/asked" | tr -d ' ')"
    rm -f "$scratch/asked"
    rmdir "$scratch"
}

check() {
    local failed=0 unserved after wanted got
    # Each case: how many reads answer the unserved key, what follows, and what the audit must end with.
    while read -r unserved after wanted; do
        got=$(check_case "$unserved" "$after")
        if [ "$got" != "${wanted//_/ }" ]; then
            echo "audit-signatures: $unserved unserved reads then $after gave \"$got\", where it must give" \
                "\"${wanted//_/ }\"" >&2
            failed=1
        fi
    done << 'CASES'
0 pass exit_0_asked_1
2 pass exit_0_asked_3
4 pass exit_3_asked_4
0 tampered exit_1_asked_1
1 tampered exit_1_asked_2
CASES
    # The third row is a key never served within the bound; the last two, a failure that isn't a wait, which is never
    # read again.
    if [ "$failed" -ne 0 ]; then
        exit 1
    fi
    echo "audit-signatures: every case waits as it must"
}

case ${1:-} in
    run) audit ;;
    check) check ;;
    *)
        echo "usage: audit-signatures.sh run | check" >&2
        exit 2
        ;;
esac

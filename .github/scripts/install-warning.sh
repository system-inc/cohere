#!/bin/bash
# Puts a warning on a release's page when a check of what npm serves of it failed, an install or its cached runs held
# to cold ones, or a note when all that's missing is no fault of the release, a runner for Apple silicon or npm's
# signing key that never came or a planted case that tested nothing, and takes both off when a later run for the same
# version passes.
#
#     install-warning.sh say <the same as add> <key> <cases>
#                                               does whichever of the next three the results call for, and exits 1 when
#                                               it warns; <key> is late when npm never served the key, <cases> is
#                                               at-fault when no cached run differs and a planted case tested nothing,
#                                               and each is empty if not
#     install-warning.sh add <version> <run> <registry> <installs> <apple silicon> <verification> <cached>
#                                               leaves one warning, and no note
#     install-warning.sh note <version> <run> <mac | key | cases>...
#                                               leaves a note for each thing that's missing, and no warning
#     install-warning.sh clear <version>        takes every such warning and note off
#     install-warning.sh never-ran <run> <job>  exits 0 when GitHub gave the run's job no runner, and 1 otherwise
#     install-warning.sh check                  the cases of all of these
#
# A failed run warns on the release, where a reader looks (#83nngqe). A failure can be npm's, not the release's:
# 0.2.1115's verification went red on a key npm hadn't served yet, and a rerun passed every job, but the warning
# stood until someone took it off by hand (#s0vc0je). So a passing run clears the warnings this script wrote for its
# version, each one whole, and leaves the rest of the notes as they are, a warning a person wrote among them.
#
# A job GitHub gives no runner failed nothing: 28 releases warned of an install that had never started, and the few
# warnings that meant something looked the same (#tzzyj3b). So that is a note, which says what isn't checked yet. So is
# npm's signing key when npm serves it late: over 17 minutes after the release once, and five releases warned of it.
#
# A planted case that tested no cache is our test's fault, where a cached run that differs can hide an error from whoever
# installs the release, so the page never says the one as it says the other (#457n68b). cohere-cache-proof tells them
# apart by its exit, and consumer.yml hands that on. No later run mends a case, so install-retry.sh looks for no such note.
set -euo pipefail

# warning_opening and warning_lead are the first two lines of every warning this script writes; clear removes exactly
# a block opening with both, and the blank line after it. warning_lead_of_installs is the second line of the ones that
# stand on releases up to 0.2.1457, written when an install was all that was checked, which clear takes off too.
warning_opening="> [!WARNING]"
warning_lead() {
    echo "> What npm serves of $1 did not pass every check"
}
warning_lead_of_installs() {
    echo "> Installing $1 from npm and gating a project with it did not pass on every runner"
}

# note_opening and a lead are a note's first two lines, as the warning's are. install-retry.sh finds a note by its lead.
note_opening="> [!NOTE]"
note_lead_of_mac() {
    echo "> $1 is not checked on Apple silicon yet"
}
note_lead_of_key() {
    echo "> $1's npm signatures are not checked yet"
}
note_lead_of_cases() {
    echo "> $1's cached runs were not all tested"
}

# read_notes prints the release's notes. Replaced in check.
read_notes() {
    gh release view "v$1" --repo "$GITHUB_REPOSITORY" --json body --jq .body
}

# write_notes sets the release's notes from the file at $2. Replaced in check.
write_notes() {
    gh release edit "v$1" --repo "$GITHUB_REPOSITORY" --notes-file "$2"
}

# add leaves the release with one warning naming this run, in place of any warning or note this script left before: a
# note says the install waits for a Mac, and install-retry.sh runs it again for as long as the note stands.
add() {
    local version=$1 run=$2 registry=$3 installs=$4 apple_silicon=$5 verification=$6 cached=$7 notes
    notes=$(mktemp)
    {
        echo "$warning_opening"
        echo "$(warning_lead "$version") (registry $registry, installs $installs, Apple silicon $apple_silicon, verification $verification, cached runs held to cold ones $cached): $run"
        echo
        read_notes "$version" | without_warnings "$version"
    } > "$notes"
    write_notes "$version" "$notes"
    rm -f "$notes"
}

# note leaves the release with a note for each thing that's missing, in place of any warning or note this script left
# before: every check that could run passed.
note() {
    local version=$1 run=$2 notes missing
    shift 2
    notes=$(mktemp)
    {
        for missing in "$@"; do
            echo "$note_opening"
            case $missing in
                mac) echo "$(note_lead_of_mac "$version"): GitHub had no Mac free to install it on, and it is tried again until one is. Every other check passed: $run" ;;
                key) echo "$(note_lead_of_key "$version"): npm had not served the key they are signed with, and it is tried again until it has. Every other check passed: $run" ;;
                cases) echo "$(note_lead_of_cases "$version"): a test case of ours tested nothing, which says nothing against this release. No cached run answered otherwise than a cold one, and every other check passed: $run" ;;
            esac
            echo
        done
        read_notes "$version" | without_warnings "$version"
    } > "$notes"
    write_notes "$version" "$notes"
    rm -f "$notes"
}

# jobs_of prints the run's jobs whose names open with $2, from every attempt, the newest first: each one's id and how
# many steps it ran. Replaced in check.
jobs_of() {
    gh api --paginate "repos/$GITHUB_REPOSITORY/actions/runs/$1/jobs?filter=all&per_page=100" \
        --jq ".jobs[] | select(.name | startswith(\"$2\")) | [.run_attempt, .id, (.steps | length)] | @tsv" |
        sort -rn | cut -f2-
}

# notices_of prints what GitHub annotated the job with. Replaced in check.
notices_of() {
    gh api "repos/$GITHUB_REPOSITORY/check-runs/$1/annotations" --jq '.[].message'
}

# never_ran holds when the run has the job, it ran no step, and GitHub's own notice says no runner took it, which is
# how release-retry.sh tells the same thing. A job that was skipped, or that ran and failed, carries no such notice.
# Running one job of a run again copies the others into the new attempt under new ids and without their notices, so a
# job with neither a step nor a notice says nothing, and the attempt before it is read: 0.2.1596's page called an install
# that never got a Mac cancelled, after another job was run again.
never_ran() {
    local job steps notices
    while read -r job steps; do
        if [ "$steps" -ne 0 ]; then
            return 1
        fi
        notices=$(notices_of "$job")
        if [ -n "$notices" ]; then
            [[ "$notices" == *"was not acquired by Runner"* ]]
            return
        fi
    done < <(jobs_of "$1" "$2")
    return 1
}

# without_warnings prints notes read on standard input with every warning and note this script wrote for the version
# removed: each block of an opening line, a line starting with its lead, and the blank line after them.
without_warnings() {
    local version=$1
    awk -v opening="$warning_opening" -v lead="$(warning_lead "$version")" \
        -v installs="$(warning_lead_of_installs "$version")" \
        -v note_opening="$note_opening" -v mac="$(note_lead_of_mac "$version")" \
        -v key="$(note_lead_of_key "$version")" -v cases="$(note_lead_of_cases "$version")" '
        { lines[NR] = $0 }
        END {
            line = 1
            while (line <= NR) {
                if (line < NR && ((lines[line] == opening &&
                    (index(lines[line + 1], lead) == 1 || index(lines[line + 1], installs) == 1)) ||
                    (lines[line] == note_opening &&
                    (index(lines[line + 1], mac) == 1 || index(lines[line + 1], key) == 1 ||
                    index(lines[line + 1], cases) == 1)))) {
                    line += 2
                    if (line <= NR && lines[line] == "") {
                        line++
                    }
                    continue
                }
                print lines[line]
                line++
            }
        }'
}

clear_warnings() {
    local version=$1 notes cleared
    notes=$(mktemp)
    cleared=$(mktemp)
    read_notes "$version" > "$notes"
    without_warnings "$version" < "$notes" > "$cleared"
    if cmp -s "$notes" "$cleared"; then
        echo "the release v$version carries no install warning or note, so its text is left as it is"
    else
        write_notes "$version" "$cleared"
        echo "every check of $version from npm passed, so the earlier warnings and notes are off its release"
    fi
    rm -f "$notes" "$cleared"
}

# say reads what every check of a version from npm came to and leaves its release saying so: nothing when all passed, a
# note for each thing that never came or tested nothing when that is all that's missing, and one warning otherwise.
say() {
    local version=$1 run=$2 registry=$3 installs=$4 apple_silicon=$5 verification=$6 cached=$7 key=$8 cases=$9
    local missing=()
    local no_runner="not run, no runner was free"
    if [ "$apple_silicon" != success ] && never_ran "${run##*/}" installed-on-apple-silicon; then
        apple_silicon=$no_runner
        missing+=(mac)
    fi
    if [ "$verification" = failure ] && [ "$key" = late ]; then
        verification="not finished, npm's key was late"
        missing+=(key)
    fi
    if [ "$cached" = failure ] && [ "$cases" = at-fault ]; then
        cached="not all tested, by a case's own fault"
        missing+=(cases)
    fi
    if [ "$registry" = success ] && [ "$installs" = success ] &&
        { [ "$cached" = success ] || [[ " ${missing[*]-} " == *" cases "* ]]; } &&
        { [ "$apple_silicon" = success ] || [ "$apple_silicon" = "$no_runner" ]; } &&
        { [ "$verification" = success ] || [[ " ${missing[*]-} " == *" key "* ]]; }; then
        if [ "${#missing[@]}" -eq 0 ]; then
            echo "every check of $version from npm passed"
            clear_warnings "$version"
        else
            echo "every check of $version that could run passed, and what is missing: ${missing[*]}"
            note "$version" "$run" "${missing[@]}"
        fi
        return 0
    fi
    add "$version" "$run" "$registry" "$installs" "$apple_silicon" "$verification" "$cached"
    echo "the check of $version from npm did not pass, and the release says so"
    return 1
}

# check_case clears a release whose notes are $1, with \n for each line break, or runs the command after $1 on it, and
# prints what the notes become, or "unwritten" when they were left alone.
check_case() {
    local scratch before=$1
    shift
    [ $# -gt 0 ] || set -- clear_warnings 0.2.9
    scratch=$(mktemp -d)
    (
        printf '%b' "$before" > "$scratch/notes"
        read_notes() { cat "$scratch/notes"; }
        write_notes() { cp "$2" "$scratch/written"; }
        # A run's Apple silicon job as say reads it: the runs ending in 2 got no runner, and the others ran.
        jobs_of() { [[ "$1" == *2 ]] && printf '7\t0\n' || printf '7\t4\n'; }
        notices_of() { echo "The job was not acquired by Runner of type hosted even after multiple attempts"; }
        "$@" > /dev/null || true
        if [ -f "$scratch/written" ]; then
            cat "$scratch/written"
        else
            echo unwritten
        fi
    )
    rm -f "$scratch/notes" "$scratch/written"
    rmdir "$scratch"
}

check() {
    local failed=0 warning installs other notes note wanted got
    warning="> [!WARNING]\n> What npm serves of 0.2.9 did not pass every check (registry success, installs success, verification failure): https://example.invalid/runs/1\n\n"
    other="> [!WARNING]\n> What npm serves of 0.2.8 did not pass every check (a run of another version)\n\n"
    notes="## What changed\n\n- a fix\n"

    expect() {
        local name=$1 before=$2 after=$3
        shift 3
        got=$(check_case "$before" "$@")
        if [ "$got" != "$(printf '%b' "$after")" ]; then
            echo "install-warning: $name became:" >&2
            printf '%s\n' "$got" | sed 's/^/    /' >&2
            failed=1
        fi
    }
    installs="> [!WARNING]\n> Installing 0.2.9 from npm and gating a project with it did not pass on every runner (registry success, installs failure, verification skipped): https://example.invalid/runs/1\n\n"
    expect "one warning is cleared" "$warning$notes" "$notes"
    expect "a warning of the installs alone is cleared" "$installs$notes" "$notes"
    expect "one of each is cleared" "$installs$warning$notes" "$notes"
    expect "two stacked warnings are both cleared" "$warning$warning$notes" "$notes"
    expect "notes with no warning are left unwritten" "$notes" "unwritten"
    expect "another version's warning is kept" "$other$notes" "unwritten"
    expect "a person's own warning is kept" "> [!WARNING]\n> Read this before upgrading.\n\n$notes" "unwritten"
    expect "a warning after the notes is cleared too" "$notes\n$warning" "$notes\n"

    note="> [!NOTE]\n> 0.2.9 is not checked on Apple silicon yet: GitHub had no Mac free to install it on, and it is tried again until one is. Every other check passed: https://example.invalid/runs/2\n\n"
    expect "a note is cleared" "$note$notes" "$notes"
    expect "a person's own note is kept" "> [!NOTE]\n> Read this before upgrading.\n\n$notes" "unwritten"
    expect "a release with no note gains one" "$notes" "$note$notes" note 0.2.9 https://example.invalid/runs/2 mac
    expect "a second note takes the first one's place" "$note$notes" "$note$notes" note 0.2.9 https://example.invalid/runs/2 mac
    expect "a note takes a warning's place" "$warning$notes" "$note$notes" note 0.2.9 https://example.invalid/runs/2 mac
    expect "another version's warning stands beside a note" "$other$notes" "$note$other$notes" note 0.2.9 https://example.invalid/runs/2 mac

    local failure="> [!WARNING]\n> What npm serves of 0.2.9 did not pass every check (registry success, installs success, Apple silicon failure, verification success, cached runs held to cold ones success): https://example.invalid/runs/2\n\n"
    expect "a warning takes a note's place" "$note$notes" "$failure$notes" add 0.2.9 https://example.invalid/runs/2 success success failure success success
    expect "a warning takes an earlier one's place" "$warning$notes" "$failure$notes" add 0.2.9 https://example.invalid/runs/2 success success failure success success

    # say over each way the checks can come out. The run ending in 2 is one whose Apple silicon job got no runner.
    local key_note ran=https://example.invalid/runs/3 none=https://example.invalid/runs/2
    key_note="> [!NOTE]\n> 0.2.9's npm signatures are not checked yet: npm had not served the key they are signed with, and it is tried again until it has. Every other check passed: RUN\n\n"
    expect "all passed clears a note of each kind" "$note${key_note/RUN/$none}$notes" "$notes" say 0.2.9 $ran success success success success success "" ""
    expect "no Mac is a note" "$notes" "$note$notes" say 0.2.9 $none success success cancelled success success "" ""
    expect "a late key is a note" "$notes" "${key_note/RUN/$ran}$notes" say 0.2.9 $ran success success success failure success late ""
    expect "neither came, and each has its note" "$notes" "$note${key_note/RUN/$none}$notes" say 0.2.9 $none success success cancelled failure success late ""
    warned() {
        printf '%s' "> [!WARNING]\n> What npm serves of 0.2.9 did not pass every check (registry success, installs $2, Apple silicon $3, verification $4, cached runs held to cold ones $5): $1\n\n$notes"
    }
    expect "a verification that failed on its own is a warning" "$notes" "$(warned $ran success success failure success)" say 0.2.9 $ran success success success failure success "" ""
    expect "a late key beside a failed install is a warning" "$notes" "$(warned $ran failure success "not finished, npm's key was late" success)" say 0.2.9 $ran success failure success failure success late ""
    expect "no Mac beside cached runs that differ is a warning" "$notes" "$(warned $none success "not run, no runner was free" success failure)" say 0.2.9 $none success success cancelled success failure "" ""
    expect "an Apple silicon install that failed is a warning, whatever the key" "$notes" "$(warned $ran success failure "not finished, npm's key was late" success)" say 0.2.9 $ran success success failure failure success late ""
    local cases_note
    cases_note="> [!NOTE]\n> 0.2.9's cached runs were not all tested: a test case of ours tested nothing, which says nothing against this release. No cached run answered otherwise than a cold one, and every other check passed: RUN\n\n"
    expect "a planted case at fault is a note" "$notes" "${cases_note/RUN/$ran}$notes" say 0.2.9 $ran success success success success failure "" at-fault
    expect "one at fault beside a late key and no Mac, and each has its note" "$notes" "$note${key_note/RUN/$none}${cases_note/RUN/$none}$notes" say 0.2.9 $none success success cancelled failure failure late at-fault
    expect "all passed clears the note of a case" "${cases_note/RUN/$none}$notes" "$notes" say 0.2.9 $ran success success success success success "" ""
    expect "a cached run that differs is a warning" "$notes" "$(warned $ran success success success failure)" say 0.2.9 $ran success success success success failure "" ""
    expect "a planted case at fault beside a failed install is a warning" "$notes" "$(warned $ran failure success success "not all tested, by a case's own fault")" say 0.2.9 $ran success failure success success failure "" at-fault
    expect "a cached job cancelled is a warning, whatever a case said" "$notes" "$(warned $ran success success success cancelled)" say 0.2.9 $ran success success success success cancelled "" at-fault

    # expect_ran holds never_ran, over a job of $3's steps annotated with $4, to $2.
    expect_ran() {
        got=ran
        if (
            jobs_of() { printf '%b' "$row"; }
            # Job 8 is a copy, with no notice of its own.
            notices_of() { [ "$1" = 8 ] || echo "$notice"; }
            row=$3 notice=$4
            never_ran 1 installed-on-apple-silicon
        ); then
            got=never
        fi
        if [ "$got" != "$2" ]; then
            echo "install-warning: $1 read as $got, want $2" >&2
            failed=1
        fi
    }
    notice="The job was not acquired by Runner of type hosted even after multiple attempts"
    expect_ran "a job no runner took" never "7\t0\n" "$notice"
    expect_ran "a job that ran and failed" ran "7\t4\n" "Process completed with exit code 1."
    expect_ran "a job cancelled before it started" ran "7\t0\n" "The run was canceled by @someone."
    expect_ran "a run with no such job" ran "" "$notice"
    expect_ran "a copy of a job no runner took" never "8\t0\n7\t0\n" "$notice"
    expect_ran "a copy of a job cancelled by hand" ran "8\t0\n7\t0\n" "The run was canceled by @someone."
    expect_ran "a job that ran, after one no runner took" ran "9\t4\n7\t0\n" "$notice"
    expect_ran "a job with no notice in any attempt" ran "8\t0\n" "$notice"
    if [ "$failed" -ne 0 ]; then
        exit 1
    fi
    echo "install-warning: every case reads and clears as it must"
}

usage() {
    echo "usage: install-warning.sh add <version> <run> <registry> <installs> <apple silicon> <verification> <cached> |" \
        "say <the same as add> <key> <cases> | note <version> <run> <mac | key | cases>... | clear <version> |" \
        "never-ran <run> <job> | check" >&2
    exit 2
}

case ${1:-} in
    add)
        [ $# -eq 8 ] || usage
        add "$2" "$3" "$4" "$5" "$6" "$7" "$8"
        ;;
    say)
        [ $# -eq 10 ] || usage
        shift
        say "$@"
        ;;
    note)
        [ $# -ge 4 ] || usage
        shift
        note "$@"
        ;;
    never-ran)
        [ $# -eq 3 ] || usage
        never_ran "$2" "$3"
        ;;
    clear)
        [ $# -eq 2 ] || usage
        clear_warnings "$2"
        ;;
    check) check ;;
    *) usage ;;
esac

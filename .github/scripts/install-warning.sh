#!/bin/bash
# Puts a warning on a release's page when a check of what npm serves of it failed, an install or its cached runs held
# to cold ones, and takes it off when a later run for the same version passes.
#
#     install-warning.sh add <version> <run> <registry> <installs> <verification> <cached>   prepends the warning
#     install-warning.sh clear <version>                                                    takes every such warning off
#     install-warning.sh check                                                              the clearing's cases
#
# A failed run warns on the release, where a reader looks (#83nngqe). A failure can be npm's, not the release's:
# 0.2.1115's verification went red on a key npm hadn't served yet, and a rerun passed every job, but the warning
# stood until someone took it off by hand (#s0vc0je). So a passing run clears the warnings this script wrote for its
# version, each one whole, and leaves the rest of the notes as they are, a warning a person wrote among them.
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

# read_notes prints the release's notes. Replaced in check.
read_notes() {
    gh release view "v$1" --repo "$GITHUB_REPOSITORY" --json body --jq .body
}

# write_notes sets the release's notes from the file at $2. Replaced in check.
write_notes() {
    gh release edit "v$1" --repo "$GITHUB_REPOSITORY" --notes-file "$2"
}

add() {
    local version=$1 run=$2 registry=$3 installs=$4 verification=$5 cached=$6 notes
    notes=$(mktemp)
    {
        echo "$warning_opening"
        echo "$(warning_lead "$version") (registry $registry, installs $installs, verification $verification, cached runs held to cold ones $cached): $run"
        echo
        read_notes "$version"
    } > "$notes"
    write_notes "$version" "$notes"
    rm -f "$notes"
}

# without_warnings prints notes read on standard input with every warning this script wrote for the version removed:
# each block of the opening line, a line starting with either lead, and the blank line after them.
without_warnings() {
    local version=$1
    awk -v opening="$warning_opening" -v lead="$(warning_lead "$version")" \
        -v installs="$(warning_lead_of_installs "$version")" '
        { lines[NR] = $0 }
        END {
            line = 1
            while (line <= NR) {
                if (lines[line] == opening && line < NR &&
                    (index(lines[line + 1], lead) == 1 || index(lines[line + 1], installs) == 1)) {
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
        echo "the release v$version carries no install warning, so its notes are left as they are"
    else
        write_notes "$version" "$cleared"
        echo "every check of $version from npm passed, so the earlier warnings are off its release"
    fi
    rm -f "$notes" "$cleared"
}

# check_case clears a release whose notes are $1, with \n for each line break, and prints what the notes become, or
# "unwritten" when clear left them alone.
check_case() {
    local scratch
    scratch=$(mktemp -d)
    (
        printf '%b' "$1" > "$scratch/notes"
        read_notes() { cat "$scratch/notes"; }
        write_notes() { cp "$2" "$scratch/written"; }
        clear_warnings 0.2.9 > /dev/null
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
    local failed=0 warning installs other notes got
    warning="> [!WARNING]\n> What npm serves of 0.2.9 did not pass every check (registry success, installs success, verification failure): https://example.invalid/runs/1\n\n"
    other="> [!WARNING]\n> What npm serves of 0.2.8 did not pass every check (a run of another version)\n\n"
    notes="## What changed\n\n- a fix\n"

    expect() {
        got=$(check_case "$2")
        if [ "$got" != "$(printf '%b' "$3")" ]; then
            echo "install-warning: $1 became:" >&2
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
    if [ "$failed" -ne 0 ]; then
        exit 1
    fi
    echo "install-warning: every case clears as it must"
}

case ${1:-} in
    add)
        [ $# -eq 7 ] || { echo "usage: install-warning.sh add <version> <run> <registry> <installs> <verification> <cached>" >&2; exit 2; }
        add "$2" "$3" "$4" "$5" "$6" "$7"
        ;;
    clear)
        [ $# -eq 2 ] || { echo "usage: install-warning.sh clear <version>" >&2; exit 2; }
        clear_warnings "$2"
        ;;
    check) check ;;
    *)
        echo "usage: install-warning.sh add <version> <run> <registry> <installs> <verification> <cached> | clear <version> | check" >&2
        exit 2
        ;;
esac

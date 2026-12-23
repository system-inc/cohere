#!/bin/bash
# Proves a staged platform binary's Go engine loads and analyzes a Go module natively, and keeps the
# standard library in the system store from one run to the next.
#
#     check-go-engine.sh <platform>
#     check-go-engine.sh linux-x64
#
# The steps that checked the standard-library table left release.yml with it, and they were the only run
# of a released binary's Go engine on linux-x64, linux-arm64, win32-x64 and darwin-x64, so a release whose
# Go engine could not load or analyze there passed every proof (#8xwq8px). Run from the directory holding
# ./dist, as release.yml leaves it, with a Go toolchain on PATH, since the engine reads the standard library
# from the Go installation it finds.
#
# The binary runs twice over a module this script writes, never one fetched, under a system store of its
# own. The first run must report the module's one finding and write the standard library into the store;
# the second must report it again and restore the standard library from the store, writing nothing new.
# Both pass --no-cache, so the project's findings cache cannot replay the second run and the standard
# library it reads must come from the store. Each run's --json summary is read with jq, which GitHub's
# ubuntu, macos and windows images carry.
set -euo pipefail

platform=$1
binary="$PWD/dist/cohere-$platform/bin/cohere"
if [ "${platform%%-*}" = "win32" ]; then
    binary="$binary.exe"
fi
if ! command -v jq > /dev/null; then
    echo "FAIL jq is not on PATH, so no run's summary can be read"
    exit 1
fi

gate=$(mktemp -d)
# Gone when the script ends, stopped or not, since a developer's machine keeps its temporary folder for days. A file
# still held open is left, and never changes what the script says.
trap 'rm -rf "${gate:?}" || true' EXIT
logs="$gate/logs"
module="$gate/module"
store="$gate/system-cache"
mkdir -p "$logs" "$module" "$store"

# native <path> is the path as the binary's platform spells it. On Windows, Git Bash's /tmp/... is not an
# absolute path to Go, and the engine refuses a relative COHERE_SYSTEM_CACHE.
native() {
    if [ "${platform%%-*}" = "win32" ]; then
        cygpath -m "$1"
    else
        echo "$1"
    fi
}

# The module and its one finding: go vet's printf check, which cohere's zero config turns on for every Go
# module, on a %s given an int. The file holds nothing else a rule could report.
printf 'module example.com/fixture\n\ngo 1.24\n' > "$module/go.mod"
cat > "$module/count.go" <<'GO'
package fixture

import "fmt"

// Describe says how many items there are.
func Describe(count int) string {
	return fmt.Sprintf("%s items", count)
}
GO
rule="cohere-go/printf"
file="count.go"
line=7

failures=0
fail() {
    echo "FAIL $1"
    failures=$((failures + 1))
}
pass() {
    echo "PASS $1"
}

# run <log> runs the binary over the module under the gate's own system store and prints its exit code.
run() {
    local status=0
    COHERE_SYSTEM_CACHE=$(native "$store") "$binary" --directory "$(native "$module")" --no-fix --no-cache --json \
        > "$logs/$1.json" 2> "$logs/$1.err" || status=$?
    echo "$status"
}

# summary <log> <field> prints a number from the run's packageCache summary, 0 when the field is absent,
# as the summary leaves a count of 0 out, and -1 when the run printed no summary, so no case passes on a
# run that never finished. Windows' jq ends its lines with a carriage return, which is dropped.
summary() {
    local value
    value=$(jq -r --arg field "$2" 'select(.kind == "summary") | .packageCache[$field] // 0' "$logs/$1.json" |
        tr -d '\r')
    echo "${value:--1}"
}

# finding <log> prints how many times the run reported the module's finding, by rule, file and line. The
# path's last element is read with either separator, since Windows may spell it with backslashes.
finding() {
    jq -r --arg rule "$rule" --arg file "$file" --argjson line "$line" \
        'select(.kind == "finding" and .rule == $rule and .line == $line
            and (.path | split("/") | last | split("\\") | last) == $file)' "$logs/$1.json" | jq -s length |
        tr -d '\r'
}

# show <log> prints what a run wrote, under a failed case.
show() {
    cat "$logs/$1.json" "$logs/$1.err"
}

# expect_finding <case> <log> <exit> holds that the run reported the finding and exited 1, as a finding does.
expect_finding() {
    local name=$1 log=$2 status=$3
    if [ "$status" != "1" ]; then
        fail "$name: exit $status, want 1"
        show "$log"
    elif [ "$(finding "$log")" != "1" ]; then
        fail "$name: $rule is not reported once at $file:$line"
        show "$log"
    else
        pass "$name"
    fi
}

# The first run computes the standard library and writes it into the empty store.
status=$(run first)
expect_finding "the first run reports $rule at $file:$line" first "$status"
written=$(summary first systemCacheWritten)
if [ "$written" -gt 0 ]; then
    pass "the first run writes the standard library into the system store ($written entries)"
else
    fail "the first run wrote nothing into the system store (systemCacheWritten $written)"
    show first
fi

# The second run, over the same module and store, restores what the first wrote.
status=$(run second)
expect_finding "the second run reports $rule at $file:$line" second "$status"
restored=$(summary second standardLibraryFromSystemCache)
if [ "$restored" -gt 0 ]; then
    pass "the second run restores the standard library from the system store ($restored packages)"
else
    fail "the second run restored nothing from the system store (standardLibraryFromSystemCache $restored)"
    show second
fi
written=$(summary second systemCacheWritten)
if [ "$written" -eq 0 ]; then
    pass "the second run writes nothing new into the system store"
else
    fail "the second run wrote $written entries into a store the first run filled"
    show second
fi

if [ "$failures" -gt 0 ]; then
    echo "$failures checks failed on $platform"
    exit 1
fi
echo "every check passed on $platform"

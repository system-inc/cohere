#!/bin/bash
# A throwaway on a throwaway branch, never for main (#qwm3wc2): lays TypeScript's tree at the pin this commit names,
# from TS_REPO, a git repository holding that pin, into the job's temporary folder, then times the kept copy's proof
# pass over it, six rounds, with uptime before and after. Run from the repository's root.
set -u
scratch="${LOOM_JOB_SCRATCH:-${TMPDIR:-/tmp}}/hash-bench"
mkdir -p "$scratch/tree"
pin=$(git ls-tree HEAD libraries/typescript_go | awk '{print $3}')
repository="${TS_REPO:?set TS_REPO to a git repository holding the TypeScript pin}"
if ! git -C "$repository" cat-file -e "${pin}^{commit}"; then
	echo "GAP bench: $repository holds no $pin"
	exit 3
fi
git -C "$repository" archive "$pin" | tar -x -C "$scratch/tree" || { echo "FAIL bench: laying $pin"; exit 1; }
git -C "$repository" ls-tree -r -z "$pin" > "$scratch/listing"
echo "pin $pin entries $(tr '\0' '\n' < "$scratch/listing" | grep -c .) blob_bytes $(git -C "$repository" ls-tree -r -l "$pin" | awk '$4 != "-" {s += $4} END {print s}')"
echo "machine $(uname -sm) cores $(getconf _NPROCESSORS_ONLN)"
echo "uptime before: $(uptime)"
HASH_BENCH_TREE="$scratch/tree" HASH_BENCH_LISTING="$scratch/listing" GOFLAGS=-buildvcs=false \
	go "test" -count=1 -run '^TestZZHashBenchThrowaway$' -v ./command/steward/ > "$scratch/bench.log" 2>&1
status=$?
echo "uptime after: $(uptime)"
grep -E 'round [0-9]|^--- |^ok|^FAIL' "$scratch/bench.log"
if [ $status -ne 0 ]; then
	tail -30 "$scratch/bench.log"
	echo "FAIL bench: exit $status"
	exit 1
fi
echo "PASS bench"

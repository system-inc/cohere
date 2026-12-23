source /opt/loom-proof/environment.sh && {
# What one edit costs adamic/no-prototype-member-copy on a generated project: a commit of cohere, __HEAD__, against its
# base, __BASE__, on one checker. It is a job's command on one of Loom's boxes, at a tree of the head, and whoever asks
# for the job fills in each word between double underscores.
#
# For each edit it prints the files moved, what each side cost, their ratio with its bar, how far two runs of one build
# lay apart, how often the rule reran, how many files its index read, and its findings. It exits 1 when an edit is over
# its bar, a comment reruns the rule or a finding is wrong; 3 when it can't tell; and 0 otherwise.
#
# It counts instructions where the box can, and CPU seconds where it can't. With __MUST_COUNT__ at 1 it ends at once on
# a box that can't.
#
# A change to another rule is held to a share of lint's own cost, __LINT_SHARE__, 0 for the bars above. Lint's own is the
# base's run after the edit less a run of its types alone after the same edit, and the bar is what that share adds.
gap() { echo "GAP: $1"; exit 3; }
size=__SIZE__ seed=__SEED__ rounds=__ROUNDS__ mustCount=__MUST_COUNT__ lintShare=__LINT_SHARE__
extras="__EXTRAS__" edits="__EDITS__"
[ "$rounds" -ge 2 ] || gap "one round shows no spread"
perf stat -x, -e instructions:u true 2>&1 | grep -qE '^[1-9][0-9]*,' && counts=instructions || counts=seconds
[ $counts = instructions ] || [ "$mustCount" != 1 ] || gap "this box can't count instructions, and this ask is for a box that can"

export GOMODCACHE="$LOOM_JOB_GOMODCACHE" GOPROXY=off GOSUMDB=off GOFLAGS=
[ -n "${LOOM_JOB_SCRATCH:-}" ] && export TMPDIR="$LOOM_JOB_SCRATCH/tmp" || export TMPDIR="${TMPDIR:-/tmp/job}"
mkdir -p "$TMPDIR" || gap "no folder to work in on this box"
export GOCACHE="$TMPDIR/gocache"
work=$(mktemp -d "$TMPDIR/generated.XXXXXX") || gap "no folder to work in on this box"
[ -n "$GOMODCACHE" ] || gap "no module cache on this box"
go version || gap "no go on this box"
[ "$(git rev-parse HEAD 2>/dev/null)" = "__HEAD__" ] || gap "the job's tree is not at __HEAD__"
build() {
	go build -buildvcs=false -o "$work/cohere-$1" ./command/cohere >"$work/build.log" 2>&1 && return
	tail -30 "$work/build.log"
	gap "the $1 binary did not build"
}

# The generator comes with the ask, since the head may not hold it, and so does the base's version of what the head
# changed: the files it adds by name, and a patch for the rest.
base64 -d <<'GENERATOR' | tar -xzf - || gap "the generator did not unpack"
__GENERATOR__
GENERATOR
go run ./internal/testing/generated_project/tools/write --folder "$work/written" --size $size --seed $seed $extras ||
	gap "no project was written"
# Where only some edits are asked for, by name, the rest are left out. Each edit's two sides have a cold run of their own.
if [ -n "$edits" ]; then
	grep -E "^(${edits// /|}) " "$work/written/edits.txt" >"$work/asked"
	[ "$(wc -l <"$work/asked")" = "$(echo $edits | wc -w)" ] || gap "one of the edits asked for isn't there: $edits"
	cp "$work/asked" "$work/written/edits.txt"
fi
# A head without the copy rule has none of its findings.
grep -q '"adamic/no-prototype-member-copy"' internal/rule_names/rule_names.generated.go && hasCopyRule=1 || hasCopyRule=0
# The head's own build says on standard error how many files the rule's index read, by a line added here to the function
# that joins it. A head with no such function has no count, and one that never made its index in a run read none.
index=$(grep -lE '^func \(build \*copyIndexBuild\) join\([^)]*\) \{$' internal/typescript_language/rules/adamic/*.go | head -1)
countsReads=0
if [ -n "$index" ]; then
	cp $index "$work/index.go"
	sed -E -i 's/^func \(build \*copyIndexBuild\) join\([^)]*\) \{$/&\n\tprintln("copy rule:", len(build.reads.Files), "files read")/' $index
	cmp -s $index "$work/index.go" || countsReads=1
fi
build head
while read -r path; do rm -f "$path"; done <<'ADDED'
__ADDED__
ADDED
base64 -d <<'PATCH' | gzip -dc >"$work/to-base.patch" || gap "the patch back to the base did not decode"
__PATCH__
PATCH
[ -s "$work/to-base.patch" ] && git apply --unidiff-zero --whitespace=nowarn "$work/to-base.patch" ||
	gap "the patch back to the base did not apply"
# The patch has no lines around its changes, to be small, so each file it makes is held to the base's own.
made=$(git apply --numstat "$work/to-base.patch" | cut -f3 | LC_ALL=C sort | git hash-object --no-filters --stdin-paths |
	sha256sum | cut -d' ' -f1)
[ "$made" = __BASE_FILES__ ] || gap "the patch did not make the base's files"
build base
cmp -s "$work/cohere-head" "$work/cohere-base" && gap "both sides built the same binary"
echo "built __HEAD__ and its base __BASE__"

# One CPU of each core, so no two runs share one.
cpus=($(lscpu -p=CPU,CORE,SOCKET 2>/dev/null | grep -v '^#' | awk -F, '!seen[$2","$3]++{print $1}'))
[ ${#cpus[@]} -ge 2 ] || gap "fewer than two cores on this box"
[ $counts = instructions ] && unit="billions of user instructions" addsIn="millions of them" ||
	{ unit="CPU seconds, user and system"; addsIn="milliseconds"; }
echo "box: $(uname -r), ${#cpus[@]} cores, $(free -g | awk '/^Mem/{print $7}') GiB free, load $(cut -d' ' -f1 /proc/loadavg)"

# field <name> <file>: a number of the run's JSON summary.
field() { grep '"kind":"summary"' "$2" | grep -oE "\"$1\":[0-9]+" | head -1 | cut -d: -f2; }

# run <side> <tree> <cache> <cpu> <log> [phase]: one run on one checker, pinned to one core, and what it cost, of every
# phase unless one is named.
run() {
	(
		cd "$2" && export COHERE_TEST_CHECKERS=1 TIMEFORMAT='%U %S'
		if [ $counts = instructions ]; then
			perf stat -x, -e instructions:u -o "$5.cost" -- taskset -c "$4" "$work/cohere-$1" ${6:-} --no-fix --json \
				--cache-directory "$3" >"$5" 2>"$5.err"
		else
			{ time taskset -c "$4" "$work/cohere-$1" ${6:-} --no-fix --json --cache-directory "$3" >"$5" 2>"$5.err"; } \
				2>"$5.cost"
		fi
	)
	if [ $counts = instructions ]; then
		grep instructions "$5.cost" | cut -d, -f1 | awk '{printf "%.4f\n", $1/1e9}'
	else
		tail -1 "$5.cost" | awk '{printf "%.4f\n", $1+$2}'
	fi
}

# broken <log> [phase]: why a run says nothing about a cost, and nothing when it is sound. Lint's walk is what says how
# many checkers there are, so a run of another phase alone, built with as many, doesn't.
broken() {
	grep -q '"kind":"summary"' "$1" || { echo "it printed no summary: $(tail -2 "$1.err" | cut -c1-200)"; return; }
	[ -n "${2:-}" ] || grep -q 'checkers: 1, under' "$1.err" || { echo "it wasn't on one checker"; return; }
	[ "$(field typeErrors "$1")" = 0 ] || { echo "it found type errors, so it never linted"; return; }
	awk '{exit !($1 > 0)}' "$1.took" || echo "its cost wasn't counted"
}

middle() { sort -n | awk '{v[NR]=$1} END {print (v[int((NR+1)/2)] + v[int((NR+2)/2)]) / 2}'; }

# lane <edit> <expected> <cpu> <cpu>: one edit. Each side has a tree and a warm cache of its own, and every round starts
# from a copy of that cache. The two sides of a round run at once on two cores and trade cores each round, so what else
# the box does reaches both.
lane() {
	edit=$1 expected=$2 first=$3 second=$4
	at="$work/lanes/$edit"
	mkdir -p "$at"
	warm() {
		cp -R "$work/written/project" "$at/$1"
		run "$1" "$at/$1" "$at/cache-$1" "$2" "$at/cold-$1" >"$at/cold-$1.took"
		run "$1" "$at/$1" "$at/cache-$1" "$2" "$at/idle-$1" >"$at/idle-$1.took"
		[ "$1 $lintShare" = "base 0" ] || [ "$1" = head ] ||
			run base "$at/base" "$at/cache-types" "$2" "$at/cold-types" --types >"$at/cold-types.took"
		cp -R "$work/written/edits/$edit/." "$at/$1/"
	}
	warm base $first &
	warm head $second &
	wait
	for side in base head; do
		why=$(broken "$at/cold-$side")
		[ -z "$why" ] || { echo "GAP $edit: $side's cold run: $why"; return; }
		grep -q '"replayed":true' "$at/idle-$side" ||
			{ echo "GAP $edit: $side's cache was not warm, since an unedited run replayed only part"; return; }
	done
	for round in $(seq $rounds); do
		[ $((round % 2)) = 0 ] && cores="$first $second" || cores="$second $first"
		for side in base head; do
			cp -R "$at/cache-$side" "$at/cache-$side-$round"
			run $side "$at/$side" "$at/cache-$side-$round" ${cores%% *} "$at/$round-$side" >"$at/$round-$side.took" &
			cores=${cores##* }
		done
		wait
		for side in base head; do
			why=$(broken "$at/$round-$side")
			[ -z "$why" ] || { echo "GAP $edit: $side's round $round: $why"; return; }
			replayed=$(field filesReplayed "$at/$round-$side")
			[ "${replayed:-0}" -ge $((size - 1)) ] && [ -n "$(field ranAgain "$at/$round-$side")" ] ||
				{ echo "GAP $edit: $side's round $round replayed ${replayed:-0} of $size files, so its cache was not warm"; return; }
		done
		echo "$(cat "$at/$round-base.took") $(cat "$at/$round-head.took")" >>"$at/pairs"
	done
	types=0
	if [ $lintShare != 0 ]; then
		run base "$at/base" "$at/cache-types" $first "$at/types" --types >"$at/types.took"
		why=$(broken "$at/types" --types)
		[ -z "$why" ] || { echo "GAP $edit: the run of types alone: $why"; return; }
		types=$(cat "$at/types.took")
	fi
	# The files whose types moved, as the base says it, from one more run that isn't counted.
	moved=$(cd "$at/base" && COHERE_TEST_CHECKERS=1 "$work/cohere-base" --no-fix --verbose \
		--cache-directory "$at/cache-base" 2>/dev/null | grep -oE 'shape-keyed on [0-9]+' | head -1 | grep -oE '[0-9]+')
	reads=-
	[ $countsReads = 0 ] || reads=$(awk '/^copy rule: [0-9]+ files read$/{read+=$3} END{print read+0}' "$at/1-head.err")
	copies() { grep -c '"rule":"adamic/no-prototype-member-copy"' "$at/1-$1"; }
	# How far apart the base's own runs lay, as a share of the least: a difference no bigger is the box's.
	spread=$(cut -d' ' -f1 "$at/pairs" | sort -n | awk 'NR==1{least=$1} {most=$1} END {print most/least - 1}')
	echo "$((${moved:-0} + 1)) $(cut -d' ' -f1 "$at/pairs" | middle) $(cut -d' ' -f2 "$at/pairs" | middle)" \
		"$(awk '{print $2/$1}' "$at/pairs" | middle) $spread" \
		"$(($(field ranAgain "$at/1-head") - $(field ranAgain "$at/1-base"))) $reads" \
		"$(copies base) $(copies head) $((expected * hasCopyRule)) $(cat "$at/cold-base.took") $(cat "$at/cold-head.took") $types" >"$at/row"
}

lanes=$((${#cpus[@]} / 2))
[ $lanes -gt 8 ] && lanes=8
index=0
while read -r edit expected paths; do
	lane "$edit" "$expected" ${cpus[$((index * 2))]} ${cpus[$((index * 2 + 1))]} >"$work/$edit.said" 2>&1 </dev/null &
	index=$((index + 1))
	[ $index -lt $lanes ] || { wait; index=0; }
done <"$work/written/edits.txt"
wait

# What the head adds is printed beside the ratio, since a base that got cheaper raises the ratio of the same addition.
echo "$size files from seed $seed, $rounds rounds, one checker, in $unit, and what the head adds in $addsIn; medians"
printf '%-15s %6s %9s %9s %7s %7s %6s %7s %7s %6s  %s\n' edit moved base head adds ratio bar spread reruns reads findings
failed=0 unsure=0
while read -r edit expected paths; do
	cat "$work/$edit.said"
	row="$work/lanes/$edit/row"
	[ -s "$row" ] || { echo "$edit: not measured"; unsure=1; continue; }
	read -r moved base head ratio spread reruns reads foundBase foundHead wanted coldBase coldHead types <"$row"
	echo "$coldBase $coldHead" >>"$work/colds"
	bar=1.05 said=""
	[ "$edit" = hub-type ] && bar=1.10
	if [ $lintShare != 0 ]; then
		bar=$(awk -v s=$lintShare -v b="$base" -v t="$types" 'BEGIN{printf "%.4f", 1 + s*(b-t)/b}')
		said=$(awk -v h="$head" -v b="$base" -v t="$types" 'BEGIN{printf " Lint is %.3f of the base, and the head adds %.2f%% of it.", b-t, 100*(h-b)/(b-t)}')
	fi
	[ "$foundBase" = 0 ] && [ "$foundHead" = "$wanted" ] || { said="$said WRONG: the head should have $wanted and the base 0."; failed=1; }
	case $edit in
	*-comment) [ "$reruns" = 0 ] || { said="$said OVER: a comment reruns the rule nowhere."; failed=1; } ;;
	esac
	case $(awk -v r="$ratio" -v s="$spread" -v b=$bar 'BEGIN{print (r-s > b) ? "over" : (r+s > b) ? "unsure" : "inside"}') in
	over) said="$said OVER its bar."; failed=1 ;;
	unsure) said="$said UNSURE: its bar is within the spread of its ratio."; unsure=1 ;;
	esac
	awk -v r="$ratio" -v s="$spread" 'BEGIN{d = r-1; if (d < 0) d = -d; exit !(d <= s)}' &&
		said="$said The two sides differ by no more than one build's runs do."
	adds=$(awk -v h="$head" -v b="$base" 'BEGIN{printf "%.1f", 1000 * (h - b)}')
	printf '%-15s %6s %9.3f %9.3f %7s %7.3f %6s %7.4f %7s %6s  %s\n' "$edit" "$moved" "$base" "$head" "$adds" "$ratio" \
		"$bar" "$spread" "$reruns" "$reads" "base $foundBase, head $foundHead.$said"
done <"$work/written/edits.txt"
[ -s "$work/colds" ] || gap "no edit was measured"
awk '{b+=$1; h+=$2} END {printf "cold: base %.3f, head %.3f, ratio %.3f, over %d runs a side\n", b/NR, h/NR, h/b, NR}' \
	"$work/colds"
[ -s "$work/lanes/hub-type/row" ] &&
	awk '{printf "type work: %.4f on the base for each file the hub moves\n", $2/$1}' "$work/lanes/hub-type/row"
[ $failed = 0 ] || { echo "FAIL: an edit is over its bar, a comment reran the rule or a finding is wrong"; exit 1; }
[ $unsure = 0 ] || gap "an edit was not measured, or its ratio is too near its bar to tell"
echo "PASS: every edit is inside its bar"
exit 0
}

package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/typescript_submodule"
	"github.com/system-inc/cohere/modules/jsonc"
	measuresettings "github.com/system-inc/cohere/steward"
	"github.com/system-inc/steward-go/source/steward"
)

// Every landing measures itself (#6wnsnq2), in Kirk's words "nothing gets committed to main without timing numbers".
// After the gate passes and before the landing is made, cohere-go is run on Shackler, the quiet house Mac that holds
// numbers of record, and what it measured is a record, the JSON performanceFile, read against the baseline, main's last
// landed record. The record lives beside main, never in its tree (#6v8r4nn, Kirk's ruling): the integrate job prints
// it on its last lines (landingLines), Loom keeps it by main's commit, and Loom hands the next job its baseline in
// performanceBaselineVariable. Until #6v8r4nn it was spliced into the landing's tree as Performance.jsonc.
//
// Rulings that keep it honest (@system_cohere, on #6wnsnq2):
//
//   - Every landing is measured, and a measurement never holds one back (Kirk's ruling, agreed by Loom on #mqnd074,
//     steward-go#24). The integrate job measures on Shackler herself, where Loom runs one job at a time; `steward
//     measure` claims her through the gap claim every org uses, so its window and a pair's never overlap. While she
//     is held, it waits, reading her claim every performanceAgain and saying whose claim it waits behind and since
//     when, and refuses once performanceWaitVariable's wait has passed, naming the holder. A measurement that runs
//     and fails says so in the box's words, and the landing lands without a record (landUnmeasured).
//   - What was gated is what lands, byte for byte: the tree that lands is the gated tree, the record outside it.
//   - The comparison is honest: a number is "moved" only when its new minimum to maximum range doesn't overlap the
//     old one, and "level" otherwise; another machine, another build or another shape of measurement is a line of its
//     own, never a comparison.
//   - The record says that the box was held quiet, and her load before and after. Held is not quiet: a measurement
//     whose settle gave up on her busy cores, during whose runs other processes used more than a quarter of her
//     cores, or, with nothing sampled, whose one-minute load before or after passes a quarter of them
//     (performanceBusy), records no numbers, its record saying why it skipped them, and the landing says why and that
//     a later landing measures (#6ex523f).
//   - A test-only landing measures too, and Go is the only language measured.
//
// A tree with no command/cohere, every integrate job test's fixture, has no cohere to time, and lands saying so.
// cohere's own tree always has it.

// performanceBaselineVariable holds the baseline a measurement is read against, main's last landed record, as its JSON
// bytes in base64's standard encoding, which Loom hands the integrate job, verify's older name beside the contract's
// STEWARD_PREVIOUS_BASELINE. Unset or empty, with the contract's unset too, there is no baseline, and the note says
// none was handed: Loom's series is seeded, so for the integrate job that means the hand-off broke, and `steward
// measure`, which nothing hands one, compares with nothing. A value that doesn't read is said in the note and never
// refuses.
const performanceBaselineVariable = "COHERE_PERFORMANCE_BASELINE"

// performanceBox is the Mac the measurement runs on: Shackler, who holds numbers of record (#rr818c8).
const performanceBox = "Shackler"

// performanceWaitVariable is how long a landing waits in line for Shackler while another holds her, as Go writes a
// duration. Unset, it is performanceWaitDefault, as long as a Mac's claim may stand: codebase's pairs claim her in
// slices of at most 15 minutes, so a waiting landing waits one slice at most, and the bound is the backstop.
const (
	performanceWaitVariable = "COHERE_DEV_PERFORMANCE_WAIT"
	performanceWaitDefault  = 2 * time.Hour
)

// performanceAgain is how long a landing waits, while Shackler is held, before it reads her claim again.
const performanceAgain = time.Minute

// performanceGapBound is the measurement's gap's --within. Its runs take about 30 seconds, and a build on a cold cache
// or a mirror that lags take minutes, so half an hour leaves them room while a run that hangs still gives her back.
const performanceGapBound = "30m"

// performanceScratch is the directory the measurement works in on Shackler, under the gate's scratch in loom's home.
const performanceScratch = macBoxScratch + "/performance"

// The reference is the fixed tree every landing also times beside the root, so the binary's speed reads apart from the
// tree changing (#0ng5wyx): an annotated tag, which a GitHub ruleset keeps from being moved or deleted, and whose date
// is its version, so a refresh is a new tag that starts a new series, and every record names the tag it was timed at
// (Kirk's ruling on #9kjfv3w). steward/Measure.jsonc names it, its tag and the commit the tag peels to, which the tag
// is resolved against and never trusted for (performanceReferenceIn), and Loom's runner reads the same file at the
// base, so steward and Loom read one reference and a refresh moves both. performanceReferenceTree is its name in the
// script's rows and its directory under the script's scratch, copied once on Shackler and kept. Where it holds
// TypeScript is read from its own `.gitmodules`, as the merge's is.
const performanceReferenceTree = "reference"

// measureFileName is the file the reference is read from, as its refusals name it, from the repository's root.
const measureFileName = "steward/Measure.jsonc"

// measureReferenceKeys are the keys Measure.jsonc's reference holds, all of them and nothing else: a key steward
// doesn't know may be one Loom reads, so the file is refused rather than read in part.
var measureReferenceKeys = []string{"tag", "tagObject", "commit", "pins"}

// measureReferenceTag is the reference's tag as Measure.jsonc may name it: performance/ and its version, in letters,
// digits, dots, underscores and dashes, so the script reads it back as one word between its quotes.
var measureReferenceTag = regexp.MustCompile(`^performance/[0-9A-Za-z._-]+$`)

// measureReference is the reference steward/Measure.jsonc names, as steward's binary embeds it, read once
// (measureReferenceOf). Every road reads it before it resolves the reference (performanceReferenceIn), so a file that
// doesn't read refuses there, in its own words, and nothing is measured.
var measureReference = sync.OnceValues(func() (performanceReferenceRecord, error) {
	return measureReferenceOf(measuresettings.MeasureFile())
})

// measureReferenceOf reads contents, a Measure.jsonc, into the reference it names: its tag and the commit the tag
// peels to. It reads strictly, as Loom does: the file holds reference alone, the reference exactly
// measureReferenceKeys, its tag measureReferenceTag, its tagObject and commit whole commits, and each of its pins a
// path and a whole commit. Anything else is refused, naming what, never read as a default.
func measureReferenceOf(contents []byte) (performanceReferenceRecord, error) {
	refused := func(format string, arguments ...any) (performanceReferenceRecord, error) {
		return performanceReferenceRecord{}, fmt.Errorf(measureFileName+" doesn't read: "+format, arguments...)
	}
	standard, standardError := jsonc.Standardize(contents)
	if standardError != nil {
		return refused("%v", standardError)
	}
	members, membersError := jsonc.ObjectMembers(standard, "the file")
	if membersError != nil {
		return refused("%v", membersError)
	}
	if _, found := members["reference"]; !found || len(members) != 1 {
		return refused("it holds %s, where it holds reference alone", strings.Join(slices.Sorted(maps.Keys(members)),
			", "))
	}
	reference, referenceError := jsonc.ObjectMembers(members["reference"], "its reference")
	if referenceError != nil {
		return refused("%v", referenceError)
	}
	if keys := slices.Sorted(maps.Keys(reference)); !slices.Equal(keys, slices.Sorted(slices.Values(
		measureReferenceKeys))) {
		return refused("its reference holds %s, where it holds %s", strings.Join(keys, ", "),
			strings.Join(measureReferenceKeys, ", "))
	}
	said := map[string]string{}
	for _, key := range []string{"tag", "tagObject", "commit"} {
		var value string
		if decodeError := json.Unmarshal(reference[key], &value); decodeError != nil {
			return refused("its reference's %s is %s, not a string", key, reference[key])
		}
		said[key] = value
	}
	if !measureReferenceTag.MatchString(said["tag"]) {
		return refused("its reference's tag is %q, where a tag is performance/ and its version", said["tag"])
	}
	for _, key := range []string{"tagObject", "commit"} {
		if !fullCommit.MatchString(said[key]) {
			return refused("its reference's %s is %q, not a whole commit's 40 hex digits", key, said[key])
		}
	}
	pins, pinsError := jsonc.ObjectMembers(reference["pins"], "its reference's pins")
	if pinsError != nil {
		return refused("%v", pinsError)
	}
	for _, path := range slices.Sorted(maps.Keys(pins)) {
		var pin string
		if decodeError := json.Unmarshal(pins[path], &pin); decodeError != nil || path == "" ||
			!fullCommit.MatchString(pin) {
			return refused("its reference pins %q at %s, where a pin is a path and a whole commit's 40 hex digits",
				path, pins[path])
		}
	}
	return performanceReferenceRecord{Tag: said["tag"], Commit: said["commit"]}, nil
}

// performanceReferenceVariable names another commit in the place of the one Measure.jsonc names, for a test: no
// test's repository can hold the tag's own commit, so the integrate job's tests tag one of their own and name it here.
const performanceReferenceVariable = "COHERE_DEV_PERFORMANCE_REFERENCE"

// performanceMarker opens every line the measurement's script prints for steward to read,
// performanceRefusedMarker the line it prints when it refuses to measure, its reason after it, and
// performanceSameBinaryMarker the line it prints, and stops at, when the binary it built is main's.
const (
	performanceMarker           = "steward-performance: "
	performanceRefusedMarker    = performanceMarker + "refused "
	performanceSameBinaryMarker = performanceMarker + "the same binary as main's"
)

// performancePathLine is performanceScript's line setting the path its build and runs read. The integrate job alone
// puts the real git's directory first on it (withIntegrateJobGit), so nothing it runs reaches macOS's /usr/bin/git and
// its xcrun, and the go the script runs is still the pinned toolchain's, named by the function after it
// (sharedBoxPinnedGo).
const performancePathLine = `export PATH="$goroot/bin:` + sharedBoxSystemPath + `"`

// The runs the script makes: performanceFills untimed runs before each cold row's rounds fill the binary's system
// store, the cold rows at the root and at the reference are timed performanceColdRounds and performanceReferenceRounds
// times, and the warm row, after one untimed run fills the project store, performanceWarmRounds times. Every row has
// more than one round, since a row of one is a range of one point, which any change moves.
const (
	performanceFills           = 2
	performanceColdRounds      = 3
	performanceReferenceRounds = 2
	performanceWarmRounds      = 3
)

// performanceBuild is how the script builds the binary it times: a release's Go build, without cohere-swift. The
// record's tools say it whole.
const performanceBuild = "CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags='-s -w'"

// performanceSchema is the record's schema (#hed1mkb). Schema 2 spells each key whole, minimum, maximum and system
// where schema 1 wrote min, max and sys (Kirk, Nov 23, #cc5ftw6), and schema 3 names the measurement checks where
// schema 2 named it engine (#9gjmwgs), and schema 4 times the reference at its tag, names its row reference where
// schema 3 named it by the bare commit it timed, and adds the top-level reference, the tag and the commit it peels to
// (#9kjfv3w), so a record of an older schema is another shape of measurement, its note's own line, never compared,
// and a renamed key is never read as a zero. The keys #6v8r4nn added, parent, against, measured and skipped, and the
// machine's unsettled (#x9a988v), raise no schema, since a record without them reads as it did: a record from before
// the settle said its give-up reads as settled, and is judged as it was measured. Adamic's Performance.jsonc still
// writes schema 2.
const performanceSchema = 4

// performanceSettleBlock waits, before the measurement's runs, for Shackler's busy cores to settle at or under a
// quarter of her cores (performanceQuietShare, which TestTheMeasurementWaitsForItsOwnBuildToSettle holds it to), for at
// most settleMost seconds, 180 unless set, and says its wait as the phase settle and the last idle share it read as
// her cpu before. Each look is one cpuSample, iostat's report over cpuInterval seconds, so a look is its own pause; a
// sample that doesn't read, from a box whose iostat gives no report, waits settlePause, 5 unless set, before the next,
// so it never spins. It waited on her one-minute load until J-3sh86rd, which spent 77.4 s here: the script's own 46 s
// build leaves that average near 16, and it decays over about a minute, so it took some 80 s to fall to 4 whatever
// was running, the instrument's lag rather than her load. Her idle share over two seconds says what runs now. A box
// still busy at the bound is measured all the same, and says `settle gave up after <seconds> s, busy <cores> of
// <cores>`, its last look's busy cores or unread, which marks her record unsettled (performanceBusy): the samples
// across the runs average what others used, and a load that stops a little into the runs averages under the bound
// while the cold rows ran on a busy box (the Go Square's must on #239).
const performanceSettleBlock = `settleCores=$(sysctl -n hw.ncpu)
settleBound=$(awk -v cores="$settleCores" 'BEGIN { printf "%.2f", cores * 0.25 }')
settleStarted=$(date +%s)
settled=""
while :; do
  idle=$(cpuSample | awk 'NF >= 6 && $(NF - 3) ~ /^[0-9.]+$/ { print $(NF - 3) }' || true)
  if awk -v idle="$idle" -v cores="$settleCores" -v bound="$settleBound" \
    'BEGIN { exit !(idle != "" && (100 - idle) / 100 * cores <= bound + 0) }'; then
    settled=1; break
  fi
  [ $(( $(date +%s) - settleStarted )) -lt "${settleMost:-180}" ] || break
  [ -n "$idle" ] || sleep "${settlePause:-5}"
done
phase settle
say "cpu before ${idle:-unread}"
if [ -z "$settled" ]; then
  settleBusy=$(awk -v idle="$idle" -v cores="$settleCores" \
    'BEGIN { if (idle == "") print "unread"; else printf "%.2f", (100 - idle) / 100 * cores }')
  say "settle gave up after $(( $(date +%s) - settleStarted )) s, busy $settleBusy of $settleCores"
fi
`

// performanceCpuSampleLine is the script's one sample of the whole box's CPU: iostat's second report over cpuInterval
// seconds, whose idle share is its fourth field from the end, as bench/pinned.zsh reads it. It is a line of its own
// so a test replaces it with a stand-in that says the shares it plants, and never reads the machine running the test.
const performanceCpuSampleLine = `cpuSample() {
  LC_ALL=C iostat -n 0 -c 2 -w "${cpuInterval:-2}" 2>/dev/null </dev/null | tail -n 1
}`

// performanceScript is what Shackler runs, from the steward that runs it rather than from the tree it measures, so
// no branch can change how it is measured, naming the reference by referenceTag, the tag Measure.jsonc names, which
// measureReferenceTag holds to one word. Its arguments are the commit, the commit the tag peels to, resolved in Go
// (performanceReferenceIn), the counts of fills, cold rounds, the reference's rounds and warm rounds, where the commit
// and the reference each hold TypeScript, read and checked in Go (compilerPin), so the script reads no path of its
// own, and, from the integrate job alone, main's binary's sha256 (performanceArguments). It works only under
// performanceScratch:
//
//   - It waits for her mirror to hold the commit (macBoxMirrorReads).
//   - It copies the root at the commit, and the reference once, at performanceReferenceTree, each with its TypeScript
//     at its pin, as #h38e6y7's kit copies them: clones sharing the mirrors' objects, kept across landings. A tree
//     whose compiler was copied to another path is cloned afresh rather than moved, and each act at the compiler's
//     place is held inside the tree (insideTree).
//   - It checks the Go toolchain against its digest (sharedBoxToolchainCheck) and the module cache against go.sum, and
//     builds the binary with them on a Go cache it keeps under the scratch across landings, so a build compiles only
//     what changed. The module cache is, in an integrate job (integrateJobLine), the set the box installed for it when
//     `GOMODCACHE` names one, read with `GOPROXY=off` and `GOSUMDB=off`, and otherwise a cache of the measurement's
//     own, filled from the proxy. A binary that is main's, by the sha256 it was handed, says
//     performanceSameBinaryMarker and stops.
//   - It waits for her CPU to settle (performanceSettleBlock), saying when it gave up on her, says her load before,
//     makes an empty system store for this binary, and runs cohere each time with the kit's clean environment under
//     /usr/bin/time -l: at the root two untimed fills and the cold rounds, at the reference two fills and its rounds,
//     at the root one untimed warm run and the warm rounds, and one timeline run. Each run says what it checked in
//     cohere's own words, its lint record's files walked and its summary's findings, and refuses without them. Then
//     it says the timeline's record, her idle share sampled across the runs, and her load after.
//
// Each phase says its milliseconds, so what costs what can be read.
func performanceScript(referenceTag string) string {
	return `set -euo pipefail
commit="$1"; reference="$2"; fills="$3"; coldRounds="$4"; referenceRounds="$5"; warmRounds="$6"; typeScript="$7"
referenceTypeScript="$8"; mainBinary="${9:-}"
referenceTag="` + referenceTag + `"
` + integrateJobLine + `
` + macBoxMirrorLine + `
base=` + performanceScratch + `
mkdir -p "$base"; cd "$base"
refuse() { echo "` + performanceRefusedMarker + `$*"; exit 1; }
say() { echo "` + performanceMarker + `$*"; }
# now is the wall clock in milliseconds: macOS's bash and date read whole seconds alone, and gap itself reads the Mac
# through /usr/bin/perl. phase says how long the phase it names took, from the end of the one before it.
now() { /usr/bin/perl -MTime::HiRes=time -e 'printf "%d", time * 1000'; }
phaseStarted=$(now)
phase() { phaseEnded=$(now); say "phase $1 $((phaseEnded - phaseStarted))"; phaseStarted=$phaseEnded; }
# named is the tree $1 as a person reads it: the reference by its tag, any other by its own name.
named() { if [ "$1" = ` + performanceReferenceTree + ` ]; then echo "$referenceTag"; else echo "$1"; fi; }
` + macBoxMirrorReads + `export GIT_CONFIG_GLOBAL="$safe"
held cohere.git "$commit" || refuse "` + macBoxMirrorLacks + `$commit"
phase mirror
# insideTree succeeds only when the path $2 beneath the tree $1 is no symbolic link and its parent, resolved physically,
# is $1 or beneath it, so no link a commit copies takes a removal, a clone or a checkout out of the tree.
insideTree() {
  local root parent
  root=$(cd -P "$1" && pwd -P) || return 1
  [ ! -L "$1/$2" ] || return 1
  parent=$(cd -P "$(dirname "$1/$2")" 2>/dev/null && pwd -P) || return 1
  case "$parent/" in ("$root"/*) return 0 ;; esac
  return 1
}
# copyTree checks the tree $1 out at the commit $2, with its TypeScript at the pin it records at $3, the path Go read
# from the commit's .gitmodules, each a clone sharing its mirror's objects. A clone is kept across landings, so a copy
# moves only what changed, and is cleaned of what the last landing's runs left in it. Its mark, beside it under $base,
# names the path its compiler was copied to, and a tree whose mark names another path, or none, is removed whole by its
# own fixed path and cloned afresh, so nothing is ever moved from a path a later commit may have made a link of. Each
# act at the compiler's place is held to insideTree first. It runs as the condition of a refusal, where set -e is off,
# so every command says its own failure.
copyTree() {
  where="$base/$1"; mark="$base/$1.typescript"
  if [ "$(cat "$mark" 2>/dev/null || true)" != "$3" ]; then
    rm -f "$mark" || return 1
    rm -rf "${where:?}" || return 1
  fi
  if [ ! -e "$where/.git" ]; then
    rm -rf "${where:?}" || return 1
    git clone -q --shared --no-checkout "$mirrors/cohere.git" "$where" || return 1
  fi
  git -C "$where" cat-file -e "$2^{commit}" 2>/dev/null || git -C "$where" fetch -q origin "$2" || return 1
  git -C "$where" checkout -q --detach --force "$2" || return 1
  entry=$(git -C "$where" ls-tree "$2" -- "$3") || return 1
  case "$entry" in ("160000 commit "*) ;; (*) refuse "$2 holds no gitlink at $3" ;; esac
  pin=$(git -C "$where" rev-parse "$2:$3") || return 1
  compiler="$where/$3"
  insideTree "$where" "$3" || refuse "$2's TypeScript at $3 resolves outside $where"
  git -C "$where" clean -q -f -d -x -e "/$3" || return 1
  held TypeScript.git "$pin" || refuse "this box's TypeScript mirror doesn't hold $pin"
  if [ ! -e "$compiler/.git" ]; then
    insideTree "$where" "$3" || refuse "$2's TypeScript at $3 resolves outside $where"
    rm -rf "$compiler" || return 1
    git clone -q --shared --no-checkout "$mirrors/TypeScript.git" "$compiler" || return 1
  fi
  insideTree "$where" "$3" || refuse "$2's TypeScript at $3 resolves outside $where"
  git -C "$compiler" cat-file -e "$pin^{commit}" 2>/dev/null || git -C "$compiler" fetch -q origin "$pin" || return 1
  git -C "$compiler" checkout -q --detach --force "$pin" || return 1
  echo "$3" > "$mark" || return 1
}
copyTree root "$commit" "$typeScript" || refuse "the root wasn't copied at $commit"
# The reference is copied once and kept: its mark names the commit it was copied at, and is written only once the copy
# is whole.
if [ "$(cat ` + performanceReferenceTree + `.copied 2>/dev/null || true)" != "$reference" ]; then
  held cohere.git "$reference" || refuse "` + macBoxMirrorLacks + `$reference"
  copyTree ` + performanceReferenceTree + ` "$reference" "$referenceTypeScript" ||
    refuse "$referenceTag wasn't copied at $reference"
  echo "$reference" > ` + performanceReferenceTree + `.copied
fi
rm -f "$safe"; trap - EXIT; unset GIT_CONFIG_GLOBAL
phase copy
goroot="` + macBoxGoroot + `"; digest="` + macBoxToolchainDigest + `"
` + performancePathLine + `
` + sharedBoxPinnedGo + `
` + sharedBoxToolchainCheck + `# The module set the box installed for an integrate job, kept before the account's Go
# settings go. Anywhere else a GOMODCACHE is the account's own, never read.
installedModules=""
[ -z "$integrateJob" ] || installedModules="${GOMODCACHE:-}"
unset GOFLAGS GOCACHE GOMODCACHE GOPATH GOWORK GOPROXY GONOSUMDB GONOSUMCHECK GOPRIVATE
unset GOINSECURE GOSUMDB
export GOROOT="$goroot" GOTOOLCHAIN=local GOENV=off
phase toolchain
# Every module of both trees' workspaces is confirmed and verified here, before any run, and the runs then go offline: a
# cache that held only some of them left the reference's modules missing, and its runs stopped at type errors, which
# read as a fast row (Nov 21). An integrate job has no network, by design, so Loom installs the module set it needs and
# names it in GOMODCACHE, and an integrate job's runs read that set with the proxy and the checksum database off: go mod
# download only confirms each module is there, and offline it fails naming the one that isn't. The checksum database is
# off because offline it can't answer, and go asks it for a module whose zip hash go.sum doesn't hold, as an older
# tree's sums can't be made to (J-r0b69ca). A module go.sum holds is held to it, and go mod verify fails one whose bytes
# changed since the box installed it; one go.sum doesn't hold is trusted as the box installed it. Outside an integrate
# job, as on the house Macs and for steward measure over a gap, or with no set named, the modules come from the proxy
# into a cache of the measurement's own under the scratch.
if [ -n "$installedModules" ]; then
  export GOMODCACHE="$installedModules" GOPROXY=off GOSUMDB=off
  say "modules the box's installed set at $installedModules, offline"
else
  export GOMODCACHE="$base/gomodcache"
  say "modules this measurement's own cache at $GOMODCACHE, from the proxy"
fi
for tree in root ` + performanceReferenceTree + `; do
  downloaded=$(cd "$tree" && go mod download 2>&1) ||
    refuse "go mod download failed at $(named "$tree"): $(echo "$downloaded" | tail -n 1)"
  verified=$(cd "$tree" && go mod verify 2>&1) ||
    refuse "go mod verify failed at $(named "$tree"): $(echo "$verified" | tail -n 1)"
done
cd root
phase modules
# The build's Go cache is kept under the scratch across landings, so a landing compiles only what it changed: the binary
# is built on a cache the box kept, as the record's tools say. A -trimpath build's bytes are the same on any cache.
# Under an integrate job whose runner declared a Go cache, its program in GOCACHEPROG, go builds through the runner's
# cache instead, and that is left as it is (#e94a6r4, system_cohere's ruling): this builds the binary under test, a
# warm build only shortens this phase, and what the measurement times is cohere's runs, never the build. The build
# phase names whose cache it built on, so a short build never reads as a faster cohere.
if [ -n "${GOCACHEPROG:-}" ]; then
  say "build-cache the runner's declared Go cache"
else
  say "build-cache the measurement's kept Go cache"
fi
built=$(GOCACHE="$base/gocache" ` + performanceBuild + ` -o "$base/cohere" ./command/cohere 2>&1) ||
  refuse "cohere didn't build at $commit: $(echo "$built" | tail -n 1)"
cd "$base"
phase build
say "tested $commit on $(go env GOOS)/$(go env GOARCH)"
# The binary's digest: a -trimpath build of the same source is the same bytes, so a landing that changed no file the
# binary compiles builds main's binary again, and its note can say any difference is the box's (#6wnsnq2).
binary=$(sha256sum "$base/cohere" | cut -d' ' -f1)
say "binary $binary"
# main's binary, when the integrate job names it (#6ex523f): built again, it is the program main's record already
# measured, so nothing runs, and the integrate job's record says it skipped.
if [ -n "$mainBinary" ] && [ "$binary" = "$mainBinary" ]; then echo "` + performanceSameBinaryMarker + `"; exit 0; fi
say "machine $(sysctl -n hw.ncpu) $(sysctl -n machdep.cpu.brand_string)"
say "go $(go env GOVERSION)"
# Her load as gap's own quiet lines read it, and the busiest processes beside it.
loadNow() {
  LC_ALL=C sysctl -n vm.loadavg 2>/dev/null </dev/null | tr -d '{}' | awk 'NF == 3 { print $1 " " $2 " " $3 }'
}
# One sample of her whole CPU, which the settle waits on and the sampler takes across the runs.
` + performanceCpuSampleLine + `
` + performanceSettleBlock + `say "load before $(loadNow)"
say "top before $(LC_ALL=C ps -Ao pid,user,pcpu,comm -r 2>/dev/null </dev/null | awk 'NR > 1 && NR <= 6 {
  name = $4; sub(/.*\//, "", name); top = top (top == "" ? "" : "; ") $1 " " $2 " " $3 " " name } END { print top }' |
  cut -b 1-400)"
# The binary's own system store, empty, which the fills fill; the reference's project store goes with it.
rm -rf system ` + performanceReferenceTree + `/.cache; mkdir system
clean=(env -u GOFLAGS -u PWD -u GOGC -u GOMEMLIMIT -u COHERE_SCRATCH_BUILDS_WIDTH -u COHERE_SYSTEM_CACHE -u GOARM64
  GOPROXY=off GOSUMDB=sum.golang.org GONOSUMDB='*')
# recorded is the number the field $2 holds in run.jsonl's first record of the kind $1, the first it names, or nothing
# when there is no such record: this bash has no jq, and python3 may not be there.
recorded() {
  grep -m 1 "\"kind\":\"$1\"" run.jsonl | grep -o "\"$2\":[0-9]*" | head -n 1 | cut -d : -f 2 || true
}
# cohereSaid is cohere's own last line in run.err, the one before /usr/bin/time's report, which run.err ends with.
cohereSaid() {
  awk '/ real +[0-9.]+ user +[0-9.]+ sys/ { exit } { last = $0 } END { print last }' run.err
}
# unrecordedSaid is why a run left no record the measure reads, from what the run left (#9q210cs): its exit, the lint
# phase's own outcome and detail, its first finding by place and the message's first line, and cohere's last words
# on stderr. A run whose types bail ends before lint, saying so only in its records, so a refusal that quoted stderr
# alone said nothing (J-2gcpc6k, a type error #151's merge with main brought).
unrecordedSaid() {
  phase=$(grep -m 1 '"kind":"phase","name":"lint"' run.jsonl |
    sed -E 's/.*"outcome":"([^"]*)".*"detail":"([^"\\]*).*/lint \1: \2/' || true)
  finding=$(grep -m 1 '"kind":"finding"' run.jsonl |
    sed -E 's/.*"file":"([^"]*)","line":([0-9]+).*"message":"([^"\\]*).*/first finding \1:\2 \3/' || true)
  case "$finding" in "first finding "*) finding=${finding/ $where\// } ;; *) finding="no finding" ;; esac
  said=$(cohereSaid)
  echo "exit $runCode; ${phase:-no lint phase record}; $finding; its last words: ${said:-none}"
}
# run runs cohere once at the tree $2 for the row $1, round $3 ("fill" for an untimed one), with the flags after,
# and says its wall, user and system milliseconds from /usr/bin/time, its exit, how many findings it printed, and what
# cohere's own records say it checked: the lint record's files walked and the summary's findings. A run that
# checked less reads faster, so a run with no record of what it checked measures nothing and refuses.
run() {
  runMode=$1; runTree=$2; runRound=$3; shift 3
  where="$base/$runTree"; runNamed=$(named "$runTree")
  rm -f run.jsonl run.err
  if (cd "$where" && "${clean[@]}" PWD="$where" COHERE_SYSTEM_CACHE="$base/system" COHERE_GO_CHILD=1 \
    /usr/bin/time -l "$base/cohere" go-language --contract 4 --root "$where" --no-fix "$@" > "$base/run.jsonl" \
    2> "$base/run.err"); then
    runCode=0
  else
    runCode=$?
  fi
  times=$(grep -E ' real +[0-9.]+ user +[0-9.]+ sys' run.err | tail -n 1 |
    awk '{ printf "%d %d %d", $1 * 1000 + 0.5, $3 * 1000 + 0.5, $5 * 1000 + 0.5 }' || true)
  [ -n "$times" ] || refuse "the $runMode run at $runNamed printed no times: $(tail -n 1 run.err)"
  findings=$(grep -c '"kind":"finding"' run.jsonl || true)
  walked=$(recorded lint filesWalked)
  [ -n "$walked" ] ||
    refuse "the $runMode run at $runNamed, round $runRound, printed no lint record: $(unrecordedSaid)"
  summarized=$(recorded summary findings)
  [ -n "$summarized" ] ||
    refuse "the $runMode run at $runNamed, round $runRound, printed no summary record: $(unrecordedSaid)"
  say "run $runMode $runTree $runRound $times $runCode $findings $walked $summarized"
  # A measured run at the root ends as the gate's did, with nothing found, so a finding there refuses the measurement,
  # and the refusal names what it saw (#4s7cnhq): the run's finding records, at most 20, each whole, the rest counted
  # from the run's own total. The reference's findings at its exit 1 are that older tree's honest run, and are never
  # said.
  # awk rather than grep and head, which pipefail would end on head's early close.
  if [ "$findings" -gt 0 ] && { [ "$runTree" != ` + performanceReferenceTree + ` ] || [ "$runCode" -ne 1 ]; }; then
    awk '/"kind":"finding"/ && said < 20 { said++; print }' run.jsonl |
      while IFS= read -r record; do say "finding $runMode $runTree $runRound $record"; done
  fi
}
# rounds runs the row $1 at the tree $2, $3 untimed fills and then $4 timed rounds, with the flags after.
rounds() {
  roundsMode=$1; roundsTree=$2; roundsFills=$3; roundsTimed=$4; shift 4
  round=1
  while [ "$round" -le "$roundsFills" ]; do run "$roundsMode" "$roundsTree" fill "$@"; round=$((round + 1)); done
  round=1
  while [ "$round" -le "$roundsTimed" ]; do run "$roundsMode" "$roundsTree" "$round" "$@"; round=$((round + 1)); done
  phase "$roundsMode-$(named "$roundsTree")"
}
# The whole box's idle share over the runs, from cpuSample every cpuInterval seconds, 2 unless set, so the record can
# say what other processes used while cohere ran (#s7esk3t): the runs' own CPU is /usr/bin/time's, and the rest of her
# busy share is someone else's. The sampler stops itself once the stop file is there, so nothing is signalled, and any
# end of the script, a refusal's included, writes it.
rm -f cpu.samples cpu.stop
(
  while [ ! -e "$base/cpu.stop" ]; do
    cpuSample >> "$base/cpu.samples" || break
  done
) </dev/null >/dev/null 2>&1 &
sampler=$!
trap ': > "$base/cpu.stop"' EXIT
rounds cold root "$fills" "$coldRounds" --no-cache
rounds cold ` + performanceReferenceTree + ` "$fills" "$referenceRounds" --no-cache
rounds warm root 1 "$warmRounds"
rounds timeline root 0 1 --no-cache --timeline
say "timeline $(grep -m 1 '"kind":"timeline"' run.jsonl || true)"
: > cpu.stop
wait "$sampler" || true
trap - EXIT
say "cpu every ${cpuInterval:-2} $(awk 'NF >= 6 { printf "%s ", $(NF - 3) }' cpu.samples 2>/dev/null || true)"
say "load after $(loadNow)"
`
}

// performanceSpread is one time of a row, in integer milliseconds: the median of its rounds, and their least and most.
type performanceSpread struct {
	Median  int64 `json:"median"`
	Minimum int64 `json:"minimum"`
	Maximum int64 `json:"maximum"`
}

// performanceChecked is what a row's rounds checked, each the same: the files cohere walked and the findings it
// printed. A row that checked less reads faster, so the note compares only rows that checked the same.
type performanceChecked struct {
	Files    int `json:"files"`
	Findings int `json:"findings"`
}

// performanceRow is a row's wall, user and system times, and what its rounds checked. Checked is a pointer since a
// record written before rows recorded it holds none, which the note says rather than reading it as nothing checked.
type performanceRow struct {
	Wall    performanceSpread   `json:"wall"`
	User    performanceSpread   `json:"user"`
	System  performanceSpread   `json:"system"`
	Checked *performanceChecked `json:"checked,omitempty"`
}

// performanceTimeline is the timeline run's level 1 wall areas, each the milliseconds from cohere's start to the
// stamp it names: the host's listing's end, the handover's end, the extra builds' end and the run's end. A stamp the
// run didn't take, a handover with no extra build, is left out.
type performanceTimeline struct {
	Listing  int64 `json:"listing,omitempty"`
	Handover int64 `json:"handover,omitempty"`
	Builds   int64 `json:"builds,omitempty"`
	Run      int64 `json:"run,omitempty"`
}

// performanceTimelineStamps are the timeline's stamps each area of performanceTimeline is read from, the host's, in the
// order the record names them.
var performanceTimelineStamps = []string{"host.listing.end", "handover.end", "builds.end", "run.end"}

// performanceRounds is how many timed rounds each row took.
type performanceRounds struct {
	Cold      int `json:"cold"`
	Reference int `json:"reference"`
	Warm      int `json:"warm"`
}

// performanceColdRows are the cold rows: every build's run with no project store, over a warm system store.
type performanceColdRows struct {
	Root      performanceRow `json:"root"`
	Reference performanceRow `json:"reference"`
}

// performanceWarmRows is the warm row: a run over the project store the run before it filled.
type performanceWarmRows struct {
	Root performanceRow `json:"root"`
}

// performanceTimelineRows is the timeline run's areas, at the root.
type performanceTimelineRows struct {
	Root performanceTimeline `json:"root"`
}

// performanceChecks is cohere-go's measurement.
type performanceChecks struct {
	Rounds   performanceRounds       `json:"rounds"`
	Cold     performanceColdRows     `json:"cold"`
	Warm     performanceWarmRows     `json:"warm"`
	Timeline performanceTimelineRows `json:"timeline"`
}

// performanceMachine is the box measured on, her cores and her load before and after, and whether she was held quiet,
// which a measurement taken inside her gap claim and under performanceBusy's bound is. A record that measured nothing
// says what it knows of her and leaves the rest out: one that built the baseline's binary names her alone, since the
// script stops before it reads her, and one whose box wasn't quiet says her load, and never that she was held quiet.
type performanceMachine struct {
	Name       string    `json:"name"`
	Cpu        string    `json:"cpu,omitempty"`
	Cores      int       `json:"cores,omitempty"`
	LoadBefore []float64 `json:"loadBefore,omitempty"`
	LoadAfter  []float64 `json:"loadAfter,omitempty"`
	// OthersCores is how many of her cores processes beside the measurement used, on average, while its runs ran
	// (performanceOthersCores), nil in a record whose script sampled none, as every record from before it did.
	OthersCores *float64 `json:"othersCores,omitempty"`
	// Unsampled says her script sampled her and iostat gave no report, so nothing is known of what ran during the
	// measurement: a record from before the samples says neither, and is read as it was measured.
	Unsampled bool `json:"unsampled,omitempty"`
	// Unsettled is the settle's give-up (performanceSettleBlock), nil when her CPU settled before the runs, as in
	// every record from before the settle said so.
	Unsettled *performanceUnsettled `json:"unsettled,omitempty"`
	HeldQuiet bool                  `json:"heldQuiet,omitempty"`
}

// performanceUnsettled is a settle that reached its bound with her still busy: the seconds it waited, and how many of
// her cores were busy at its last look, nil when that look's sample didn't read.
type performanceUnsettled struct {
	Seconds   int      `json:"seconds"`
	BusyCores *float64 `json:"busyCores,omitempty"`
}

// performanceTools is what ran: the binary, by the commit it was built at and how, the Go that built it, and the
// binary's sha256. Binary is empty in a record written before records held it, and Go in one that built the baseline's
// binary, whose script stops before it says its Go.
type performanceTools struct {
	Cohere string `json:"cohere"`
	Go     string `json:"go,omitempty"`
	Binary string `json:"binary,omitempty"`
}

// sha256Pattern is a sha256 as sha256sum prints it, which the measurement says its binary's digest as.
var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// performanceReferenceRecord is the reference a record's script ran at: the tag, and the commit it peeled to.
type performanceReferenceRecord struct {
	Tag    string `json:"tag"`
	Commit string `json:"commit"`
}

// performanceFile is a measurement's record (#hed1mkb's schema, with #6v8r4nn's keys): the commit measured and its
// first parent, main when it was measured; when; whether numbers were taken, and when they weren't, why; the machine
// and the tools; the reference its script ran at; the commit of the baseline it was read against, whenever a baseline
// read; the note; and the numbers. Checks is a pointer since a record that measured nothing carries none, and leaves
// the key out, and Reference one since a record whose script ran no row, as one of main's binary built again, names
// none.
type performanceFile struct {
	Schema     int                         `json:"schema"`
	Commit     string                      `json:"commit"`
	Parent     string                      `json:"parent,omitempty"`
	MeasuredAt string                      `json:"measuredAt"`
	Measured   bool                        `json:"measured"`
	Skipped    string                      `json:"skipped,omitempty"`
	Machine    performanceMachine          `json:"machine"`
	Tools      performanceTools            `json:"tools"`
	Reference  *performanceReferenceRecord `json:"reference,omitempty"`
	Against    string                      `json:"against,omitempty"`
	Note       string                      `json:"note,omitempty"`
	Checks     *performanceChecks          `json:"checks,omitempty"`
}

// performanceRun is one run of cohere the script said: its row's mode and tree, its round, "fill" for an untimed one,
// its times in milliseconds, its exit, how many findings it printed, and the files its lint record walked and the
// findings its summary counted.
type performanceRun struct {
	mode, tree, round               string
	wall, user, system              int64
	exit, findingsPrinted           int
	filesWalked, findingsSummarized int
}

// performanceMeasurement is everything the script said.
type performanceMeasurement struct {
	commit, platform, cpu, goVersion, binary string
	cores                                    int
	loadBefore, loadAfter                    []float64
	// cpuInterval is the seconds each of cpuIdle's samples spans, and cpuIdle each sample's idle share of all her
	// cores, in percent, as iostat says it, across the runs.
	cpuInterval float64
	cpuIdle     []float64
	cpuSaid     bool
	// unsettled is the settle's give-up, nil when she settled.
	unsettled *performanceUnsettled
	// phases are the script's phases, each as the job's account says it, "build 12.3s", the build's with the cache it
	// built on, buildCache, as "build 12.3s on the measurement's kept Go cache".
	phases     []string
	buildCache string
	runs       []performanceRun
	// findings are the finding records the script said of a run it would refuse, by the run (performanceRunKey), at
	// most 20 of each.
	findings map[string][]contract.FindingRecord
	timeline *contract.TimelineRecord
}

// performanceRunKey names a run by its row's mode and tree and its round, as the script's run and finding lines say
// them.
func performanceRunKey(mode string, tree string, round string) string {
	return mode + " " + tree + " " + round
}

// performanceFindingsSaidOf is what a refusal says of run's findings, found, what the script said of them: each as
// file:line, rule and message, its path from the tree's own root, and how many more the run found than were said, or
// nothing when none were said.
func performanceFindingsSaidOf(run performanceRun, found []contract.FindingRecord) string {
	if len(found) == 0 {
		return ""
	}
	said := make([]string, 0, len(found))
	for _, finding := range found {
		file := finding.File
		if _, within, inTree := strings.Cut(file, "/"+run.tree+"/"); inTree {
			file = within
		}
		said = append(said, fmt.Sprintf("%s:%d %s %s", file, finding.Line, finding.Rule, finding.Message))
	}
	text := ": " + strings.Join(said, "; ")
	if more := run.findingsPrinted - len(found); more > 0 {
		text += fmt.Sprintf("; and %d more", more)
	}
	return text
}

// performanceRows are the rows the note compares, by their mode and tree, which the note names each by
// (performanceTreeNamed).
var performanceRows = []struct {
	mode, tree string
	row        func(checks *performanceChecks) performanceRow
}{
	{"cold", "root", func(checks *performanceChecks) performanceRow { return checks.Cold.Root }},
	{"cold", performanceReferenceTree, func(checks *performanceChecks) performanceRow {
		return checks.Cold.Reference
	}},
	{"warm", "root", func(checks *performanceChecks) performanceRow { return checks.Warm.Root }},
}

// cohereToMeasure says whether gating's tree has a cohere to measure, a command/cohere. A tree without one comes with
// the sentence the job's account and the landing's body say of it, and a tree that can't be read with exit code 1,
// said.
func cohereToMeasure(git gitReader, worktree string, gating string) (string, bool, int) {
	cohereDirectory := strings.TrimPrefix(cohereSource, "./")
	mode, treeModeError := treeMode(git, worktree, gating, cohereDirectory)
	if treeModeError != nil {
		fmt.Fprintf(streams.Errors, "steward: reading whether there is a cohere to measure: %v\n", treeModeError)
		return "", false, 1
	}
	if mode == "" {
		said := fmt.Sprintf("Nothing measured: %s has no %s, so there is no cohere to time", shortCommit(gating),
			cohereDirectory)
		fmt.Fprintf(streams.Errors, "steward: %s\n", said)
		return said + ".", false, 0
	}
	return "", true, 0
}

// performanceTaken is what a measurement's road brought back, the gap to Shackler (measureOnShackler) or the integrate
// job's own bash (integrate_job_run.go): everything the script printed and how it ended, or why it never ran, when it
// started, main's binary's sha256 the script was handed, empty when it was handed none, and the reference it was
// handed, its tag and the commit it peeled to.
type performanceTaken struct {
	output      []byte
	unavailable string
	runError    error
	started     time.Time
	mainBinary  string
	reference   performanceReferenceRecord
}

// landMeasurement is the landing's measurement once a road has measured gating, whose first parent is parent: the
// record of what the script said, its note read against baseline, the sentence said of it, and an exit code, 0
// unless the measurement failed, said, which the landing then carries no record of. A measurement that records no
// numbers, since the script said the binary it built is the baseline's, mainBinary, or since its box wasn't quiet, is
// a skipped record, its sentence saying why.
func landMeasurement(
	gating string,
	parent string,
	baseline performanceBaseline,
	taken performanceTaken,
) (performanceFile, string, int) {
	if taken.unavailable != "" {
		fmt.Fprintf(streams.Errors, "steward: no measurement from %s: %s\n", performanceBox, taken.unavailable)
		return performanceFile{}, "", 1
	}
	refused := func(problem string) (performanceFile, string, int) {
		fmt.Fprintf(streams.Errors, "steward: %s's measurement failed: %s\n", performanceBox, problem)
		return performanceFile{}, "", 1
	}
	if taken.mainBinary != "" {
		same, platform, problem := sameBinaryAsMain(taken.output, gating, taken.mainBinary, taken.runError)
		if problem != "" {
			return refused(problem)
		}
		if same {
			// The script stops once it has said its binary, before it reads her machine or her Go, so the record
			// names her and the build alone.
			record := performanceFile{
				Schema:     performanceSchema,
				Commit:     gating,
				Parent:     parent,
				MeasuredAt: time.Now().UTC().Format(time.RFC3339),
				Skipped: fmt.Sprintf("the same binary as %s's record (sha256 %s)",
					shortCommit(baseline.record.Commit), taken.mainBinary[:min(12, len(taken.mainBinary))]),
				Machine: performanceMachine{Name: performanceBox},
				Tools:   performanceTools{Cohere: performanceBuilt(gating, platform), Binary: taken.mainBinary},
				Against: baselineAgainst(baseline),
			}
			said := fmt.Sprintf("Not measured: %s built %s in %s, %s, so not measured.", performanceBox,
				shortCommit(gating), time.Since(taken.started).Round(time.Second), record.Skipped)
			fmt.Fprintf(streams.Errors, "steward: %s\n", said)
			return record, said, 0
		}
	}
	measurement, problem := readPerformance(taken.output, gating, taken.reference.Tag, taken.runError)
	if problem != "" {
		return refused(problem)
	}
	record := performanceFileOf(measurement, gating, parent, taken.reference, time.Now())
	record.Against = baselineAgainst(baseline)
	if busy := performanceBusy(record.Machine); busy != "" {
		// A loaded box's numbers are its load's as much as cohere's, so the record keeps her machine and her load,
		// which say why, and none of the numbers, and never says she was held quiet.
		record.Measured, record.Checks, record.Machine.HeldQuiet = false, nil, false
		record.Skipped = performanceBox + " wasn't quiet, " + busy
		said := fmt.Sprintf("Not measured: %s, so %s's record holds no numbers, and a later landing measures.",
			record.Skipped, shortCommit(gating))
		fmt.Fprintf(streams.Errors, "steward: %s\n", said)
		return record, said, 0
	}
	fmt.Fprintf(streams.Errors, "steward: %s measured %s in %s: %s\n", performanceBox, shortCommit(gating),
		time.Since(taken.started).Round(time.Second), strings.Join(measurement.phases, ", "))
	record.Note = performanceNote(record, baseline)
	return record, fmt.Sprintf("Measured on %s: %s.", performanceBox, record.Note), 0
}

// sameBinaryAsMain reads whether the script, handed mainBinary, said the binary it built at commit is main's
// (performanceSameBinaryMarker), and stopped there, and the platform it said it tested on. A script that said so of
// another commit or another digest, or said so and then ended badly, is why it refuses the landing instead.
func sameBinaryAsMain(output []byte, commit string, mainBinary string, runError error) (bool, string, string) {
	tested, platform, binary, same := "", "", "", false
	scanner := bufio.NewScanner(bytes.NewReader(output))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(terminalColor.ReplaceAllString(scanner.Text(), ""))
		if line == performanceSameBinaryMarker {
			same = true
		}
		if rest, found := strings.CutPrefix(line, performanceMarker+"tested "); found {
			tested, platform, _ = strings.Cut(rest, " on ")
		}
		if rest, found := strings.CutPrefix(line, performanceMarker+"binary "); found {
			binary = strings.TrimSpace(rest)
		}
	}
	// Output read only in part never says the binary is main's: the skip waits for a whole read, and the measurement
	// that follows refuses with the read as its cause (readPerformance, #1wvvhvz).
	if scanner.Err() != nil {
		return false, "", ""
	}
	switch {
	case !same:
		return false, "", ""
	case runError != nil:
		return false, "", fmt.Sprintf("%s said the binary is main's, and then ended %s (%s)", performanceBox,
			describeEnd(runError), lastWords(output, describeEnd(runError)))
	case tested != commit || binary != mainBinary:
		return false, "", fmt.Sprintf("%s said the binary is main's, having built %q at %q, and main's is %s at %s",
			performanceBox, binary, tested, mainBinary, shortCommit(commit))
	}
	return true, strings.TrimSpace(platform), ""
}

// performanceQuietShare is the share of a box's cores other processes may use while the measurement runs, with the box
// still read as quiet, the share her busy cores settle to before it, and, in a record with no samples, the share her
// one-minute load may reach before and after: a quarter. Held means only that the box was claimed for the
// measurement, never that she was quiet: on Nov 26 Shackler measured main's record at a one-minute load of 12.6 and
// J-ge4cc9w's at 8.8 (17 over fifteen minutes), both held, and J-ge4cc9w's cold reference row read 3280 ms against the
// record's 2050.
const performanceQuietShare = 0.25

// performanceBusy is why machine wasn't quiet, empty when she was. A loaded box's numbers are its load's as much as
// cohere's, so no record holds them, never as main's (system_cohere's ruling, #6ex523f). A record whose runs were
// sampled is judged by what other processes used of her cores while the runs ran (OthersCores) alone, over
// performanceQuietShare of her cores: that quiet is what the numbers depend on. Her one-minute load lags what runs by
// about a minute, so read before it is mostly the measurement's own build, as it read about 16 on her 16 cores after
// J-3sh86rd's 46 s build, and read after it is mostly the measurement's own runs, five cold runs across her cores, so
// judging by it refused nearly every measurement on a box nothing else ran on (#114's J-003q17n: 3.84 before and 8.82
// after on 16 cores, #s7esk3t). A record whose script sampled nothing, as every record from before the samples, is
// read by its load before and after instead, as it was measured, and one whose sampler gave no report is too, saying
// so, so a sampler that can't run never reads as a loaded box (the Go Square's must). A record whose settle gave up
// with her busy cores read is busy whatever its samples say, since others that ease off a little into the runs
// average under the bound across them while the cold rows ran on a busy box (the Go Square's must on #239). One whose
// settle gave up with no sample read is judged by her load before as well, which is read once the settle's wait,
// three minutes at most, has let the build's load decay. It reads a measurement's machine
// before its record keeps any numbers, and a baseline's as its record says it, so a baseline taken on a loaded box, as
// the seed a7867bf3 was at 12.57 on 16 cores, is never compared against nor its binary trusted. A machine whose record
// says no load before, or no cores, or neither samples nor a load after, can't be read as quiet, so that is why: every
// whole record says her load before, which readPerformance refuses a measurement without.
func performanceBusy(machine performanceMachine) string {
	if machine.Cores <= 0 ||
		len(machine.LoadBefore) == 0 ||
		(machine.OthersCores == nil && len(machine.LoadAfter) == 0) {
		return "her record says no one-minute load before, nothing of what ran during it, or no cores, so she can't " +
			"be read as quiet"
	}
	bound := performanceQuietShare * float64(machine.Cores)
	if machine.Unsettled != nil {
		if machine.Unsettled.BusyCores != nil {
			return fmt.Sprintf("her CPU never settled before the runs: %.2f of her %d cores were still busy after "+
				"%d s, where a quiet box settles at or under %.2f", *machine.Unsettled.BusyCores, machine.Cores,
				machine.Unsettled.Seconds, bound)
		}
		if machine.LoadBefore[0] > bound {
			return fmt.Sprintf("her settle read no sample in %d s, so her load before judges her: her one-minute load "+
				"%.2f before on %d cores, where a quiet box stays at or under %.2f", machine.Unsettled.Seconds,
				machine.LoadBefore[0], machine.Cores, bound)
		}
	}
	if machine.OthersCores == nil {
		before, after := machine.LoadBefore[0], machine.LoadAfter[0]
		if before <= bound && after <= bound {
			return ""
		}
		unsampled := ""
		if machine.Unsampled {
			unsampled = "nothing was sampled of what ran during it (iostat gave no report), so her load before and " +
				"after judge her: "
		}
		return fmt.Sprintf("%sher one-minute load %.2f before and %.2f after on %d cores, where a quiet box stays at "+
			"or under %.2f", unsampled, before, after, machine.Cores, bound)
	}
	if *machine.OthersCores > bound {
		return fmt.Sprintf("other processes used %.2f of her %d cores on average while it ran, where a quiet box "+
			"gives them at most %.2f", *machine.OthersCores, machine.Cores, bound)
	}
	return ""
}

// cpuSamplesOf reads the script's cpu line, `every <seconds> <idle percent>...`: the seconds each sample spans and each
// sample's idle share. A line that doesn't read is no samples, which the record says as nothing sampled, never a
// refusal: the samples judge whether the box was quiet, and a box whose sampler couldn't run is judged as before them.
func cpuSamplesOf(rest string) (float64, []float64) {
	fields := strings.Fields(rest)
	if len(fields) < 3 || fields[0] != "every" {
		return 0, nil
	}
	interval, intervalError := strconv.ParseFloat(fields[1], 64)
	if intervalError != nil || interval <= 0 {
		return 0, nil
	}
	idle := []float64{}
	for _, field := range fields[2:] {
		share, shareError := strconv.ParseFloat(field, 64)
		if shareError != nil || share < 0 || share > 100 {
			return 0, nil
		}
		idle = append(idle, share)
	}
	return interval, idle
}

// performanceOthersCores is how many of her cores processes beside the measurement used on average while its runs
// ran: her busy core-seconds over the samples, each sample's busy share of her cores across its seconds, less the
// runs' own user and system time as /usr/bin/time said it, over the samples' seconds, to two places, and never under
// none, since iostat's whole percents can read a little under the runs' own. It is nil when nothing was sampled.
func performanceOthersCores(measurement performanceMeasurement) *float64 {
	if len(measurement.cpuIdle) == 0 || measurement.cpuInterval <= 0 || measurement.cores <= 0 {
		return nil
	}
	window := float64(len(measurement.cpuIdle)) * measurement.cpuInterval
	busy := 0.0
	for _, idle := range measurement.cpuIdle {
		busy += (100 - idle) / 100 * float64(measurement.cores) * measurement.cpuInterval
	}
	own := 0.0
	for _, run := range measurement.runs {
		own += float64(run.user+run.system) / 1000
	}
	others := math.Round(max(0, busy-own)/window*100) / 100
	return &others
}

// measure runs the measurement a landing makes, alone, at the commit its arguments name (the worktree's head unless
// one is given), and prints the record it would write with what each phase cost, landing nothing: for reading what the
// measurement costs, and for proving a change to it on the real box before it gates a landing. It waits for Shackler
// as a landing does, and reads its note against the baseline STEWARD_PREVIOUS_BASELINE or performanceBaselineVariable
// holds,
// read as it starts (performanceBaselineSetting), as a landing does.
func measure(arguments []string) int {
	stewardSetting, stewardError := stewardBaseline(steward.FromProcess().Variables)
	if stewardError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", stewardError)
		return 2
	}
	baselineSetting, settingError := performanceBaselineSetting(stewardSetting)
	if settingError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", settingError)
		return 2
	}
	worktree, worktreeError := gitOutput("", "rev-parse", "--show-toplevel")
	if worktreeError != nil {
		fmt.Fprintf(streams.Errors, "steward: measure runs inside a cohere worktree: %v\n", worktreeError)
		return 2
	}
	revision := "HEAD"
	if len(arguments) == 1 {
		revision = arguments[0]
	} else if len(arguments) > 1 {
		fmt.Fprintln(streams.Errors, "steward: measure takes one commit at most")
		return 2
	}
	commit, commitError := gitOutput(worktree, "rev-parse", "--verify", revision+"^{commit}")
	if commitError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", commitError)
		return 2
	}
	// Read and checked here, as the integrate job's copy checks it, since this road runs no preflight: the script
	// copies the compiler to this path and reads none of its own.
	typeScript, pathError := typescript_submodule.PathAt(worktree, commit)
	if pathError == nil {
		_, pathError = compilerPin(worktree, commit, typeScript)
	}
	if pathError != nil {
		fmt.Fprintf(streams.Errors, "steward: where %s holds TypeScript: %v\n", shortCommit(commit), pathError)
		return 2
	}
	// The reference is resolved from the repository the commit was read in, before Shackler is asked.
	named, namedError := measureReference()
	if namedError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", namedError)
		return 1
	}
	reference, refusal := performanceReferenceIn(gitOutput, worktree, []performanceStore{
		{name: "this worktree's repository", repository: worktree},
	}, "`git fetch origin tag "+named.Tag+"` brings it")
	if refusal != "" {
		fmt.Fprintf(streams.Errors, "steward: %s\n", refusal)
		return 1
	}
	wait, waitError := waitSetting(performanceWaitVariable, os.Getenv(performanceWaitVariable), performanceWaitDefault)
	if waitError != nil {
		fmt.Fprintf(streams.Errors, "steward: %v\n", waitError)
		return 2
	}
	started := time.Now()
	output, unavailable, runError := measureOnShackler(worktree, commit, typeScript, reference, wait)
	if unavailable != "" {
		fmt.Fprintf(streams.Errors, "steward: no measurement from %s: %s\n", performanceBox, unavailable)
		return 1
	}
	measurement, problem := readPerformance(output, commit, reference.tag, runError)
	if problem != "" {
		fmt.Fprintf(streams.Errors, "steward: %s's measurement refused: %s\n%s\n", performanceBox, problem,
			lastWords(output, describeEnd(runError)))
		return 1
	}
	fmt.Fprintf(streams.Errors, "steward: %s measured %s in %s: %s\n", performanceBox, shortCommit(commit),
		time.Since(started).Round(time.Second), strings.Join(measurement.phases, ", "))
	// Ignored: a root commit has no first parent, and its record names none.
	parent, _ := gitOutput(worktree, "rev-parse", "--verify", "--quiet", commit+"^1")
	current := performanceFileOf(measurement, commit, parent,
		performanceReferenceRecord{Tag: reference.tag, Commit: reference.commit}, time.Now())
	baseline := readPerformanceBaseline(baselineSetting)
	current.Against = baselineAgainst(baseline)
	current.Note = performanceNote(current, baseline)
	contents, renderError := renderPerformance(current)
	if renderError != nil {
		fmt.Fprintf(streams.Errors, "steward: writing the record: %v\n", renderError)
		return 1
	}
	fmt.Fprint(streams.Output, string(contents))
	return 0
}

// waitSetting reads the setting of a wait in line, variable's, as Go writes a duration: fallback when it is empty, and
// refused, naming variable, when it is no wait. A measurement waits so for Shackler (performanceWaitVariable).
func waitSetting(variable string, setting string, fallback time.Duration) (time.Duration, error) {
	if strings.TrimSpace(setting) == "" {
		return fallback, nil
	}
	wait, parseError := time.ParseDuration(strings.TrimSpace(setting))
	if parseError != nil || wait <= 0 {
		return 0, fmt.Errorf("%s=%q is no wait, which Go writes as 2h or 90m", variable, setting)
	}
	return wait, nil
}

// measureOnShackler puts commit in Loom's feed and runs performanceScript on Shackler in her gap, its compiler copied
// to typeScript and the reference at reference, named by its tag, waiting in line while another holds her, and
// returns everything the gap printed and how it ended. It returns why she never measured it instead, which refuses the
// landing: the feed didn't take it, or she stayed held through wait.
//
// A Mac's gap waits on another org's claim for as long as a claim may stand rather than refusing, so her claim is read
// first, `gap --box Shackler`, which exits 0 only while she is free and otherwise says whose claim holds her and since
// when. A claim taken between that read and the gap is waited on too, once gap says she stayed held.
func measureOnShackler(
	worktree string,
	commit string,
	typeScript string,
	reference performanceReferenceResolved,
	wait time.Duration,
) ([]byte, string, error) {
	pushed, pushError := loomCombined(worktree, "loom", "push", "--feed", commit, "--repository", "cohere")
	if pushError != nil {
		return nil, fmt.Sprintf("Loom's feed didn't take %s (%s)", shortCommit(commit),
			lastWords(pushed, describeEnd(pushError))), nil
	}
	// Encoded, so nothing in the script is read by a shell before the box's bash: gap's command is one argument to ssh.
	remote := "echo " + base64.StdEncoding.EncodeToString([]byte(performanceScript(reference.tag))) +
		" | base64 -d | bash -s -- " +
		strings.Join(performanceArguments(commit, typeScript, reference, ""), " ")
	started := time.Now()
	// asked is how many times her claim has been read. A measurement always reads it twice before it refuses, so a
	// wait shorter than one read still reads it again.
	asked := 0
	for {
		asked++
		read, readError := loomCombined(worktree, "loom", "gap", "--box", performanceBox)
		if readError == nil {
			fmt.Fprintf(streams.Errors, "steward: measuring %s on %s in her gap\n", shortCommit(commit),
				performanceBox)
			streams.Show(streams.Errors)
			output, runError := loomCombined(worktree, "loom", "gap", "--box", performanceBox, "--within",
				performanceGapBound, "--", "ssh", performanceBox, remote)
			if !gapHeld(runError, output) {
				return output, "", runError
			}
			read, readError = output, runError
		}
		holder := lastWords(read, describeEnd(readError))
		waited := time.Since(started)
		if waited >= wait && asked >= 2 {
			return nil, fmt.Sprintf("%s stayed held through %s of waiting: %s", performanceBox,
				waited.Round(time.Second), holder), nil
		}
		again := max(min(performanceAgain, wait-waited), 0)
		fmt.Fprintf(streams.Errors, "steward: %s is held: %s; the measurement waits in line, reading her claim "+
			"again in %s, %s of %s waited\n", performanceBox, holder,
			again.Round(time.Second), waited.Round(time.Second), wait)
		streams.Show(streams.Errors)
		time.Sleep(again)
	}
}

// performanceReferenceResolved is the reference as performanceReferenceIn resolved it: its tag, the commit the tag
// peels to, and where that commit holds TypeScript, read from its own `.gitmodules`.
type performanceReferenceResolved struct {
	tag        string
	commit     string
	typeScript string
}

// performanceStore is a repository performanceReferenceIn reads the reference's tag in, and what it is called in a
// refusal.
type performanceStore struct {
	name       string
	repository string
}

// performanceReferenceIn resolves the tag Measure.jsonc names (measureReference), `refs/tags/<tag>^{commit}`, in the
// first of stores that holds it, read through git, and reads where the commit it peels to holds TypeScript, from that
// commit's own `.gitmodules` in repository, which holds every store's objects, held to its gitlink as the merge's is
// (compilerPin). A Measure.jsonc that doesn't read is refused first, in its own words. The tag is never trusted: one
// that peels to any commit but the one Measure.jsonc names, or the one performanceReferenceVariable names in its
// place, is refused, naming both. When no store holds it, the refusal names each store and whether it exists, and ends
// on owed, who owes the tag and whose red it isn't.
func performanceReferenceIn(
	git gitReader,
	repository string,
	stores []performanceStore,
	owed string,
) (performanceReferenceResolved, string) {
	named, namedError := measureReference()
	if namedError != nil {
		return performanceReferenceResolved{}, namedError.Error()
	}
	expected := settingOr(performanceReferenceVariable, named.Commit)
	looked := []string{}
	for _, store := range stores {
		peeled, peelError := git(store.repository, "rev-parse", "--verify", "--quiet",
			"refs/tags/"+named.Tag+"^{commit}")
		if peelError != nil || peeled == "" {
			exists := "which doesn't exist"
			if _, statError := os.Stat(store.repository); statError == nil {
				exists = "which exists and doesn't hold it"
			}
			looked = append(looked, fmt.Sprintf("%s at %s, %s", store.name, store.repository, exists))
			continue
		}
		if peeled != expected {
			return performanceReferenceResolved{}, fmt.Sprintf("the tag %s in %s at %s peels to %s, where it peels to "+
				"%s, so nothing is timed against another tree", named.Tag, store.name, store.repository,
				peeled, expected)
		}
		typeScript, pathError := typescript_submodule.PathAt(repository, peeled)
		if pathError == nil {
			_, pathError = compilerPin(repository, peeled, typeScript)
		}
		if pathError != nil {
			return performanceReferenceResolved{}, fmt.Sprintf("where %s, at %s, holds TypeScript: %v",
				named.Tag, shortCommit(peeled), pathError)
		}
		return performanceReferenceResolved{tag: named.Tag, commit: peeled, typeScript: typeScript}, ""
	}
	return performanceReferenceResolved{}, fmt.Sprintf("no store holds the tag %s, which every measurement also "+
		"times: %s; %s", named.Tag, strings.Join(looked, "; "), owed)
}

// performanceArguments are performanceScript's arguments for a measurement of commit: the reference's commit, the
// counts of fills and of each row's rounds, where commit holds TypeScript, typeScript, and the reference its own, and
// mainBinary, main's binary's sha256, when it is one: the integrate job hands it, so a binary that is main's is never
// timed again, and `steward measure` never does. Every path is one a shell reads back as one word:
// typescript_submodule holds it to letters, digits, dots, underscores and dashes.
func performanceArguments(
	commit string,
	typeScript string,
	reference performanceReferenceResolved,
	mainBinary string,
) []string {
	arguments := []string{commit, reference.commit, strconv.Itoa(performanceFills),
		strconv.Itoa(performanceColdRounds), strconv.Itoa(performanceReferenceRounds),
		strconv.Itoa(performanceWarmRounds), typeScript, reference.typeScript}
	if mainBinary != "" {
		arguments = append(arguments, mainBinary)
	}
	return arguments
}

// readPerformance reads what the script printed in output, about commit, its reference named by referenceTag, its gap
// having ended with runError, and returns the measurement, or why it refuses the landing: the box refused, in her
// words; the run ended badly without refusing; it said another commit or left something out; or a run exited badly or
// found something where the gate found nothing.
func readPerformance(
	output []byte,
	commit string,
	referenceTag string,
	runError error,
) (performanceMeasurement, string) {
	measurement := performanceMeasurement{}
	scanner := bufio.NewScanner(bytes.NewReader(output))
	// The timeline's record is one line holding every stamp of the run.
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(terminalColor.ReplaceAllString(scanner.Text(), ""))
		if why, isRefusal := strings.CutPrefix(line, performanceRefusedMarker); isRefusal {
			return performanceMeasurement{}, performanceBox + " refused to measure it: " + strings.TrimSpace(why)
		}
		said, isOurs := strings.CutPrefix(line, performanceMarker)
		if !isOurs {
			continue
		}
		kind, rest, _ := strings.Cut(said, " ")
		switch kind {
		case "tested":
			measurement.commit, measurement.platform, _ = strings.Cut(rest, " on ")
		case "machine":
			cores, cpu, _ := strings.Cut(rest, " ")
			// Ignored: cores that don't read stay 0, which the check below refuses by name.
			measurement.cores, _ = strconv.Atoi(cores)
			measurement.cpu = strings.TrimSpace(cpu)
		case "go":
			measurement.goVersion = strings.TrimSpace(rest)
		case "binary":
			measurement.binary = strings.TrimSpace(rest)
		case "load":
			when, figures, _ := strings.Cut(rest, " ")
			load, loadProblem := loadOf(figures)
			if loadProblem != "" {
				return performanceMeasurement{}, fmt.Sprintf("%s's load %s read %q: %s", performanceBox, when,
					figures, loadProblem)
			}
			if when == "before" {
				measurement.loadBefore = load
			} else {
				measurement.loadAfter = load
			}
		case "cpu":
			// The settle's last sample, `cpu before <idle>`, is said for reading what the box did before the runs, and
			// is never one of the samples across them.
			if first, _, _ := strings.Cut(rest, " "); first == "before" {
				continue
			}
			measurement.cpuSaid = true
			measurement.cpuInterval, measurement.cpuIdle = cpuSamplesOf(rest)
		case "settle":
			unsettled, unsettledProblem := performanceUnsettledOf(rest)
			if unsettledProblem != "" {
				return performanceMeasurement{}, unsettledProblem
			}
			measurement.unsettled = unsettled
		case "build-cache":
			measurement.buildCache = strings.TrimSpace(rest)
		case "phase":
			name, milliseconds, _ := strings.Cut(rest, " ")
			// Ignored: a phase that doesn't read is said as 0s, since the phases are for reading what costs what, and
			// no number of the record comes from them.
			spent, _ := strconv.ParseInt(milliseconds, 10, 64)
			phase := fmt.Sprintf("%s %.1fs", name, float64(spent)/1000)
			if name == "build" && measurement.buildCache != "" {
				phase += " on " + measurement.buildCache
			}
			measurement.phases = append(measurement.phases, phase)
		case "run":
			run, runProblem := performanceRunOf(rest)
			if runProblem != "" {
				return performanceMeasurement{}, runProblem
			}
			measurement.runs = append(measurement.runs, run)
		case "finding":
			fields := strings.SplitN(rest, " ", 4)
			var finding contract.FindingRecord
			if len(fields) != 4 || json.Unmarshal([]byte(fields[3]), &finding) != nil {
				return performanceMeasurement{}, fmt.Sprintf("%s's finding line %q doesn't read as a run and a "+
					"finding record", performanceBox, rest)
			}
			if measurement.findings == nil {
				measurement.findings = map[string][]contract.FindingRecord{}
			}
			key := performanceRunKey(fields[0], fields[1], fields[2])
			measurement.findings[key] = append(measurement.findings[key], finding)
		case "timeline":
			record := contract.TimelineRecord{}
			if decodeError := json.Unmarshal([]byte(rest), &record); decodeError != nil {
				return performanceMeasurement{}, fmt.Sprintf("%s's timeline record didn't read: %v", performanceBox,
					decodeError)
			}
			measurement.timeline = &record
		}
	}
	// A line past the buffer stops the read, and every check below would then name what the unread part said as
	// missing; the read itself is the cause (#1wvvhvz).
	if scanError := scanner.Err(); scanError != nil {
		return performanceMeasurement{}, fmt.Sprintf("%s's measurement output couldn't be read whole: %v",
			performanceBox, scanError)
	}
	switch {
	case runError != nil:
		return performanceMeasurement{}, fmt.Sprintf("%s's measurement ended %s (%s)", performanceBox,
			describeEnd(runError), lastWords(output, describeEnd(runError)))
	case measurement.commit != commit:
		return performanceMeasurement{}, fmt.Sprintf("%s measured %q, not %s (%s)", performanceBox,
			measurement.commit, shortCommit(commit), lastWords(output, describeEnd(runError)))
	case measurement.platform == "" || measurement.cpu == "" || measurement.cores <= 0 ||
		measurement.goVersion == "":
		return performanceMeasurement{}, performanceBox + "'s measurement never said her platform, her cpu and cores " +
			"or her Go"
	case !sha256Pattern.MatchString(measurement.binary):
		return performanceMeasurement{}, fmt.Sprintf("%s's measurement said the binary's digest as %q, not a sha256",
			performanceBox, measurement.binary)
	case measurement.loadBefore == nil || measurement.loadAfter == nil:
		return performanceMeasurement{}, performanceBox + "'s measurement never said her load before and after"
	case measurement.timeline == nil:
		return performanceMeasurement{}, performanceBox + "'s timeline run printed no timeline record"
	}
	for _, run := range measurement.runs {
		// cohere's summary counts the finding records it wrote, so a count of the lines that differs means the
		// stream was cut or read wrong, and what the run checked can't be said.
		if run.findingsPrinted != run.findingsSummarized {
			return performanceMeasurement{}, fmt.Sprintf("%s's %s run at %s, round %s, printed %d findings and its "+
				"summary counts %d", performanceBox, run.mode, performanceTreeNamed(run.tree, referenceTag), run.round,
				run.findingsPrinted, run.findingsSummarized)
		}
		clean := run.exit == 0 && run.findingsPrinted == 0
		// The reference is an older tree, in which today's rules may find something: cohere then exits 1 with what
		// it found printed, which is that tree's honest run. Any other end there, and anything found at the root, where
		// the gate found nothing, refuses.
		if run.tree == performanceReferenceTree {
			clean = clean || (run.exit == 1 && run.findingsPrinted > 0)
		}
		if !clean {
			return performanceMeasurement{}, fmt.Sprintf("%s's %s run at %s, round %s, exited %d with %d findings, "+
				"and a measured run at the root ends 0 with none, as the gate's did%s", performanceBox, run.mode,
				performanceTreeNamed(run.tree, referenceTag), run.round, run.exit, run.findingsPrinted,
				performanceFindingsSaidOf(run, measurement.findings[performanceRunKey(run.mode, run.tree, run.round)]))
		}
	}
	for _, row := range []struct {
		mode, tree string
		rounds     int
	}{
		{"cold", "root", performanceColdRounds},
		{"cold", performanceReferenceTree, performanceReferenceRounds},
		{"warm", "root", performanceWarmRounds},
		{"timeline", "root", 1},
	} {
		timed := timedRuns(measurement.runs, row.mode, row.tree)
		if len(timed) != row.rounds {
			return performanceMeasurement{}, fmt.Sprintf("%s's measurement timed the %s row at %s %d times, not %d",
				performanceBox, row.mode, performanceTreeNamed(row.tree, referenceTag), len(timed), row.rounds)
		}
		// The gate decides what is correct, but a row whose rounds checked different things measures nothing: its
		// median is of runs that did different work.
		for _, run := range timed[min(1, len(timed)):] {
			if run.filesWalked != timed[0].filesWalked || run.findingsPrinted != timed[0].findingsPrinted {
				return performanceMeasurement{}, fmt.Sprintf("%s's %s row at %s checked %d files and %d findings in "+
					"round %s, and %d files and %d findings in round %s, so its rounds measured different things",
					performanceBox, row.mode, performanceTreeNamed(row.tree, referenceTag), timed[0].filesWalked,
					timed[0].findingsPrinted, timed[0].round, run.filesWalked, run.findingsPrinted, run.round)
			}
		}
	}
	return measurement, ""
}

// performanceTreeNamed is a tree of the script's rows as a person reads it: the reference by its tag, referenceTag,
// and any other by its own name.
func performanceTreeNamed(tree string, referenceTag string) string {
	if tree == performanceReferenceTree {
		return referenceTag
	}
	return tree
}

// performanceRunOf reads a run's line after its kind, `<mode> <tree> <round> <wall> <user> <system> <exit> <findings>
// <filesWalked> <summaryFindings>`, or says why it doesn't read.
func performanceRunOf(rest string) (performanceRun, string) {
	fields := strings.Fields(rest)
	numbers := []int64{}
	for _, field := range fields[min(3, len(fields)):] {
		number, parseError := strconv.ParseInt(field, 10, 64)
		if parseError != nil {
			break
		}
		numbers = append(numbers, number)
	}
	if len(fields) != 10 || len(numbers) != 7 {
		return performanceRun{}, fmt.Sprintf("%s's run line %q doesn't read as a row, a round, three times, an exit, "+
			"a count of findings, the files walked and the summary's findings", performanceBox, rest)
	}
	return performanceRun{mode: fields[0], tree: fields[1], round: fields[2], wall: numbers[0], user: numbers[1],
		system: numbers[2], exit: int(numbers[3]), findingsPrinted: int(numbers[4]), filesWalked: int(numbers[5]),
		findingsSummarized: int(numbers[6])}, ""
}

// performanceUnsettledOf reads the settle's give-up after its kind, `gave up after <seconds> s, busy <cores> of
// <cores>`, its busy cores `unread` when its last sample didn't read, or says why it doesn't read. A give-up that
// doesn't read refuses, as a load that doesn't read does, since dropping it would read her as settled.
func performanceUnsettledOf(rest string) (*performanceUnsettled, string) {
	problem := fmt.Sprintf("%s's settle line %q doesn't read as a give-up, its seconds and her busy cores",
		performanceBox, rest)
	fields := strings.Fields(rest)
	if len(fields) != 9 || strings.Join(fields[:3], " ") != "gave up after" || fields[4] != "s," ||
		fields[5] != "busy" || fields[7] != "of" {
		return nil, problem
	}
	seconds, secondsError := strconv.Atoi(fields[3])
	cores, coresError := strconv.Atoi(fields[8])
	if secondsError != nil || seconds < 0 || coresError != nil || cores <= 0 {
		return nil, problem
	}
	unsettled := &performanceUnsettled{Seconds: seconds}
	if fields[6] == "unread" {
		return unsettled, ""
	}
	busy, busyError := strconv.ParseFloat(fields[6], 64)
	if busyError != nil || busy < 0 || busy > float64(cores) {
		return nil, problem
	}
	unsettled.BusyCores = &busy
	return unsettled, ""
}

// loadOf reads a load line's three figures, or says why they don't read.
func loadOf(figures string) ([]float64, string) {
	fields := strings.Fields(figures)
	if len(fields) != 3 {
		return nil, "not three figures"
	}
	load := []float64{}
	for _, field := range fields {
		figure, parseError := strconv.ParseFloat(field, 64)
		if parseError != nil {
			return nil, parseError.Error()
		}
		load = append(load, figure)
	}
	return load, ""
}

// timedRuns is the runs of a row that were timed, the fills left out.
func timedRuns(runs []performanceRun, mode string, tree string) []performanceRun {
	timed := []performanceRun{}
	for _, run := range runs {
		if run.mode == mode && run.tree == tree && run.round != "fill" {
			timed = append(timed, run)
		}
	}
	return timed
}

// rowOf is a row's times, each the median, least and most of its timed runs, and what they checked, which
// readPerformance has held the same in every round.
func rowOf(runs []performanceRun, mode string, tree string) performanceRow {
	timed := timedRuns(runs, mode, tree)
	checked := &performanceChecked{}
	if len(timed) > 0 {
		checked = &performanceChecked{Files: timed[0].filesWalked, Findings: timed[0].findingsPrinted}
	}
	of := func(measure func(run performanceRun) int64) performanceSpread {
		values := []int64{}
		for _, run := range timed {
			values = append(values, measure(run))
		}
		return spreadOf(values)
	}
	return performanceRow{
		Wall:    of(func(run performanceRun) int64 { return run.wall }),
		User:    of(func(run performanceRun) int64 { return run.user }),
		System:  of(func(run performanceRun) int64 { return run.system }),
		Checked: checked,
	}
}

// spreadOf is values' median, the mean of the middle two when there are an even number of them, and their least and
// most, all zero for none.
func spreadOf(values []int64) performanceSpread {
	if len(values) == 0 {
		return performanceSpread{}
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	middle := len(sorted) / 2
	median := sorted[middle]
	if len(sorted)%2 == 0 {
		median = (sorted[middle-1] + sorted[middle]) / 2
	}
	return performanceSpread{Median: median, Minimum: sorted[0], Maximum: sorted[len(sorted)-1]}
}

// performanceFileOf is the record a measurement of commit, whose first parent is parent, makes, its reference the tag
// and the commit it was copied at, measured at measuredAt, its note and the baseline it is read against not yet
// written.
func performanceFileOf(
	measurement performanceMeasurement,
	commit string,
	parent string,
	reference performanceReferenceRecord,
	measuredAt time.Time,
) performanceFile {
	// The record's own copy of the reference, so nothing the caller holds points into it.
	recorded := reference
	areas := map[string]int64{}
	for _, stamp := range measurement.timeline.Stamps {
		_, taken := areas[stamp.Label]
		if stamp.Build == "" && stamp.Round == 0 && !taken && slices.Contains(performanceTimelineStamps, stamp.Label) {
			// Microseconds to milliseconds, to the nearest.
			areas[stamp.Label] = (stamp.WallMicroseconds + 500) / 1000
		}
	}
	return performanceFile{
		Schema:     performanceSchema,
		Commit:     commit,
		Parent:     parent,
		MeasuredAt: measuredAt.UTC().Format(time.RFC3339),
		Measured:   true,
		Machine: performanceMachine{
			Name:        performanceBox,
			Cpu:         measurement.cpu,
			Cores:       measurement.cores,
			LoadBefore:  measurement.loadBefore,
			LoadAfter:   measurement.loadAfter,
			OthersCores: performanceOthersCores(measurement),
			Unsampled:   measurement.cpuSaid && len(measurement.cpuIdle) == 0,
			Unsettled:   measurement.unsettled,
			HeldQuiet:   true,
		},
		Tools: performanceTools{
			Cohere: performanceBuilt(commit, measurement.platform),
			Go:     measurement.goVersion,
			Binary: measurement.binary,
		},
		Reference: &recorded,
		Checks: &performanceChecks{
			Rounds: performanceRounds{
				Cold:      performanceColdRounds,
				Reference: performanceReferenceRounds,
				Warm:      performanceWarmRounds,
			},
			Cold: performanceColdRows{
				Root:      rowOf(measurement.runs, "cold", "root"),
				Reference: rowOf(measurement.runs, "cold", performanceReferenceTree),
			},
			Warm: performanceWarmRows{Root: rowOf(measurement.runs, "warm", "root")},
			Timeline: performanceTimelineRows{Root: performanceTimeline{
				Listing:  areas["host.listing.end"],
				Handover: areas["handover.end"],
				Builds:   areas["builds.end"],
				Run:      areas["run.end"],
			}},
		},
	}
}

// performanceBuilt is how a record's tools say the binary of commit was built, on platform.
func performanceBuilt(commit string, platform string) string {
	return shortCommit(commit) + " " + performanceBuild + ", " + platform + ", on a cache the box kept"
}

// performanceBaseline is the record a measurement is read against, main's last landed record, as
// performanceBaselineSetting read it: found is false when it held none, and unread names why one it held didn't read.
type performanceBaseline struct {
	record performanceFile
	found  bool
	unread string
}

// readPerformanceBaseline reads the baseline setting holds, base64 of a record's JSON as performanceBaselineSetting
// read it, trimmed. A value that isn't base64 or whose bytes aren't a record is unread, never fatal, since a landing's
// numbers stand without a comparison, and the note says why it compares with nothing. JSON that parses is still no
// record unless it names a whole commit and is of performanceSchema: `{}` and `null` parse, and would otherwise read
// as a record of nothing at no commit.
func readPerformanceBaseline(setting string) performanceBaseline {
	if setting == "" {
		return performanceBaseline{}
	}
	contents, decodeError := base64.StdEncoding.DecodeString(setting)
	if decodeError != nil {
		return performanceBaseline{found: true, unread: "not base64: " + decodeError.Error()}
	}
	record := performanceFile{}
	if unmarshalError := json.Unmarshal(contents, &record); unmarshalError != nil {
		return performanceBaseline{found: true, unread: unmarshalError.Error()}
	}
	if !fullCommit.MatchString(record.Commit) {
		return performanceBaseline{found: true, unread: "it names no commit"}
	}
	if record.Schema != performanceSchema {
		return performanceBaseline{found: true, unread: fmt.Sprintf("it is schema %d, not %d, which times its "+
			"reference row at the tag its record names", record.Schema, performanceSchema)}
	}
	return performanceBaseline{record: record, found: true}
}

// baselineBinary is the sha256 of the binary baseline's record measured, which the integrate job hands its script so
// a merge that builds it again times nothing, or empty when the record can't stand for that binary's numbers: one
// that didn't read, measured nothing (a skipped record keeps its own binary, so trusting it would leave that binary
// with no numbers anywhere), was taken on a box that wasn't quiet, or on another box than performanceBox, whose numbers
// are never Shackler's.
func baselineBinary(baseline performanceBaseline) string {
	record := baseline.record
	if baselineAgainst(baseline) == "" || record.Checks == nil || performanceBusy(record.Machine) != "" ||
		record.Machine.Name != performanceBox || !sha256Pattern.MatchString(record.Tools.Binary) {
		return ""
	}
	return record.Tools.Binary
}

// baselineAgainst is the commit of baseline's record, which a record read against it names as against, empty when
// there was no baseline or it didn't read.
func baselineAgainst(baseline performanceBaseline) string {
	if !baseline.found || baseline.unread != "" {
		return ""
	}
	return baseline.record.Commit
}

// performanceNote is the record's one line on how current compares with baseline, main's last landed record: level or
// moved per row, by wall and by user time. With no baseline it says none was handed, and when the baseline didn't read,
// it names why. A baseline in another shape is its line first, since another schema may name its numbers otherwise and
// so read as none. A baseline that measured nothing, a skipped record, has nothing to compare, and one taken on a box
// that wasn't quiet holds her load's numbers as much as cohere's: each is its line. When the baseline was measured on
// another machine or by another build, that is its line, never a comparison. A row whose files or findings checked
// differ from the baseline's same row is its own line, never compared, since a row that checked less would read faster.
// A baseline that records no checked counts, as those written before rows recorded them, is said once, and its times
// compared as they always were.
func performanceNote(current performanceFile, baseline performanceBaseline) string {
	previous := baseline.record
	switch {
	case !baseline.found:
		return "no baseline was handed (" + steward.VariablePreviousBaseline + " and " + performanceBaselineVariable +
			" unset), so nothing is compared"
	case baseline.unread != "":
		return "the baseline record didn't read (" + baseline.unread + "), so nothing is compared"
	case current.Checks == nil:
		return "nothing measured, so nothing is compared"
	}
	against := shortCommit(previous.Commit)
	if previous.Schema != current.Schema ||
		(previous.Checks != nil && previous.Checks.Rounds != current.Checks.Rounds) {
		shape := fmt.Sprintf("schema %d", previous.Schema)
		if previous.Checks != nil {
			shape += fmt.Sprintf(", rounds %d/%d/%d", previous.Checks.Rounds.Cold, previous.Checks.Rounds.Reference,
				previous.Checks.Rounds.Warm)
		}
		return fmt.Sprintf("main's at %s was measured in another shape (%s), so not compared", against, shape)
	}
	if previous.Checks == nil {
		skipped := ""
		if previous.Skipped != "" {
			skipped = " (" + previous.Skipped + ")"
		}
		return fmt.Sprintf("main's record at %s measured nothing%s, so nothing is compared", against, skipped)
	}
	if busy := performanceBusy(previous.Machine); busy != "" {
		return fmt.Sprintf(
			"main's record at %s was measured on a box its record doesn't show as quiet (%s), so nothing is compared",
			against,
			busy,
		)
	}
	if machine, before := machineNamed(current.Machine), machineNamed(previous.Machine); machine != before {
		return fmt.Sprintf("measured on %s, and main's at %s on %s: another machine, so not compared", machine,
			against, before)
	}
	if build, before := buildNamed(current.Tools), buildNamed(previous.Tools); build != before {
		return fmt.Sprintf("built as %s, and main's at %s as %s: another build, so not compared", build, against,
			before)
	}
	// The same binary as main's ran: this landing changed nothing cohere compiles, so every difference is the
	// box's own drift between two measurements of one program, which the note says rather than calling it slower.
	sameBinary := current.Tools.Binary != "" && current.Tools.Binary == previous.Tools.Binary
	compared := spreadCompared
	if sameBinary {
		compared = driftCompared
	}
	// The reference's row is named by the tag current's record names, which every record holding checks names
	// (performanceFileOf), and by the reference's folder in one that names none.
	referenceTag := performanceReferenceTree
	if current.Reference != nil {
		referenceTag = current.Reference.Tag
	}
	rows := []string{}
	uncounted := false
	for _, row := range performanceRows {
		now, before := row.row(current.Checks), row.row(previous.Checks)
		name := row.mode + " " + performanceTreeNamed(row.tree, referenceTag)
		if before.Checked == nil {
			uncounted = true
		} else if now.Checked != nil && *now.Checked != *before.Checked {
			rows = append(rows, fmt.Sprintf("%s checked %d files and %d findings, and main's %d and %d, so not "+
				"compared", name, now.Checked.Files, now.Checked.Findings, before.Checked.Files,
				before.Checked.Findings))
			continue
		}
		rows = append(rows, name+" wall "+compared(now.Wall, before.Wall)+", user "+
			compared(now.User, before.User))
	}
	if uncounted {
		rows = append([]string{"main's record holds no checked counts"}, rows...)
	}
	if sameBinary {
		return "against " + against + ", the same binary (sha256 " + current.Tools.Binary[:12] + "), so no change " +
			"to cohere and any difference is the box's: " + strings.Join(rows, "; ")
	}
	return "against " + against + ": " + strings.Join(rows, "; ")
}

// spreadCompared says how now compares with before: level while their ranges overlap, and moved, up or down by how
// much of before's median, once they don't.
//
// The record is awareness, never a gate on speed (Kirk, Nov 21: "It's ok if we need to add cool shit and slow down
// total time, we are just aware of the change"), so a change reads as a plain fact, slower or faster by so much with
// the ranges apart, and nothing refuses or holds a landing for it.
func spreadCompared(now performanceSpread, before performanceSpread) string {
	figures := fmt.Sprintf("%d ms, was %d", now.Median, before.Median)
	if now.Minimum <= before.Maximum && before.Minimum <= now.Maximum {
		return "level (" + figures + ")"
	}
	direction := "slower"
	if now.Median < before.Median {
		direction = "faster"
	}
	change := now.Median - before.Median
	if change < 0 {
		change = -change
	}
	if before.Median <= 0 {
		return fmt.Sprintf("%s by %d ms, ranges apart (%s)", direction, change, figures)
	}
	return fmt.Sprintf("%s by %d ms, %d%%, ranges apart (%s)", direction, change,
		(change*100+before.Median/2)/before.Median, figures)
}

// driftCompared says how two measurements of one binary compare: level while their ranges overlap, and otherwise
// drifted up or down by so much, which is the box's spread between runs and never cohere's speed.
func driftCompared(now performanceSpread, before performanceSpread) string {
	said := spreadCompared(now, before)
	for _, word := range []string{"slower", "faster"} {
		if rest, found := strings.CutPrefix(said, word+" by "); found {
			direction := "up"
			if word == "faster" {
				direction = "down"
			}
			return "drifted " + direction + " by " + strings.Replace(rest, "ranges apart", "the box's ranges apart", 1)
		}
	}
	return said
}

// machineNamed is a machine as the note names it: her name, her cpu and her cores.
func machineNamed(machine performanceMachine) string {
	return fmt.Sprintf("%s (%s, %d cores)", machine.Name, machine.Cpu, machine.Cores)
}

// buildNamed is a build as the note names it: how the binary was built, the commit it was built at left out, and the
// Go that built it.
func buildNamed(tools performanceTools) string {
	_, how, _ := strings.Cut(tools.Cohere, " ")
	return how + " with " + tools.Go
}

// renderPerformance is the record's bytes: its JSON, indented four spaces and ending in a newline. Not the house
// format, which reads the format block of a rule set steward never installs (#fhsb5ay): the record lives off the
// tree (#6v8r4nn), on the job's log and `steward measure`'s output, and Loom parses it as JSON, so no format check
// reads its bytes.
func renderPerformance(file performanceFile) ([]byte, error) {
	body, marshalError := json.MarshalIndent(file, "", "    ")
	if marshalError != nil {
		return nil, marshalError
	}
	return append(body, '\n'), nil
}

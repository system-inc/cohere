package main

import (
	"bufio"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/command_line/streams"
	"github.com/system-inc/cohere/internal/go_language/contract"
	"github.com/system-inc/cohere/internal/typescript_submodule"
	measuresettings "github.com/system-inc/cohere/steward"
	"github.com/system-inc/steward-go/source/steward"
)

// Every landing measures itself (#6wnsnq2), in Kirk's words "nothing gets committed to main without timing numbers".
// After the gate passes and before the landing is made, cohere-go is run on the Mac the integrate job runs on, Shackler
// or Sun1, and what it measured is a record naming that Mac, the JSON performanceFile, read against the baseline,
// main's last landed record. The record lives beside main, never in its tree (#6v8r4nn, Kirk's ruling): the integrate
// job prints it on its last lines (landingLines), Loom keeps it by main's commit, and Loom hands the next job its
// baseline in performanceBaselineVariable. Until #6v8r4nn it was spliced into the landing's tree as Performance.jsonc.
//
// Rulings that keep it honest (@system_cohere, on #6wnsnq2):
//
//   - Every landing is measured, and a measurement never holds one back (Kirk's ruling, agreed by Loom on #mqnd074,
//     steward-go#24). The integrate job measures on the box it runs on (integrateJobBox), where Loom runs one job at a
//     time; `steward measure` measures on Shackler (performanceBox), and claims her through the gap claim every org
//     uses, so its window and a pair's never overlap. While she is held, it waits, reading her claim every
//     performanceAgain and saying whose claim it waits behind and since when, and refuses once
//     performanceWaitVariable's wait has passed, naming the holder. A measurement that runs and fails says so in the
//     box's words, and the landing lands without a record (landUnmeasured).
//   - What was gated is what lands, byte for byte: the tree that lands is the gated tree, the record outside it.
//   - The comparison is honest: a row is judged by the instructions it took, or, where they disagree, its cycles, and
//     never by its seconds, which the Mac's own state moves with nothing changed in cohere
//     (performance_comparison.go); another machine or another shape of measurement is a line of its own, never a
//     comparison.
//   - The record says that the box was held quiet, and its load before and after. Held is not quiet: a measurement
//     whose settle gave up on the box's busy cores, during whose runs other processes used more than a quarter of its
//     cores, or, with nothing sampled, whose one-minute load before or after passes a quarter of them
//     (performanceBusy), records no numbers, its record saying why it skipped them, and the landing says why and that
//     a later landing measures (#6ex523f).
//   - A test-only landing measures too. Go and TypeScript are measured, TypeScript over a project written for it
//     (performance_typescript.go), and Swift isn't.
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

// performanceOldestVariable holds the oldest record of main's that the baseline's Mac measured in its shape, at the
// same reference in the same rounds, in the baseline's own form, which a landing is also read against so a slow creep
// is said (performanceCrept). Loom sets it only where there is one, and leaves out of it all but what that reads.
const performanceOldestVariable = "COHERE_PERFORMANCE_OLDEST"

// performanceBox is the Mac `steward measure` claims and measures on: Shackler, who holds numbers of record (#rr818c8).
// An integrate job measures on the box it runs on (integrateJobBox), which may be another, so what the two roads share
// is handed the box's name and never reads this one.
const performanceBox = "Shackler"

// performanceWaitVariable is how long `steward measure` waits in line for Shackler while another holds her, as Go
// writes a duration. Unset, it is performanceWaitDefault, as long as a Mac's claim may stand: codebase's pairs claim
// her in slices of at most 15 minutes, so a waiting measurement waits one slice at most, and the bound is the backstop.
const (
	performanceWaitVariable = "COHERE_DEV_PERFORMANCE_WAIT"
	performanceWaitDefault  = 2 * time.Hour
)

// performanceAgain is how long `steward measure` waits, while Shackler is held, before it reads her claim again.
const performanceAgain = time.Minute

// performanceGapBound is the measurement's gap's --within. Its runs take about 30 seconds, and a build on a cold cache
// or a mirror that lags take minutes, so half an hour leaves them room while a run that hangs still gives her back.
const performanceGapBound = "30m"

// performanceScratch is the directory the measurement works in on the box, under the gate's scratch in loom's home.
const performanceScratch = macBoxScratch + "/performance"

// The reference is the fixed tree every landing also times beside the root, so the binary's speed reads apart from the
// tree changing (#0ng5wyx): an annotated tag, which a GitHub ruleset keeps from being moved or deleted, and whose date
// is its version, so a refresh is a new tag that starts a new series, and every record names the tag it was timed at
// (Kirk's ruling on #9kjfv3w). steward/Measure.jsonc names it, its tag and the commit the tag peels to, which the tag
// is resolved against and never trusted for (performanceReferenceIn), and Loom's runner reads the same file at the
// base, so steward and Loom read one reference and a refresh moves both. performanceReferenceTree is its name in the
// script's rows and its directory under the script's scratch, copied once on each box and kept. Where it holds
// TypeScript is read from its own `.gitmodules`, as the merge's is.
const performanceReferenceTree = "reference"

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

// The runs the script makes: performanceFills untimed runs before each row's rounds, which fill the binary's system
// store for a cold row and the project store for the warm one, then the cold rows at the root and at the reference
// timed performanceColdRounds and performanceReferenceRounds times, and the warm row, at the reference,
// performanceWarmRounds times. The warm row's second fill finishes its first: a run that writes the project store's
// records can't vouch for them in the packs it writes beside them (cache.ShardStamps), so the next run reads each one
// from the store and writes the packs again, 11 to 20% more instructions than the runs after it. It can only once the
// records are two seconds old, so the script waits before it (performanceStoreSettleLine). Every row has more than one
// round, since a row of one is a range of one point, which any change moves.
const (
	performanceFills           = 2
	performanceColdRounds      = 3
	performanceReferenceRounds = 2
	performanceWarmRounds      = 3
)

// performanceStoreSettleLine is the script's wait between the warm row's two fills. A run trusts no part of the store
// that was written in the two seconds before it reads it (cache.ShardStamps' racyStampWindow), and a warm run takes
// about one, so with no wait the second fill and the round or two after it each read every record from the store, 12%
// more instructions, and how many rounds did so moved with how fast the Mac was. It is a line of its own so a test
// replaces it and never waits.
const performanceStoreSettleLine = `settleStore() { sleep 2.5; }`

// performanceBuild is how the script builds the binary it times: a release's Go build, without cohere-swift. The
// record's tools say it whole.
const performanceBuild = "CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags='-s -w'"

// performanceSchema is the record's schema (#hed1mkb). Schema 2 spells each key whole, minimum, maximum and system
// where schema 1 wrote min, max and sys (Kirk, Nov 23, #cc5ftw6), and schema 3 names the measurement checks where
// schema 2 named it engine (#9gjmwgs), and schema 4 times the reference at its tag, names its row reference where
// schema 3 named it by the bare commit it timed, and adds the top-level reference, the tag and the commit it peels to
// (#9kjfv3w), so a record of an older schema is another shape of measurement, its note's own line, never compared, and
// a renamed key is never read as a zero. The keys #6v8r4nn added, parent, against, measured and skipped, and the
// machine's unsettled (#x9a988v), raise no schema, since a record without them reads as it did: a record from before
// the settle said its give-up reads as settled, and is judged as it was measured. Adamic's Performance.jsonc still
// writes schema 2. Schema 6 adds each row's instructions and cycles, compared and comparedBy, each compared row's
// percent change and the count that decided it, level and doubted (#rc690m8), and each row's memory and why each row
// not compared isn't (#0v38gvz); it renames nothing, and a schema 4 record is still read as a baseline for its binary
// alone (performanceBaselineOnlySchema). Schema 5 is another record's, steward-go's Baseline. checks.typescript raises
// none either, since a record from before it reads as one that timed no TypeScript (#tsspeed).
const performanceSchema = 6

// performanceSettleBlock waits, before the measurement's runs, for the box's busy cores to settle at or under a
// quarter of its cores (performanceQuietShare, which TestTheMeasurementWaitsForItsOwnBuildToSettle holds it to), for at
// most settleMost seconds, 180 unless set, and says its wait as the phase settle and the last idle share it read as
// the cpu before. Each look is one cpuSample, iostat's report over cpuInterval seconds, so a look is its own pause; a
// sample that doesn't read, from a box whose iostat gives no report, waits settlePause, 5 unless set, before the next,
// so it never spins. It never waits on the one-minute load, on which J-3sh86rd spent 77.4 s here: the script's own 46 s
// build leaves that average near 16, and it decays over about a minute, so it took some 80 s to fall to 4 whatever
// was running, the instrument's lag rather than the box's load. The idle share over two seconds says what runs now. A
// box still busy at the bound is measured all the same, and says `settle gave up after <seconds> s, busy <cores> of
// <cores>`, its last look's busy cores or unread, which marks its record unsettled (performanceBusy): the samples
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

// performanceScript is what the box runs, from the steward that runs it rather than from the tree it measures, so
// no branch can change how it is measured, naming the reference by referenceTag, the tag Measure.jsonc names, which
// its reader holds to one word (measuresettings.MeasureReference). Its arguments are the commit, the commit the tag
// peels to, resolved in Go (performanceReferenceIn), the counts of fills, cold rounds, the reference's rounds and warm
// rounds, where the commit and the reference each hold TypeScript, read and checked in Go (compilerPin), so the
// script reads no path of its own, and, from the integrate job alone, main's binary's sha256 (performanceArguments).
// It works only under
// performanceScratch:
//
//   - It waits for the box's mirror to hold the commit (macBoxMirrorReads).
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
//   - It waits for the box's CPU to settle (performanceSettleBlock), saying when it gave up, says its load before,
//     makes an empty system store for this binary, and runs cohere each time with the kit's clean environment under
//     /usr/bin/time -l: at the root two untimed fills and the cold rounds, at the reference two fills and its rounds,
//     two untimed warm runs there, a wait between them, and the warm rounds, and at the root one timeline run. Each
//     run says what it checked in cohere's own words, its lint record's files walked and its summary's findings, and
//     refuses without them. Then it says the timeline's record, the box's idle share sampled across the runs, and its
//     load after.
//   - It writes the TypeScript project before the box settles, and times it after the timeline run, over stores of its
//     own, saying what stopped it if anything did (performance_typescript.go).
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
# job, as on our Macs and for steward measure over a gap, or with no set named, the modules come from the proxy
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
# The box's load as gap's own quiet lines read it, and the busiest processes beside it.
loadNow() {
  LC_ALL=C sysctl -n vm.loadavg 2>/dev/null </dev/null | tr -d '{}' | awk 'NF == 3 { print $1 " " $2 " " $3 }'
}
# One sample of the whole box's CPU, which the settle waits on and the sampler takes across the runs.
` + performanceCpuSampleLine + `
` + performanceTypeScriptWrite + performanceSettleBlock + `say "load before $(loadNow)"
say "top before $(LC_ALL=C ps -Ao pid,user,pcpu,comm -r 2>/dev/null </dev/null | awk 'NR > 1 && NR <= 6 {
  name = $4; sub(/.*\//, "", name); top = top (top == "" ? "" : "; ") $1 " " $2 " " $3 " " name } END { print top }' |
  cut -b 1-400)"
# The binary's own system store, empty, which the fills fill; the reference's project store goes with it, so the warm
# row reads only what its own fills left there. A COHERE_CACHE_DIRECTORY the environment names would put that store
# somewhere no measurement empties, so no run is handed one.
rm -rf system ` + performanceReferenceTree + `/.cache; mkdir system
clean=(env -u GOFLAGS -u PWD -u GOGC -u GOMEMLIMIT -u COHERE_SCRATCH_BUILDS_WIDTH -u COHERE_SYSTEM_CACHE
  -u COHERE_CACHE_DIRECTORY -u GOARM64 GOPROXY=off GOSUMDB=sum.golang.org GONOSUMDB='*')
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
# counted is how many of $1, instructions retired, cycles elapsed or bytes of peak memory footprint, /usr/bin/time said
# the run took, or - when its
# report says none, as on a machine whose counters it can't read. The report ends run.err, so the last such line is its
# own, whatever cohere said before it.
counted() {
  awk -v named="$1" '$0 ~ "^ +[0-9]+  " named "$" { said = $1 } END { print (said == "" ? "-" : said) }' run.err
}
# run runs cohere once at the tree $2 for the row $1, round $3 ("fill" for an untimed one), with the flags after,
# and says its wall, user and system milliseconds from /usr/bin/time, its exit, how many findings it printed, and what
# cohere's own records say it checked: the lint record's files walked and the summary's findings, and last the
# instructions and the cycles it took. Then it says the memory the run had: the limit it started under and what was
# free, by its types record, what that limit was raised to, by its lint record, and its peak, each - when nothing said
# it. A run that checked less reads faster, so a run with no record of what it checked measures nothing and refuses.
# The TypeScript project is run as a person runs cohere, whose one summary record says all of that, and how many files
# it judged and didn't take from its cache. The files a formatter would change are findings of the rule fix in its
# records and in no count of its summary's, so they are left out of the count here.
# Its input is empty, since bash reads this script from its own: a run that read any would take the script's next lines.
run() {
  runMode=$1; runTree=$2; runRound=$3; shift 3
  where="$base/$runTree"; runNamed=$(named "$runTree")
  if [ "$runTree" = ` + performanceTypeScriptTree + ` ]; then
    given=(COHERE_SYSTEM_CACHE="$base/typescript-system"); asked=(--json --no-fix)
    walkedIn="summary filesInScope"; limitIn="summary limitBytes"; availableIn="summary availableBytes"
    raisedIn="summary raisedToBytes"
  else
    given=(COHERE_SYSTEM_CACHE="$base/system" COHERE_GO_CHILD=1)
    asked=(go-language --contract 4 --root "$where" --no-fix)
    walkedIn="lint filesWalked"; limitIn="types limitBytes"; availableIn="types availableBytes"
    raisedIn="lint memoryLimitRaisedTo"
  fi
  rm -f run.jsonl run.err
  if (cd "$where" && "${clean[@]}" PWD="$where" "${given[@]}" \
    /usr/bin/time -l "$base/cohere" "${asked[@]}" "$@" < /dev/null > "$base/run.jsonl" 2> "$base/run.err"); then
    runCode=0
  else
    runCode=$?
  fi
  times=$(grep -E ' real +[0-9.]+ user +[0-9.]+ sys' run.err | tail -n 1 |
    awk '{ printf "%d %d %d", $1 * 1000 + 0.5, $3 * 1000 + 0.5, $5 * 1000 + 0.5 }' || true)
  [ -n "$times" ] || refuse "the $runMode run at $runNamed printed no times: $(tail -n 1 run.err)"
  findings=$(awk '/"kind":"finding"/ && !/"rule":"fix"/ { found++ } END { print found + 0 }' run.jsonl)
  # Unquoted, for the record's kind and the field in it.
  walked=$(recorded $walkedIn)
  [ -n "$walked" ] ||
    refuse "the $runMode run at $runNamed, round $runRound, printed no ${walkedIn% *} record: $(unrecordedSaid)"
  summarized=$(recorded summary findings)
  [ -n "$summarized" ] ||
    refuse "the $runMode run at $runNamed, round $runRound, printed no summary record: $(unrecordedSaid)"
  # A type error stops a run before its rules, so what it took is no run of the project.
  typeErrors=0; [ "$runTree" != ` + performanceTypeScriptTree + ` ] || typeErrors=$(recorded summary typeErrors)
  [ "${typeErrors:-0}" -eq 0 ] ||
    refuse "the $runMode run at $runNamed, round $runRound, found $typeErrors type errors: $(unrecordedSaid)"
  say "run $runMode $runTree $runRound $times $runCode $findings $walked $summarized \
$(counted "instructions retired") $(counted "cycles elapsed")"
  limit=$(recorded $limitIn); available=$(recorded $availableIn); raised=$(recorded $raisedIn)
  say "memory $runMode $runTree $runRound ${limit:--} ${available:--} ${raised:--} $(counted "peak memory footprint")"
  [ "$runTree" != ` + performanceTypeScriptTree + ` ] ||
    say "judged $runMode $runTree $runRound $(recorded summary checked)"
  # A measured run at the root ends as the gate's did, with nothing found, so a finding there refuses the measurement,
  # and the refusal names what it saw (#4s7cnhq): the run's finding records, at most 20, each whole, the rest counted
  # from the run's own total. The reference's findings at its exit 1 are that older tree's honest run, and the
  # TypeScript project's are planted, so neither is ever said.
  # awk rather than grep and head, which pipefail would end on head's early close.
  if [ "$findings" -gt 0 ] && { [ "$runTree" = root ] || [ "$runCode" -ne 1 ]; }; then
    awk '/"kind":"finding"/ && said < 20 { said++; print }' run.jsonl |
      while IFS= read -r record; do say "finding $runMode $runTree $runRound $record"; done
  fi
}
# settleStore waits until the store the run before it wrote is old enough for the next to trust.
` + performanceStoreSettleLine + `
# rounds runs the row $1 at the tree $2, $3 untimed fills and then $4 timed rounds, with the flags after. The warm row
# waits for its store to settle after its first fill.
rounds() {
  roundsMode=$1; roundsTree=$2; roundsFills=$3; roundsTimed=$4; shift 4
  round=1
  while [ "$round" -le "$roundsFills" ]; do
    run "$roundsMode" "$roundsTree" fill "$@"
    if [ "$roundsMode" = warm ] && [ "$round" = 1 ]; then settleStore; fi
    round=$((round + 1))
  done
  round=1
  while [ "$round" -le "$roundsTimed" ]; do run "$roundsMode" "$roundsTree" "$round" "$@"; round=$((round + 1)); done
  phase "$roundsMode-$(named "$roundsTree")"
}
# The whole box's idle share over the runs, from cpuSample every cpuInterval seconds, 2 unless set, so the record can
# say what other processes used while cohere ran (#s7esk3t): the runs' own CPU is /usr/bin/time's, and the rest of the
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
rounds warm ` + performanceReferenceTree + ` "$fills" "$warmRounds"
rounds timeline root 0 1 --no-cache --timeline
say "timeline $(grep -m 1 '"kind":"timeline"' run.jsonl || true)"
` + performanceTypeScriptRuns() + `: > cpu.stop
wait "$sampler" || true
trap - EXIT
say "cpu every ${cpuInterval:-2} $(awk 'NF >= 6 { printf "%s ", $(NF - 3) }' cpu.samples 2>/dev/null || true)"
say "load after $(loadNow)"
`
}

// performanceSpread is one measure of a row, a time in integer milliseconds or a count of instructions or cycles: the
// median of its rounds, and their least and most.
type performanceSpread struct {
	Median  int64 `json:"median"`
	Minimum int64 `json:"minimum"`
	Maximum int64 `json:"maximum"`
}

// performanceChecked is what a row's rounds checked, each the same: the files cohere walked and the findings it
// printed, and, of the TypeScript project's rows alone, how many of the files it judged afresh, the rest taken from its
// cache. A row that checked less does less, so the note compares only rows that checked the same files, at the root
// found the same, and judged as many (performanceRowUnlike).
type performanceChecked struct {
	Files    int  `json:"files"`
	Findings int  `json:"findings"`
	Judged   *int `json:"judged,omitempty"`
}

// performanceRow is a row's wall, user and system times, the instructions it retired and the cycles it took, what its
// rounds checked, and the memory each round had, in their order. The counts are cohere's own process's as
// /usr/bin/time says them: the go commands it starts are in its times and in neither count. Both are pointers, nil when
// the report said neither, so a row that wasn't counted never reads as one that took none. Checked is a pointer since a
// record written before rows recorded it holds none, which the note says rather than reading it as nothing checked, and
// Memory is empty in one written before rows kept it.
type performanceRow struct {
	Wall         performanceSpread   `json:"wall"`
	User         performanceSpread   `json:"user"`
	System       performanceSpread   `json:"system"`
	Instructions *performanceSpread  `json:"instructions,omitempty"`
	Cycles       *performanceSpread  `json:"cycles,omitempty"`
	Checked      *performanceChecked `json:"checked,omitempty"`
	Memory       []performanceMemory `json:"memory,omitempty"`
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

// performanceWarmRows is the warm row: a run at the reference over the project store the runs before it filled. It is
// timed there and not at the root, whose files change with most landings, so nearly every landing's can be compared.
type performanceWarmRows struct {
	Reference performanceRow `json:"reference"`
}

// performanceTimelineRows is the timeline run's areas, at the root.
type performanceTimelineRows struct {
	Root performanceTimeline `json:"root"`
}

// performanceChecks is cohere-go's measurement, and beside it cohere's over the TypeScript project, nil in a record
// from before it was timed and in one it couldn't be timed for.
type performanceChecks struct {
	Rounds     performanceRounds            `json:"rounds"`
	Cold       performanceColdRows          `json:"cold"`
	Warm       performanceWarmRows          `json:"warm"`
	Timeline   performanceTimelineRows      `json:"timeline"`
	TypeScript *performanceTypeScriptChecks `json:"typescript,omitempty"`
}

// performanceMachine is the box measured on by name, the one the integrate job ran on or `steward measure`'s, its cores
// and its load before and after, and whether it was held quiet, which a measurement taken where nothing else is let
// run, in an integrate job or inside a gap claim, and under performanceBusy's bound is. A record that measured nothing
// says what it knows of the box and leaves the rest out: one that built the baseline's binary names it alone, since the
// script stops before it reads it, and one whose box wasn't quiet says its load, and never that it was held quiet.
type performanceMachine struct {
	Name       string    `json:"name"`
	Cpu        string    `json:"cpu,omitempty"`
	Cores      int       `json:"cores,omitempty"`
	LoadBefore []float64 `json:"loadBefore,omitempty"`
	LoadAfter  []float64 `json:"loadAfter,omitempty"`
	// OthersCores is how many of the box's cores processes beside the measurement used, on average, while its runs ran
	// (performanceOthersCores), nil in a record whose script sampled none, as every record from before it did.
	OthersCores *float64 `json:"othersCores,omitempty"`
	// Unsampled says the script sampled the box and iostat gave no report, so nothing is known of what ran during the
	// measurement: a record from before the samples says neither, and is read as it was measured.
	Unsampled bool `json:"unsampled,omitempty"`
	// Unsettled is the settle's give-up (performanceSettleBlock), nil when the CPU settled before the runs, as in
	// every record from before the settle said so.
	Unsettled *performanceUnsettled `json:"unsettled,omitempty"`
	HeldQuiet bool                  `json:"heldQuiet,omitempty"`
}

// performanceUnsettled is a settle that reached its bound with the box still busy: the seconds it waited, and how many
// of its cores were busy at its last look, nil when that look's sample didn't read.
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
// read; each compared row's percent change against it, the count that decided it and the percent under which it reads
// level, how far the CPU time of each row doubted rose, why each row not compared isn't, and how far each row crept
// since the oldest record, by performanceRows' names;
// the note; and the numbers.
// Checks is a pointer since a record that measured nothing carries none, and leaves the key out, and Reference one
// since a record whose script ran no row, as one of main's binary built again, names none.
type performanceFile struct {
	Schema     int                              `json:"schema"`
	Commit     string                           `json:"commit"`
	Parent     string                           `json:"parent,omitempty"`
	MeasuredAt string                           `json:"measuredAt"`
	Measured   bool                             `json:"measured"`
	Skipped    string                           `json:"skipped,omitempty"`
	Machine    performanceMachine               `json:"machine"`
	Tools      performanceTools                 `json:"tools"`
	Reference  *performanceReferenceRecord      `json:"reference,omitempty"`
	Against    string                           `json:"against,omitempty"`
	Compared   map[string]float64               `json:"compared,omitempty"`
	ComparedBy map[string]performanceDecider    `json:"comparedBy,omitempty"`
	Level      map[string]float64               `json:"level,omitempty"`
	Doubted    map[string]float64               `json:"doubted,omitempty"`
	Uncompared map[string]performanceUncompared `json:"uncompared,omitempty"`
	Since      map[string]performanceSince      `json:"since,omitempty"`
	Note       string                           `json:"note,omitempty"`
	Checks     *performanceChecks               `json:"checks,omitempty"`
}

// performanceRun is one run of cohere the script said: its row's mode and tree, its round, "fill" for an untimed one,
// its times in milliseconds, its exit, how many findings it printed, the files its lint record walked and the findings
// its summary counted, its instructions and cycles, both 0 when its report said neither, the memory it had, and the
// files it judged afresh, nil for a run that says none, as every Go one.
type performanceRun struct {
	mode, tree, round               string
	wall, user, system              int64
	exit, findingsPrinted           int
	filesWalked, findingsSummarized int
	instructions, cycles            int64
	memory                          performanceMemory
	judged                          *int
}

// performanceMeasurement is everything the script said, and box, the name of the box it ran on, which it never says.
type performanceMeasurement struct {
	box                                      string
	commit, platform, cpu, goVersion, binary string
	cores                                    int
	loadBefore, loadAfter                    []float64
	// cpuInterval is the seconds each of cpuIdle's samples spans, and cpuIdle each sample's idle share of all the box's
	// cores, in percent, as iostat says it, across the runs.
	cpuInterval float64
	cpuIdle     []float64
	cpuSaid     bool
	// unsettled is the settle's give-up, nil when the box settled.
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
	// typeScript is the digest of the TypeScript project the script wrote, and typeScriptUntimed why its rows weren't
	// timed whole, empty when they were (performanceTypeScriptUntimed).
	typeScript, typeScriptUntimed string
}

// performanceLastRunIs reports whether the last of runs is the one key names (performanceRunKey), so a line the script
// says about a run is never read as another's.
func performanceLastRunIs(runs []performanceRun, key string) bool {
	last := len(runs) - 1
	return last >= 0 && performanceRunKey(runs[last].mode, runs[last].tree, runs[last].round) == key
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

// performanceRows are the rows a comparison reads, by their mode and tree, which the note names each by
// (performanceTreeNamed), and by name, their key in a record's compared, comparedBy, level and doubted, the change in
// instructions under which each reads level, and the change in cycles past which they can decide it. Loom reads those
// keys as they are spelled here and shows nothing for one it doesn't know, so a test pins them.
var performanceRows = []struct {
	name, mode, tree string
	level, cycles    float64
	row              func(checks *performanceChecks) performanceRow
}{
	{"cold.root", "cold", "root", performanceColdLevelPercent, performanceCyclesPercent,
		func(checks *performanceChecks) performanceRow { return checks.Cold.Root }},
	{"cold.reference", "cold", performanceReferenceTree, performanceColdLevelPercent, performanceCyclesPercent,
		func(checks *performanceChecks) performanceRow { return checks.Cold.Reference }},
	{"warm.reference", "warm", performanceReferenceTree, performanceWarmLevelPercent, performanceCyclesPercent,
		func(checks *performanceChecks) performanceRow { return checks.Warm.Reference }},
	{"typescript.cold", "cold", performanceTypeScriptTree, performanceTypeScriptLevelPercent,
		performanceTypeScriptCyclesPercent, performanceTypeScriptRow(
			func(checks *performanceTypeScriptChecks) performanceRow { return checks.Cold })},
	{"typescript.edit", performanceEditMode, performanceTypeScriptTree, performanceTypeScriptLevelPercent,
		performanceTypeScriptCyclesPercent, performanceTypeScriptRow(
			func(checks *performanceTypeScriptChecks) performanceRow { return checks.Edit })},
	{"typescript.typeEdit", performanceTypeEditMode, performanceTypeScriptTree, performanceTypeScriptLevelPercent,
		performanceTypeScriptCyclesPercent, performanceTypeScriptRow(
			func(checks *performanceTypeScriptChecks) performanceRow { return checks.TypeEdit })},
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

// landMeasurement is the landing's measurement once a road has measured gating, whose first parent is parent, on box:
// the record of what the script said, naming box, its note read against baseline and then against oldest, the oldest
// record that can be (performanceCrept), the sentence said of it, and an exit code, 0 unless the measurement failed,
// said, which the landing then carries no record of. A measurement that records no numbers, since the script said the
// binary it built is the baseline's, mainBinary, or since box wasn't quiet, is a skipped record, its sentence saying
// why.
func landMeasurement(
	box string,
	gating string,
	parent string,
	baseline performanceBaseline,
	oldest performanceBaseline,
	taken performanceTaken,
) (performanceFile, string, int) {
	if taken.unavailable != "" {
		fmt.Fprintf(streams.Errors, "steward: no measurement from %s: %s\n", box, taken.unavailable)
		return performanceFile{}, "", 1
	}
	refused := func(problem string) (performanceFile, string, int) {
		fmt.Fprintf(streams.Errors, "steward: %s's measurement failed: %s\n", box, problem)
		return performanceFile{}, "", 1
	}
	if taken.mainBinary != "" {
		same, platform, problem := sameBinaryAsMain(box, taken.output, gating, taken.mainBinary, taken.runError)
		if problem != "" {
			return refused(problem)
		}
		if same {
			// The script stops once it has said its binary, before it reads the box's machine or its Go, so the record
			// names the box and the build alone.
			record := performanceFile{
				Schema:     performanceSchema,
				Commit:     gating,
				Parent:     parent,
				MeasuredAt: time.Now().UTC().Format(time.RFC3339),
				Skipped: fmt.Sprintf("the same binary as %s's record (sha256 %s)",
					shortCommit(baseline.record.Commit), taken.mainBinary[:min(12, len(taken.mainBinary))]),
				Machine: performanceMachine{Name: box},
				Tools:   performanceTools{Cohere: performanceBuilt(gating, platform), Binary: taken.mainBinary},
				Against: baselineAgainst(baseline),
			}
			said := fmt.Sprintf("Not measured: %s built %s in %s, %s, so not measured.", box, shortCommit(gating),
				time.Since(taken.started).Round(time.Second), record.Skipped)
			fmt.Fprintf(streams.Errors, "steward: %s\n", said)
			return record, said, 0
		}
	}
	measurement, problem := readPerformance(box, taken.output, gating, taken.reference.Tag, taken.runError)
	if problem != "" {
		return refused(problem)
	}
	record := performanceFileOf(measurement, gating, parent, taken.reference, time.Now())
	record.Against = baselineAgainst(baseline)
	if busy := performanceBusy(record.Machine); busy != "" {
		// A loaded box's numbers are its load's as much as cohere's, so the record keeps its machine and its load,
		// which say why, and none of the numbers, and never says it was held quiet.
		record.Measured, record.Checks, record.Machine.HeldQuiet = false, nil, false
		record.Skipped = box + " wasn't quiet, " + busy
		said := fmt.Sprintf("Not measured: %s, so %s's record holds no numbers, and a later landing measures.",
			record.Skipped, shortCommit(gating))
		fmt.Fprintf(streams.Errors, "steward: %s\n", said)
		return record, said, 0
	}
	fmt.Fprintf(streams.Errors, "steward: %s measured %s in %s: %s\n", box, shortCommit(gating),
		time.Since(taken.started).Round(time.Second), strings.Join(measurement.phases, ", "))
	if said := performanceTypeScriptSaid(measurement); said != "" {
		fmt.Fprintf(streams.Errors, "steward: %s %s\n", box, said)
	}
	fmt.Fprintf(streams.Errors, "steward: %s took %s\n", box, performanceRatesSaid(record))
	fmt.Fprintf(streams.Errors, "steward: %s, %s\n", box, performanceMemorySaid(record))
	if grown := performanceMemoryGrown(record, baseline); grown != "" {
		fmt.Fprintf(streams.Errors, "steward: more memory than main's last landing: %s\n", grown)
	}
	record, unusable := performanceCrept(performanceCompared(record, baseline), baseline, oldest)
	if unusable != "" {
		fmt.Fprintf(streams.Errors, "steward: no creep is read against the oldest record: %s\n", unusable)
	}
	return record, fmt.Sprintf("Measured on %s: %s.", box, record.Note), 0
}

// sameBinaryAsMain reads whether the script, run on box and handed mainBinary, said the binary it built at commit is
// main's (performanceSameBinaryMarker), and stopped there, and the platform it said it tested on. A script that said so
// of another commit or another digest, or said so and then ended badly, is why it refuses the landing instead.
func sameBinaryAsMain(
	box string,
	output []byte,
	commit string,
	mainBinary string,
	runError error,
) (bool, string, string) {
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
		return false, "", fmt.Sprintf("%s said the binary is main's, and then ended %s (%s)", box,
			describeEnd(runError), lastWords(output, describeEnd(runError)))
	case tested != commit || binary != mainBinary:
		return false, "", fmt.Sprintf("%s said the binary is main's, having built %q at %q, and main's is %s at %s",
			box, binary, tested, mainBinary, shortCommit(commit))
	}
	return true, strings.TrimSpace(platform), ""
}

// performanceQuietShare is the share of a box's cores other processes may use while the measurement runs, with the box
// still read as quiet, the share its busy cores settle to before it, and, in a record with no samples, the share its
// one-minute load may reach before and after: a quarter. Held means only that the box was claimed for the
// measurement, never that it was quiet: on Nov 26 Shackler measured main's record at a one-minute load of 12.6 and
// J-ge4cc9w's at 8.8 (17 over fifteen minutes), both held, and J-ge4cc9w's cold reference row read 3280 ms against the
// record's 2050.
const performanceQuietShare = 0.25

// performanceBusy is why machine wasn't quiet, empty when it was. A loaded box's numbers are its load's as much as
// cohere's, so no record holds them, never as main's (system_cohere's ruling, #6ex523f). A record whose runs were
// sampled is judged by what other processes used of its cores while the runs ran (OthersCores) alone, over
// performanceQuietShare of its cores: that quiet is what the numbers depend on. The one-minute load lags what runs by
// about a minute, so read before it is mostly the measurement's own build, as it read about 16 on 16 cores after
// J-3sh86rd's 46 s build, and read after it is mostly the measurement's own runs, five cold runs across its cores, so
// judging by it refused nearly every measurement on a box nothing else ran on (#114's J-003q17n: 3.84 before and 8.82
// after on 16 cores, #s7esk3t). A record whose script sampled nothing, as every record from before the samples, is
// read by its load before and after instead, as it was measured, and one whose sampler gave no report is too, saying
// so, so a sampler that can't run never reads as a loaded box (the Go Square's must). A record whose settle gave up
// with its busy cores read is busy whatever its samples say, since others that ease off a little into the runs
// average under the bound across them while the cold rows ran on a busy box (the Go Square's must on #239). One whose
// settle gave up with no sample read is judged by its load before as well, which is read once the settle's wait,
// three minutes at most, has let the build's load decay. It reads a measurement's machine
// before its record keeps any numbers, and a baseline's as its record says it, so a baseline taken on a loaded box, as
// the seed a7867bf3 was at 12.57 on 16 cores, is never compared against nor its binary trusted. A machine whose record
// says no load before, or no cores, or neither samples nor a load after, can't be read as quiet, so that is why: every
// whole record says its load before, which readPerformance refuses a measurement without.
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

// performanceOthersCores is how many of the box's cores processes beside the measurement used on average while its runs
// ran: its busy core-seconds over the samples, each sample's busy share of its cores across its seconds, less the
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
	named, namedError := measuresettings.MeasureReference()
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
	measurement, problem := readPerformance(performanceBox, output, commit, reference.tag, runError)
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
	if said := performanceTypeScriptSaid(measurement); said != "" {
		fmt.Fprintf(streams.Errors, "steward: %s %s\n", performanceBox, said)
	}
	fmt.Fprintf(streams.Errors, "steward: %s took %s\n", performanceBox, performanceRatesSaid(current))
	fmt.Fprintf(streams.Errors, "steward: %s, %s\n", performanceBox, performanceMemorySaid(current))
	if grown := performanceMemoryGrown(current, baseline); grown != "" {
		fmt.Fprintf(streams.Errors, "steward: more memory than main's last landing: %s\n", grown)
	}
	current = performanceCompared(current, baseline)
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

// performanceReferenceIn resolves the tag Measure.jsonc names (measuresettings.MeasureReference),
// `refs/tags/<tag>^{commit}`, in the first of stores that holds it, read through git, and reads where the commit it
// peels to holds TypeScript, from that commit's own `.gitmodules` in repository, which holds every store's objects,
// held to its gitlink as the merge's is (compilerPin). A Measure.jsonc that doesn't read is refused first, in its own
// words. The tag is never trusted: one that peels to any commit but the one Measure.jsonc names, or the one
// performanceReferenceVariable names in its place, is refused, naming both. When no store holds it, the refusal names
// each store and whether it exists, and ends on owed, who owes the tag and whose red it isn't.
func performanceReferenceIn(
	git gitReader,
	repository string,
	stores []performanceStore,
	owed string,
) (performanceReferenceResolved, string) {
	named, namedError := measuresettings.MeasureReference()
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

// readPerformance reads what the script printed in output, run on box about commit, its reference named by
// referenceTag, the script or its gap having ended with runError, and returns the measurement, or why it refuses the
// landing: the box refused, in its words; the run ended badly without refusing; it said another commit or left
// something out; or a run exited badly or found something where the gate found nothing. Each refusal names box.
func readPerformance(
	box string,
	output []byte,
	commit string,
	referenceTag string,
	runError error,
) (performanceMeasurement, string) {
	measurement := performanceMeasurement{box: box}
	scanner := bufio.NewScanner(bytes.NewReader(output))
	// The timeline's record is one line holding every stamp of the run.
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(terminalColor.ReplaceAllString(scanner.Text(), ""))
		if why, isRefusal := strings.CutPrefix(line, performanceRefusedMarker); isRefusal {
			return performanceMeasurement{}, box + " refused to measure it: " + strings.TrimSpace(why)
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
				return performanceMeasurement{}, fmt.Sprintf("%s's load %s read %q: %s", box, when,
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
			unsettled, unsettledProblem := performanceUnsettledOf(box, rest)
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
			run, runProblem := performanceRunOf(box, rest)
			if runProblem != "" {
				return performanceMeasurement{}, runProblem
			}
			measurement.runs = append(measurement.runs, run)
		case "memory":
			key, memory, memoryProblem := performanceMemoryOf(box, rest)
			if memoryProblem != "" {
				return performanceMeasurement{}, memoryProblem
			}
			if !performanceLastRunIs(measurement.runs, key) {
				return performanceMeasurement{}, fmt.Sprintf("%s's memory line %q follows another run's line", box,
					rest)
			}
			measurement.runs[len(measurement.runs)-1].memory = memory
		case "judged":
			fields := strings.Fields(rest)
			if len(fields) != 4 || !performanceLastRunIs(measurement.runs,
				performanceRunKey(fields[0], fields[1], fields[2])) {
				return performanceMeasurement{}, fmt.Sprintf("%s's judged line %q doesn't read as the run before it "+
					"and a count of files", box, rest)
			}
			judged, judgedError := strconv.Atoi(fields[3])
			if judgedError != nil || judged < 0 {
				return performanceMeasurement{}, fmt.Sprintf("%s's judged line %q counts no files", box, rest)
			}
			measurement.runs[len(measurement.runs)-1].judged = &judged
		case "typescript":
			measurement.typeScript = strings.TrimSpace(rest)
		case "typescript-refused":
			measurement.typeScriptUntimed = strings.TrimSpace(rest)
		case "finding":
			fields := strings.SplitN(rest, " ", 4)
			var finding contract.FindingRecord
			if len(fields) != 4 || json.Unmarshal([]byte(fields[3]), &finding) != nil {
				return performanceMeasurement{}, fmt.Sprintf("%s's finding line %q doesn't read as a run and a "+
					"finding record", box, rest)
			}
			if measurement.findings == nil {
				measurement.findings = map[string][]contract.FindingRecord{}
			}
			key := performanceRunKey(fields[0], fields[1], fields[2])
			measurement.findings[key] = append(measurement.findings[key], finding)
		case "timeline":
			record := contract.TimelineRecord{}
			if decodeError := json.Unmarshal([]byte(rest), &record); decodeError != nil {
				return performanceMeasurement{}, fmt.Sprintf("%s's timeline record didn't read: %v", box,
					decodeError)
			}
			measurement.timeline = &record
		}
	}
	// A line past the buffer stops the read, and every check below would then name what the unread part said as
	// missing; the read itself is the cause (#1wvvhvz).
	if scanError := scanner.Err(); scanError != nil {
		return performanceMeasurement{}, fmt.Sprintf("%s's measurement output couldn't be read whole: %v",
			box, scanError)
	}
	switch {
	case runError != nil:
		return performanceMeasurement{}, fmt.Sprintf("%s's measurement ended %s (%s)", box,
			describeEnd(runError), lastWords(output, describeEnd(runError)))
	case measurement.commit != commit:
		return performanceMeasurement{}, fmt.Sprintf("%s measured %q, not %s (%s)", box,
			measurement.commit, shortCommit(commit), lastWords(output, describeEnd(runError)))
	case measurement.platform == "" || measurement.cpu == "" || measurement.cores <= 0 ||
		measurement.goVersion == "":
		return performanceMeasurement{}, box + "'s measurement never said her platform, her cpu and cores " +
			"or her Go"
	case !sha256Pattern.MatchString(measurement.binary):
		return performanceMeasurement{}, fmt.Sprintf("%s's measurement said the binary's digest as %q, not a sha256",
			box, measurement.binary)
	case measurement.loadBefore == nil || measurement.loadAfter == nil:
		return performanceMeasurement{}, box + "'s measurement never said her load before and after"
	case measurement.timeline == nil:
		return performanceMeasurement{}, box + "'s timeline run printed no timeline record"
	}
	if problem := performanceRunsProblem(measurement, referenceTag, false, []performanceRowRounds{
		{"cold", "root", performanceColdRounds},
		{"cold", performanceReferenceTree, performanceReferenceRounds},
		{"warm", performanceReferenceTree, performanceWarmRounds},
		{"timeline", "root", 1},
	}); problem != "" {
		return performanceMeasurement{}, problem
	}
	measurement.typeScriptUntimed = performanceTypeScriptUntimed(measurement, referenceTag)
	return measurement, ""
}

// performanceRowRounds is a row the script runs, by its mode and tree, and how many timed rounds it takes.
type performanceRowRounds struct {
	mode, tree string
	rounds     int
}

// performanceRunsProblem is why measurement's runs, those of the TypeScript project alone or every other, are no
// measurement of rows, empty when they are: a run ended badly or found something where the gate found nothing, or a
// row's rounds are too few or checked different things.
func performanceRunsProblem(
	measurement performanceMeasurement,
	referenceTag string,
	isTypeScript bool,
	rows []performanceRowRounds,
) string {
	box := measurement.box
	for _, run := range measurement.runs {
		if (run.tree == performanceTypeScriptTree) != isTypeScript {
			continue
		}
		// cohere's summary counts the finding records it wrote, so a count of the lines that differs means the
		// stream was cut or read wrong, and what the run checked can't be said.
		if run.findingsPrinted != run.findingsSummarized {
			return fmt.Sprintf("%s's %s run at %s, round %s, printed %d findings and its "+
				"summary counts %d", box, run.mode, performanceTreeNamed(run.tree, referenceTag), run.round,
				run.findingsPrinted, run.findingsSummarized)
		}
		clean := run.exit == 0 && run.findingsPrinted == 0
		// The reference is an older tree, in which today's rules may find something: cohere then exits 1 with what
		// it found printed, which is that tree's honest run. So is the TypeScript project's, whose findings are
		// planted. Any other end there, and anything found at the root, where the gate found nothing, refuses.
		if run.tree != "root" {
			clean = clean || (run.exit == 1 && run.findingsPrinted > 0)
		}
		if !clean {
			return fmt.Sprintf("%s's %s run at %s, round %s, exited %d with %d findings, "+
				"and a measured run at the root ends 0 with none, as the gate's did%s", box, run.mode,
				performanceTreeNamed(run.tree, referenceTag), run.round, run.exit, run.findingsPrinted,
				performanceFindingsSaidOf(run, measurement.findings[performanceRunKey(run.mode, run.tree, run.round)]))
		}
	}
	for _, row := range rows {
		timed := timedRuns(measurement.runs, row.mode, row.tree)
		if len(timed) != row.rounds {
			return fmt.Sprintf("%s's measurement timed the %s row at %s %d times, not %d",
				box, row.mode, performanceTreeNamed(row.tree, referenceTag), len(timed), row.rounds)
		}
		// The gate decides what is correct, but a row whose rounds checked different things measures nothing: its
		// median is of runs that did different work.
		for _, run := range timed[min(1, len(timed)):] {
			if run.filesWalked != timed[0].filesWalked || run.findingsPrinted != timed[0].findingsPrinted {
				return fmt.Sprintf("%s's %s row at %s checked %d files and %d findings in "+
					"round %s, and %d files and %d findings in round %s, so its rounds measured different things",
					box, row.mode, performanceTreeNamed(row.tree, referenceTag), timed[0].filesWalked,
					timed[0].findingsPrinted, timed[0].round, run.filesWalked, run.findingsPrinted, run.round)
			}
			if judged, first := judgedSaid(run), judgedSaid(timed[0]); judged != first {
				return fmt.Sprintf("%s's %s row at %s judged %s files in round %s and %s in round %s, so its rounds "+
					"measured different things", box, row.mode, performanceTreeNamed(row.tree, referenceTag), first,
					timed[0].round, judged, run.round)
			}
			if (run.instructions == 0) != (timed[0].instructions == 0) {
				return fmt.Sprintf("%s's %s row at %s counted %d instructions in round %s "+
					"and %d in round %s, so its rounds weren't all counted", box, row.mode,
					performanceTreeNamed(row.tree, referenceTag), timed[0].instructions, timed[0].round,
					run.instructions, run.round)
			}
		}
	}
	return ""
}

// judgedSaid is how many files run judged afresh as a sentence says it, "no count of" when it said none.
func judgedSaid(run performanceRun) string {
	if run.judged == nil {
		return "no count of"
	}
	return strconv.Itoa(*run.judged)
}

// performanceTreeNamed is a tree of the script's rows as a person reads it: the reference by its tag, referenceTag,
// and any other by its own name.
func performanceTreeNamed(tree string, referenceTag string) string {
	if tree == performanceReferenceTree {
		return referenceTag
	}
	return tree
}

// performanceRunOf reads a run's line after its kind, said on box, `<mode> <tree> <round> <wall> <user> <system>
// <exit> <findings> <filesWalked> <summaryFindings> <instructions> <cycles>`, or says why it doesn't read. The last
// two are `-` when the run's report said neither, and one said without the other is a report cut or read wrong. A
// count of 0 is read as `-`, since no run takes none: it is a machine that prints counters it can't read.
func performanceRunOf(box string, rest string) (performanceRun, string) {
	fields := strings.Fields(rest)
	numbers := []int64{}
	for _, field := range fields[min(3, len(fields)):] {
		if field == "-" && len(numbers) >= 7 {
			numbers = append(numbers, 0)
			continue
		}
		number, parseError := strconv.ParseInt(field, 10, 64)
		if parseError != nil {
			break
		}
		numbers = append(numbers, number)
	}
	if len(fields) != 12 || len(numbers) != 9 {
		return performanceRun{}, fmt.Sprintf("%s's run line %q doesn't read as a row, a round, three times, an exit, "+
			"a count of findings, the files walked, the summary's findings, the instructions and the cycles", box, rest)
	}
	if (numbers[7] == 0) != (numbers[8] == 0) {
		return performanceRun{}, fmt.Sprintf("%s's %s run at %s, round %s, counted %s instructions and %s cycles, and "+
			"its report says both or neither", box, fields[0], fields[1], fields[2], fields[10], fields[11])
	}
	return performanceRun{mode: fields[0], tree: fields[1], round: fields[2], wall: numbers[0], user: numbers[1],
		system: numbers[2], exit: int(numbers[3]), findingsPrinted: int(numbers[4]), filesWalked: int(numbers[5]),
		findingsSummarized: int(numbers[6]), instructions: numbers[7], cycles: numbers[8]}, ""
}

// performanceUnsettledOf reads the settle's give-up after its kind, said on box, `gave up after <seconds> s, busy
// <cores> of <cores>`, its busy cores `unread` when its last sample didn't read, or says why it doesn't read. A give-up
// that doesn't read refuses, as a load that doesn't read does, since dropping it would read the box as settled.
func performanceUnsettledOf(box string, rest string) (*performanceUnsettled, string) {
	problem := fmt.Sprintf("%s's settle line %q doesn't read as a give-up, its seconds and her busy cores",
		box, rest)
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

// rowOf is a row's times and counts, each the median, least and most of its timed runs, and what they checked, which
// readPerformance has held the same in every round, as it has whether they were counted.
func rowOf(runs []performanceRun, mode string, tree string) performanceRow {
	timed := timedRuns(runs, mode, tree)
	checked := &performanceChecked{}
	if len(timed) > 0 {
		checked = &performanceChecked{Files: timed[0].filesWalked, Findings: timed[0].findingsPrinted,
			Judged: timed[0].judged}
	}
	of := func(measure func(run performanceRun) int64) performanceSpread {
		values := []int64{}
		for _, run := range timed {
			values = append(values, measure(run))
		}
		return spreadOf(values)
	}
	row := performanceRow{
		Wall:    of(func(run performanceRun) int64 { return run.wall }),
		User:    of(func(run performanceRun) int64 { return run.user }),
		System:  of(func(run performanceRun) int64 { return run.system }),
		Checked: checked,
	}
	for _, run := range timed {
		row.Memory = append(row.Memory, run.memory)
	}
	if len(timed) > 0 && timed[0].instructions > 0 {
		instructions := of(func(run performanceRun) int64 { return run.instructions })
		cycles := of(func(run performanceRun) int64 { return run.cycles })
		row.Instructions, row.Cycles = &instructions, &cycles
	}
	return row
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

// performanceFileOf is the record a measurement of commit, whose first parent is parent, makes, its machine named by
// the box the measurement ran on, its reference the tag and the commit it was copied at, measured at measuredAt, its
// note and the baseline it is read against not yet written.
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
			Name:        measurement.box,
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
			Warm: performanceWarmRows{Reference: rowOf(measurement.runs, "warm", performanceReferenceTree)},
			Timeline: performanceTimelineRows{Root: performanceTimeline{
				Listing:  areas["host.listing.end"],
				Handover: areas["handover.end"],
				Builds:   areas["builds.end"],
				Run:      areas["run.end"],
			}},
			TypeScript: performanceTypeScriptOf(measurement),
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
// record unless it names a whole commit and is of performanceSchema, or of performanceBaselineOnlySchema, whose binary
// it can still vouch for: `{}` and `null` parse, and would otherwise read as a record of nothing at no commit.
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
	if record.Schema != performanceSchema && record.Schema != performanceBaselineOnlySchema {
		return performanceBaseline{found: true, unread: fmt.Sprintf("it is schema %d, where a baseline is schema %d, "+
			"or %d for its binary alone", record.Schema, performanceSchema, performanceBaselineOnlySchema)}
	}
	return performanceBaseline{record: record, found: true}
}

// baselineBinary is the sha256 of the binary baseline's record measured, which the integrate job running on box hands
// its script so a merge that builds it again times nothing, or empty when the record can't stand for that binary's
// numbers there: one that didn't read, measured nothing (a skipped record keeps its own binary, so trusting it would
// leave that binary with no numbers anywhere), was taken on a box that wasn't quiet, or was taken on another box, whose
// numbers are never this one's.
func baselineBinary(box string, baseline performanceBaseline) string {
	record := baseline.record
	if baselineAgainst(baseline) == "" || record.Checks == nil || performanceBusy(record.Machine) != "" ||
		record.Machine.Name != box || !sha256Pattern.MatchString(record.Tools.Binary) {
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

// machineNamed is a machine as the note names it: its name, its cpu and its cores.
func machineNamed(machine performanceMachine) string {
	return fmt.Sprintf("%s (%s, %d cores)", machine.Name, machine.Cpu, machine.Cores)
}

// buildNamed is a build as the note names it: how the binary was built, the commit it was built at left out, and the
// Go that built it.
func buildNamed(tools performanceTools) string {
	_, how, _ := strings.Cut(tools.Cohere, " ")
	return how + " with " + tools.Go
}

// renderPerformance is the record's bytes: its JSON, indented four spaces and ending in a newline. Not the standard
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

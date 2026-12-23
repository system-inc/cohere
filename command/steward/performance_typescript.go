package main

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/system-inc/cohere/command/steward/internal/typescript_timing_project"
)

// What a landing's TypeScript costs (#tsspeed). TypeScript is what people run all day, and the Go rows say nothing of
// it, so every landing also times cohere over a project a small program writes (typescript_timing_project): cold, after
// an edit nobody importing the file can see, and after one they all can. Nothing is copied to the Mac for it, and the
// project's digest says which bytes were timed.
//
// It costs only itself. A project that isn't written, a type error a new compiler finds in it, or a run that ends badly
// leaves the record without checks.typescript, the landing's log saying why, and the Go rows stand as they were taken.

// performanceTypeScriptTree is the project's name in the script's rows, in the note and as its folder under the
// script's scratch.
const performanceTypeScriptTree = "typescript"

// The project's rows by their mode, as the script says them. An edit row's edit is made to the project's hub, the file
// most of its others import: a comment at its end, or one optional member more on an interface most of them use, which
// is what a person waits on when they change a type.
const (
	performanceEditMode     = "edit"
	performanceTypeEditMode = "type-edit"
)

// The timed rounds of the project's rows. The cold row's come after performanceFills untimed runs. The comment edit's
// come after a run that fills the cache and performanceTypeScriptEditFills untimed edits, since the first edit after a
// run that found nothing changed takes 5% more instructions than the ones after it.
//
// Edits are made in even numbers, the untimed ones too, since each makes its edit and the next takes it back, so the
// hub ends as it was written. Taking an edit back is the same edit the other way and costs the same: the five runs that
// took the type edit back took 82.3 to 82.5 billion instructions and the five that made it 82.4 to 82.5.
const (
	performanceTypeScriptColdRounds = 3
	performanceTypeScriptEditFills  = 2
	performanceTypeScriptEditRounds = 4
)

// The bounds of the project's rows, as performanceColdLevelPercent and performanceColdCyclesPercent are the Go cold
// rows'. They come from three jobs on one house Mac, an M5 no landing runs on, one binary and the same project.
//
// Instructions: ten cold runs in two jobs took 118.2 to 119.6 billion, their medians 0.1% apart. Fifteen comment edits
// in three took 19.8 to 20.0, medians 0.1% apart. Ten type edits in one took 82.3 to 82.5. So 1% is ten times what
// the medians moved, and about what single cold runs did.
//
// Cycles: 42.9 to 43.7 billion cold, 6.1 to 6.3 for the comment and 30.4 to 31.2 for the type edit, 2 to 5% apart. The
// Go warm row's sessions on a busy Mac were much further apart than runs within one, so these are wider than what was
// seen. The first landings on each Mac should tighten them.
const (
	performanceTypeScriptLevelPercent      = 1.0
	performanceTypeScriptCyclesPercent     = 5.0
	performanceTypeScriptEditCyclesPercent = 10.0
)

// performanceTypeScriptDigest is a project's digest as its program prints it.
var performanceTypeScriptDigest = regexp.MustCompile(`^[0-9a-f]{40}$`)

// performanceTypeScriptWrite is performanceScript's part that writes the project, from the landed tree's own program
// with the script's Go, before the box settles, so its compiling and its writing are over before any run is timed. The
// project is written afresh for each landing, and so is its system store, apart from the Go rows'. The hub is kept as
// it was written, and as each edit leaves it, beside the project, never in it. What stops it is kept in
// typeScriptRefused.
//
// The hub's place is steward's own, never one the landed tree's program says, since the script writes there.
const performanceTypeScriptWrite = `typeScriptRefused=""
typeScriptHub="$base/typescript/` + typescript_timing_project.HubPath + `"
writeTypeScript() {
  rm -rf "${base:?}/typescript" "${base:?}/typescript-system" || return 1
  mkdir "$base/typescript-system" || return 1
  typeScriptWritten=$(cd root && GOCACHE="$base/gocache" go run -buildvcs=false \
    ./command/steward/internal/typescript_timing_project/write "$base/typescript" 2>&1) || return 1
  cp "$typeScriptHub" typescript.generated || return 1
  { cat typescript.generated && printf '\n// An edit\n'; } > typescript.edit || return 1
  awk '{ print } /^export interface SuccessInterface</ { print "    readonly note?: string;" }' \
    typescript.generated > typescript.type-edit || return 1
  [ $(($(wc -l < typescript.type-edit) - $(wc -l < typescript.generated))) -eq 1 ] || {
    typeScriptWritten="its hub declares no one SuccessInterface to edit"; return 1; }
}
typeScriptWritten="its folder couldn't be made"
writeTypeScript || typeScriptRefused="the project wasn't written: $(echo "$typeScriptWritten" | tail -n 1)"
phase typescript-project
`

// performanceTypeScriptRuns returns performanceScript's part that times the project, after every Go row, so those run
// as they would without it. It runs in a shell of its own whose refusal ends that shell alone, and says why.
//
// Nothing here is a here-document: the Mac's bash writes one to a file in the folder it stands in, which in the project
// would be an edit of its own.
func performanceTypeScriptRuns() string {
	return `# edits runs the row $1's edits, $2 untimed and then its rounds: the hub as $1 leaves it, and then as it was
# written, in turn.
edits() {
  edit=1
  while [ "$edit" -le $(($2 + ` + strconv.Itoa(performanceTypeScriptEditRounds) + `)) ]; do
    edited=typescript.generated; [ $((edit % 2)) -eq 0 ] || edited="typescript.$1"
    round=fill; [ "$edit" -le "$2" ] || round=$((edit - $2))
    cp "$edited" "$typeScriptHub" || refuse "the $1 edit of round $round wasn't made"
    run "$1" typescript "$round"; edit=$((edit + 1))
  done
  phase "$1-typescript"
}
if [ -n "$typeScriptRefused" ]; then
  say "typescript-refused $typeScriptRefused"
else
  say "typescript $(echo "$typeScriptWritten" | awk '$1 == "digest" { print $2 }')"
  (
    refuse() { say "typescript-refused $*"; exit 1; }
    rounds cold typescript "$fills" ` + strconv.Itoa(performanceTypeScriptColdRounds) + ` --no-cache
    run ` + performanceEditMode + ` typescript fill
    edits ` + performanceEditMode + ` ` + strconv.Itoa(performanceTypeScriptEditFills) + `
    edits ` + performanceTypeEditMode + ` 0
  ) || true
fi
phaseStarted=$(now)
`
}

// performanceTypeScriptRecord is the project a record's rows ran over: its digest.
type performanceTypeScriptRecord struct {
	Digest string `json:"digest"`
}

// performanceTypeScriptRounds is how many timed rounds each of the project's rows took.
type performanceTypeScriptRounds struct {
	Cold     int `json:"cold"`
	Edit     int `json:"edit"`
	TypeEdit int `json:"typeEdit"`
}

// performanceTypeScriptChecks is what cohere took over the generated project: cold, with no cache, and over a cache the
// run before filled, after an edit.
type performanceTypeScriptChecks struct {
	Tree     performanceTypeScriptRecord `json:"tree"`
	Rounds   performanceTypeScriptRounds `json:"rounds"`
	Cold     performanceRow              `json:"cold"`
	Edit     performanceRow              `json:"edit"`
	TypeEdit performanceRow              `json:"typeEdit"`
}

// performanceTypeScriptRow reads a row of a record's TypeScript, a row never timed when the record holds none.
func performanceTypeScriptRow(
	row func(checks *performanceTypeScriptChecks) performanceRow,
) func(checks *performanceChecks) performanceRow {
	return func(checks *performanceChecks) performanceRow {
		if checks.TypeScript == nil {
			return performanceRow{}
		}
		return row(checks.TypeScript)
	}
}

// performanceTypeScriptOf is measurement's TypeScript as a record holds it, nil when it wasn't timed whole.
func performanceTypeScriptOf(measurement performanceMeasurement) *performanceTypeScriptChecks {
	if measurement.typeScriptUntimed != "" {
		return nil
	}
	return &performanceTypeScriptChecks{
		Tree: performanceTypeScriptRecord{Digest: measurement.typeScript},
		Rounds: performanceTypeScriptRounds{Cold: performanceTypeScriptColdRounds,
			Edit: performanceTypeScriptEditRounds, TypeEdit: performanceTypeScriptEditRounds},
		Cold:     rowOf(measurement.runs, "cold", performanceTypeScriptTree),
		Edit:     rowOf(measurement.runs, performanceEditMode, performanceTypeScriptTree),
		TypeEdit: rowOf(measurement.runs, performanceTypeEditMode, performanceTypeScriptTree),
	}
}

// performanceTypeScriptUntimed is why measurement's TypeScript wasn't timed whole, empty when it was: what the script
// refused it for, a digest that doesn't read, a run that ended badly or rounds that did different work.
func performanceTypeScriptUntimed(measurement performanceMeasurement, referenceTag string) string {
	switch {
	case measurement.typeScriptUntimed != "":
		return measurement.typeScriptUntimed
	case !performanceTypeScriptDigest.MatchString(measurement.typeScript):
		return fmt.Sprintf("the script said the project's digest as %q, not 40 hexadecimal digits",
			measurement.typeScript)
	}
	return performanceRunsProblem(measurement, referenceTag, true, []performanceRowRounds{
		{"cold", performanceTypeScriptTree, performanceTypeScriptColdRounds},
		{performanceEditMode, performanceTypeScriptTree, performanceTypeScriptEditRounds},
		{performanceTypeEditMode, performanceTypeScriptTree, performanceTypeScriptEditRounds},
	})
}

// performanceTypeScriptSaid is what the log says of measurement's TypeScript, empty when there is nothing to say: why
// it wasn't timed, or that the project the landed tree wrote is not the one this steward holds, as at a landing that
// changes it. Its numbers are kept under their own digest, so the landing after it has them to be read against.
func performanceTypeScriptSaid(measurement performanceMeasurement) string {
	switch {
	case measurement.typeScriptUntimed != "":
		return "timed no TypeScript: " + measurement.typeScriptUntimed
	case measurement.typeScript != typescript_timing_project.PinnedDigest:
		return fmt.Sprintf("timed the TypeScript project %s, where this steward holds %s, so this landing changes it",
			shortCommit(measurement.typeScript), shortCommit(typescript_timing_project.PinnedDigest))
	}
	return ""
}

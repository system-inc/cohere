package main

import (
	"bufio"
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Why each test package reran (Kirk's ask on #d49qcjg). Go's test cache explains its misses only under `GODEBUG`,
// which reaches every test binary, enters every test's key, breaks internal/go_language's and load's tests, and
// names no input under gocachetest at all; and `go test -exec`, which could keep it off the binaries, turns the test
// cache off whole. So the account reads the cause from what steward can read itself, against a record the last job
// left:
//
//   - its test binary changed: the test package's build ID, or a build ID of a package it is built from, isn't the
//     last job's, so its own code or a package it imports changed, which is a rerun a change should cause;
//   - an input it reads changed while its binary didn't: a path the last job's tests left off the stamp, which the
//     next lookup then misses, or a variable of the tests' environment whose value isn't the last job's, named as a
//     candidate, since the record can't say which package read which;
//   - an input it reads changed while its binary didn't, named: a path its own test log says it opened or stat'd
//     whose object in the laid tree isn't the last job's, so "it reads <path>, which changed" (testReads,
//     readsChanged);
//   - unexplained: its binary is the last job's and nothing named moved, the case that says something not yet known;
//   - a keyed whole tree reader that ran apart: its whole tree key missed, which is the whole of why, since go never
//     replays a run through the wrapper (wholeTreeRerunCause).
//
// Every part of the tests is explained, each from its own go test's logs (testParts): the plain run, each shard of a
// sharded package, and each -race part, the -race run and its shards, against binaries compiled under -race. A
// package's shards are one test binary run once a shard, so one shard that replayed never hides another that ran: the
// driver's command/cohere ran 37 to 40 s in shard 2 of 3 on every job, its other shards replayed, and the plain
// run's reading took the package as replayed, so no line said why (#9pzhgen, #39hqrxk).

// testLogHeader opens every test log, as the testing package writes it.
const testLogHeader = "# test log"

// readsChangedShown is how many changed paths a why-line names before it counts the rest.
const readsChangedShown = 5

// rerunRecordName is the record's file in rerunRecordDirectory.
const rerunRecordName = "steward-test-binaries.json"

// rerunRecord is what one integrate job leaves for the next to explain its reruns against: every test package's
// fingerprint, the paths its tests left off the stamp, and its tests' environment as the account said it.
type rerunRecord struct {
	Binaries    map[string]string `json:"binaries"`
	Moved       []string          `json:"moved"`
	Environment []string          `json:"environment"`
	// Tree is the laid tree's every path and its object (copiedTreeObjects), so the next job can say which path a
	// rerun's test log names changed since, nil in a record from before it.
	Tree map[string]string `json:"tree,omitempty"`
	// Stamp is the scheme the laid tree's times were stamped by (treeStampScheme), empty in a record from before it,
	// which claims nothing about the scheme.
	Stamp string `json:"stamp,omitempty"`
	// RaceBinaries is every race token's package by its fingerprint under -race, which the -race parts' reruns are
	// read against, nil in a record from before it, against which a -race part reads no cause.
	RaceBinaries map[string]string `json:"raceBinaries,omitempty"`
	// OpenedDirectories is each test package's directories of the laid tree its test opened, by its import path
	// (openedDirectories), which the next job's forecast follows a change's listings through (forecastReruns), nil in
	// a record from before it.
	OpenedDirectories map[string][]string `json:"openedDirectories,omitempty"`
}

// rerunRecordDirectory is where the record is kept between jobs: the folder the integrate job keeps everything it keeps
// in (replayDirectory). Empty when there is none, and nothing is kept.
func (job *integrateJobRun) rerunRecordDirectory() string {
	return job.replayDirectory()
}

// testBinaries lists each test package of packages by its fingerprint, and each package by its directory: the sha256
// of its test main's build ID and the build ID of every package that main is built from, in `go list -test -export
// -deps` of them in the gate's
// environment, after the tests, so every compile is a cache hit. A test package's key is its own import path. flags
// are the build's own, `-race` for the -race parts', whose every build ID is another.
func testBinaries(worktree string, packages []string, environment []string, flags ...string) (map[string]string,
	map[string]string, error,
) {
	command := exec.Command("go", slices.Concat([]string{"list", "-e", "-test", "-export", "-deps"}, flags,
		[]string{"-f", `{{.ImportPath}}{{"\t"}}{{.BuildID}}{{"\t"}}{{.Dir}}{{"\t"}}{{join .Deps "|"}}`}, packages)...)
	command.Dir, command.Env = worktree, environment
	var standardError bytes.Buffer
	command.Stderr = &standardError
	output, listError := command.Output()
	if listError != nil {
		return nil, nil, fmt.Errorf("go list -test -export: %w: %s", listError,
			strings.TrimSpace(standardError.String()))
	}
	buildIds, dependencies, directories := map[string]string{}, map[string][]string{}, map[string]string{}
	// Each line on its own, never the whole output trimmed: a package built from nothing ends its line on the tab
	// before an empty list, and trimming the output dropped the last one's.
	for line := range strings.SplitSeq(string(output), "\n") {
		fields := strings.SplitN(line, "\t", 4)
		if len(fields) != 4 {
			continue
		}
		buildIds[fields[0]] = fields[1]
		if !strings.Contains(fields[0], " ") {
			directories[fields[0]] = fields[2]
		}
		// Joined by `|`, never a space: a test variant's import path holds one, as `x [x.test]`.
		dependencies[fields[0]] = strings.FieldsFunc(fields[3], func(character rune) bool { return character == '|' })
	}
	binaries := map[string]string{}
	for importPath, own := range buildIds {
		tested, isTestMain := strings.CutSuffix(importPath, ".test")
		if !isTestMain || strings.Contains(importPath, " ") {
			continue
		}
		hash := sha256.New()
		fmt.Fprintf(hash, "%s %s\n", importPath, own)
		for _, dependency := range slices.Sorted(slices.Values(dependencies[importPath])) {
			fmt.Fprintf(hash, "%s %s\n", dependency, buildIds[dependency])
		}
		binaries[tested] = hex.EncodeToString(hash.Sum(nil))
	}
	return binaries, directories, nil
}

// rerunCause is why ran, a test package that ran rather than replayed, ran this job, against last, the record the last
// job left, nil when none was read, and changed, the laid paths its own test log says it read whose object moved
// since (readsChanged): one line, never a guess.
func rerunCause(ran string, binaries map[string]string, last *rerunRecord, environment []string,
	changed []string,
) string {
	if last == nil {
		return "no record of the last job's test binaries, so no cause is read"
	}
	before, known := last.Binaries[ran]
	if !known {
		return "its test binary is new since the last job"
	}
	if binaries[ran] != before {
		return "its test binary changed: its own code or a package it imports"
	}
	causes := []string{}
	if last.Stamp != "" && last.Stamp != treeStampScheme {
		causes = append(
			causes,
			fmt.Sprintf("the copied tree's stamp changed since the last job, from %q to %q, so the "+
				"times of the paths it reads moved", last.Stamp, treeStampScheme),
		)
	}
	if len(changed) > 0 {
		causes = append(causes, readsSaid(changed))
	}
	if len(last.Moved) > 0 {
		causes = append(causes, fmt.Sprintf("the last job's tests left %d path(s) off the stamp, %s", len(last.Moved),
			strings.Join(last.Moved, ", ")))
	}
	if changed := changedVariables(last.Environment, environment); len(changed) > 0 {
		causes = append(causes, "the tests' environment changed since the last job, "+strings.Join(changed, ", "))
	}
	if len(causes) == 0 {
		return "unexplained: its test binary is the last job's, and no path or variable the record names moved"
	}
	return "its test binary is the last job's, so an input it reads changed: " + strings.Join(causes, "; ")
}

// readsSaid names changed, the laid paths a rerun's own test log says it read whose object moved since the last job,
// the first readsChangedShown of them and a count of the rest.
func readsSaid(changed []string) string {
	shown := changed[:min(len(changed), readsChangedShown)]
	reads := "it reads " + strings.Join(shown, ", ")
	if rest := len(changed) - len(shown); rest > 0 {
		reads += fmt.Sprintf(" and %d more", rest)
	}
	return reads + ", which changed since the last job"
}

// rerunCauseOf is why ranPackage ran in a part of the tests, race set for a -race part and apart set for the whole
// tree readers' own run: for a keyed whole tree reader whose run of that kind ran apart, its own key's miss
// (wholeTreeRerunCause), and for every other package go's cache's miss (rerunCause). A gated reader's package runs in
// Tests too, its gate unset, under go's own key (#unexpl1), so its run there is go's miss, never its key's: on
// J-n3txe9q load's Tests shards said its key had missed.
func (job *integrateJobRun) rerunCauseOf(ranPackage string, race bool, apart bool, binaries map[string]string,
	last *rerunRecord, environment []string, changed []string,
) string {
	_, gated := job.wholeTreeGating.keyed[ranPackage]
	if missed, ranApart := job.wholeTreeRanApart[ranPackage+raceSaid(race)]; ranApart && (apart || race || !gated) {
		return wholeTreeRerunCause(missed, changed)
	}
	return rerunCause(ranPackage, binaries, last, environment, changed)
}

// wholeTreeRerunCause is why a keyed whole tree reader that ran apart ran: apart, its key's miss as the line saying it
// runs apart puts it, and changed, the paths its own test log says it read that moved since the last job, named after
// it when there are any. go's cache is no part of it: go saves no result of a run through the wrapper
// (wholeTreeTestLogName), so a reader its key finds due always runs. Read as go's miss, a reader whose binary was the
// last job's and whose walk read nothing that moved said unexplained, as seven did on J-wtaf7fz, whose change touched
// only `.github`, which their walks skip and every key's names part holds.
func wholeTreeRerunCause(apart string, changed []string) string {
	cause := "its whole tree key missed, and go never replays a whole tree reader's run: " + apart
	if len(changed) > 0 {
		cause += "; " + readsSaid(changed)
	}
	return cause
}

// changedVariables names each variable whose line, as the account said the tests' environment, differs between
// before and after, or is in one and not the other, in order.
func changedVariables(before []string, after []string) []string {
	said := func(lines []string) map[string]string {
		values := map[string]string{}
		for _, line := range lines {
			name, value, _ := strings.Cut(line, " ")
			values[name] = value
		}
		return values
	}
	was, now := said(before), said(after)
	names := maps.Clone(was)
	maps.Copy(names, now)
	changed := []string{}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		_, wasSaid := was[name]
		_, nowSaid := now[name]
		if was[name] != now[name] || wasSaid != nowSaid {
			changed = append(changed, name)
		}
	}
	return changed
}

// workDirectoryPrefix opens what go test -work says before it builds, under -json a build-output event: the work
// directory it keeps, `WORK=<path>`, which the tests' script moves into testWork under its own name.
const workDirectoryPrefix = "WORK="

// testPart is one go test of the tests' script, as its output says it: which part it is, as a why-line names it, empty
// for the plain run, `shard 2 of 3` for a shard, `-race` for the -race run and `-race shard 2 of 3` for its shards; the
// step of the box whose job printed it, as the step line after the job's output names it, `tests`, `sharded:<package>`,
// `whole-tree`, `race`, `race-sharded:<package>`, `race-runs` or `whole-tree-race`, empty when no step line followed
// it; the work directory that go test named, by its name in testWork, empty when it named none; and the lines it
// printed.
type testPart struct {
	name   string
	step   string
	work   string
	stream []byte
}

// testParts reads output, the tests' script's, into its go tests in the order it printed them. The script prints each
// job's output whole, then its step line, a shard's after its marker and the -race parts after boxRaceMarker, and each
// go test opens its own lines with the work directory it names, so a part runs from a marker, a step line or its work
// directory's line to the next of them, and the step line names the step of every part since the last. A job of
// several go tests, the -race runs narrowed to their tests, is a part for each. Output read only in part, a line past
// the reader's buffer, returns the parts before it and why.
func testParts(output []byte) ([]testPart, error) {
	section := ""
	parts := []testPart{{}}
	// stepped is the first part no step line has named yet.
	stepped := 0
	scanner := bufio.NewScanner(bytes.NewReader(output))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		line := scanner.Text()
		if line == boxRaceMarker {
			section = "-race"
			parts = append(parts, testPart{name: section})
			stepped = len(parts) - 1
			continue
		}
		if step, isStep := strings.CutPrefix(line, boxStepMarker); isStep {
			if fields := strings.Fields(step); len(fields) > 0 {
				for index := stepped; index < len(parts); index++ {
					parts[index].step = fields[0]
				}
			}
			parts = append(parts, testPart{name: section})
			stepped = len(parts) - 1
			continue
		}
		if shard, isShard := strings.CutPrefix(line, boxShardMarker); isShard {
			name := section
			if fields := strings.Fields(shard); len(fields) >= 3 && fields[1] == "of" {
				name = strings.TrimSpace(section + " shard " + fields[0] + " of " + fields[2])
			}
			parts = append(parts, testPart{name: name})
			continue
		}
		var event struct{ Action, Output string }
		if strings.HasPrefix(line, "{") && json.Unmarshal([]byte(line), &event) == nil &&
			event.Action == "build-output" {
			if path, isWork := strings.CutPrefix(strings.TrimSpace(event.Output), workDirectoryPrefix); isWork {
				if parts[len(parts)-1].work != "" {
					parts = append(parts, testPart{name: parts[len(parts)-1].name})
				}
				parts[len(parts)-1].work = filepath.Base(path)
				continue
			}
		}
		parts[len(parts)-1].stream = append(append(parts[len(parts)-1].stream, line...), '\n')
	}
	return parts, scanner.Err()
}

// racePackages is each race token's package, its run cut off (racePatterns), each once, in order.
func racePackages(races []string) []string {
	packages := []string{}
	for _, token := range races {
		if directory, _, _ := strings.Cut(token, raceRunSeparator); !slices.Contains(packages, directory) {
			packages = append(packages, directory)
		}
	}
	return packages
}

// plainLogs is every package's test log from the plain run's parts of output, the run before boxRaceMarker, each
// package's lines from all of its parts joined in the order they ran, read from reads by each part's work directory:
// the shape proveWholeTree holds a whole tree reader's reads to, as testReads gave it before it kept each part apart
// (#39hqrxk). The -race parts are left out, since a reader's plain run is proven by the plain key; raceLogs reads them.
// Output read only in part is no log of every part, so it returns none and why.
func plainLogs(output []byte, reads map[string]map[string][]string) (map[string][]string, error) {
	return logsOfParts(output, reads, false)
}

// raceLogs is plainLogs for the -race parts, the run after boxRaceMarker: a keyed reader's -race run is proven by
// these (proveWholeTreeRaces).
func raceLogs(output []byte, reads map[string]map[string][]string) (map[string][]string, error) {
	return logsOfParts(output, reads, true)
}

// logsOfParts is every package's test log from the parts of output that are -race parts when race is set and plain
// ones otherwise.
func logsOfParts(output []byte, reads map[string]map[string][]string, race bool) (map[string][]string, error) {
	parts, partsError := testParts(output)
	if partsError != nil {
		return nil, fmt.Errorf("the tests' output was read only in part: %w", partsError)
	}
	logs := map[string][]string{}
	for _, part := range parts {
		if strings.HasPrefix(part.name, "-race") != race {
			continue
		}
		for importPath, log := range reads[part.work] {
			logs[importPath] = append(logs[importPath], log...)
		}
	}
	return logs, nil
}

// testLogsMissing is why a part's go test has no logs in reads, testReads of the tests' work folder, to read, empty
// when its work directory is there: the folder wasn't read, the go test named no work directory, or the one it named
// was never moved into the folder.
func testLogsMissing(reads map[string]map[string][]string, work string, folder string) string {
	switch {
	case reads == nil:
		return "the tests' work folder at " + folder + " wasn't read"
	case work == "":
		return "its go test named no work directory"
	case reads[work] == nil:
		return "its work directory " + work + " isn't in " + folder
	}
	return ""
}

// sayWhy says, for each test package that ran rather than replayed in each part of the tests (testParts), why it ran
// (rerunCauseOf), against the record the last job left in rerunRecordDirectory, then leaves this job's record there for
// the next. A part's reruns are read from its own go test's logs in reads, by its work directory. Every part but the
// plain run is named after the package, and one whose log isn't there says so before its cause; the plain run's lines
// are the package and its cause alone, and it says once that its logs aren't there. Nothing it can't read stops the
// job: the account says what it couldn't read, and the tests' verdict is the tests'.
func (job *integrateJobRun) sayWhy(output []byte, packages []string, races []string, moved []string,
	environment []string, listing []string, reads map[string]map[string][]string,
) {
	directory := job.rerunRecordDirectory()
	if directory == "" {
		job.say("why tests not read: no kept cache and no runner's shared Go cache to keep the record in")
		return
	}
	started := time.Now()
	binaries, directories, listError := testBinaries(job.tree, packages, listing)
	if listError != nil {
		job.say("why tests not read: %v", listError)
		return
	}
	// Nil with no race token, or when the listing fails, which is said, and the -race parts then name no cause.
	var raceBinaries map[string]string
	if len(races) > 0 {
		listed, _, raceError := testBinaries(job.tree, racePackages(races), listing, "-race")
		if raceError != nil {
			job.say("why tests -race not read: %v", raceError)
		} else {
			raceBinaries = listed
		}
	}
	place := filepath.Join(directory, rerunRecordName)
	var last *rerunRecord
	contents, readError := os.ReadFile(place)
	switch {
	case readError == nil:
		last = &rerunRecord{}
		if json.Unmarshal(contents, last) != nil {
			job.say("why tests the last job's record at %s doesn't read, so no cause is read", place)
			last = nil
		}
	case !errors.Is(readError, fs.ErrNotExist):
		job.say("why tests the last job's record at %s is unread: %v", place, readError)
	}
	tree, treeError := copiedTreeObjects(job.repository, job.merge)
	if treeError != nil {
		job.say("why tests the laid tree's objects are unread, so no read is named: %v", treeError)
	}
	logs := 0
	for _, held := range reads {
		logs += len(held)
	}
	job.say("why tests %d test binaries read, %d test logs, against the record at %s (%s)",
		len(binaries)+len(raceBinaries), logs, place, integrateJobSeconds(time.Since(started)))
	// The -race parts read against the last job's -race binaries, and a record from before it held them reads as none.
	var raceLast *rerunRecord
	if last != nil && last.RaceBinaries != nil {
		raceLast = &rerunRecord{Binaries: last.RaceBinaries, Moved: last.Moved, Environment: last.Environment,
			Tree: last.Tree, Stamp: last.Stamp}
	}
	parts, partsError := testParts(output)
	if partsError != nil {
		job.say("why tests the tests' output is unread past a line, so no part after it names a cause: %v", partsError)
	}
	for partIndex, part := range parts {
		counts := packagesCached(part.stream)
		if counts.unread != nil {
			job.say("why tests %s unread: %v", cmp.Or(part.name, "the plain run"), counts.unread)
			continue
		}
		ran := counts.ran
		if len(ran) == 0 {
			continue
		}
		partBinaries, partLast := binaries, last
		if strings.HasPrefix(part.name, "-race") {
			// The -race listing's failure was said above, and with no -race binary read no cause is.
			if raceBinaries == nil {
				continue
			}
			partBinaries, partLast = raceBinaries, raceLast
		}
		missing := testLogsMissing(reads, part.work, job.testWork())
		if part.name == "" && missing != "" {
			job.say("why tests the plain run's test logs weren't found, so no read of its reruns is named: %s", missing)
		}
		for _, line := range ran {
			ranPackage, _, _ := strings.Cut(line, " ")
			log, logged := reads[part.work][ranPackage]
			changed := readsNamed(log, directories[ranPackage], job.tree, partLast, tree)
			cause := job.rerunCauseOf(ranPackage, strings.HasPrefix(part.name, "-race"), part.step == wholeTreeJobStep,
				partBinaries, partLast, environment, changed)
			if job.rerunCauses == nil {
				job.rerunCauses = map[string]string{}
			}
			if part.name == "" {
				job.rerunCauses[testRunKey(ranPackage, partIndex)] = cause
				job.say("why tests %s: %s", ranPackage, cause)
				continue
			}
			unfound := missing
			if unfound == "" && !logged {
				unfound = "its work directory " + part.work + " holds none of it"
			}
			if unfound != "" {
				cause = "its test log wasn't found, so no read is named (" + unfound + "); " + cause
			}
			job.rerunCauses[testRunKey(ranPackage, partIndex)] = cause
			job.say("why tests %s %s: %s", ranPackage, part.name, cause)
		}
	}
	encoded, encodeError := json.Marshal(rerunRecord{Binaries: binaries, Moved: moved, Environment: environment,
		Tree: tree, Stamp: treeStampScheme, RaceBinaries: raceBinaries,
		OpenedDirectories: openedDirectories(reads, directories, job.tree, tree, last, packages)})
	if encodeError == nil {
		encodeError = os.MkdirAll(directory, 0o755)
	}
	if encodeError == nil {
		encodeError = writeFileByRename(place, encoded)
	}
	if encodeError != nil {
		job.say("why tests this job's record wasn't kept at %s: %v", place, encodeError)
	}
}

// writeFileByRename writes contents to place through a temporary file beside it, renamed over it, so a job reading the
// record never reads half of one.
func writeFileByRename(place string, contents []byte) error {
	temporary, createError := os.CreateTemp(filepath.Dir(place), filepath.Base(place)+".partial-*")
	if createError != nil {
		return createError
	}
	_, writeError := temporary.Write(contents)
	closeError := temporary.Close()
	if joined := errors.Join(writeError, closeError); joined != nil {
		// Ignored: the write's own error is the one returned, and a partial file left is one the next write replaces.
		_ = os.Remove(temporary.Name())
		return joined
	}
	return os.Rename(temporary.Name(), place)
}

// testReads reads every test log the go tests left in work, by the work directory each go test kept there (testParts
// names a part's), each package's by its import path: each b-folder holding testlog.txt, go's log of the test that ran
// there, or wholeTreeTestLogName, the log a whole tree reader's wrapper had its test write instead, and whose
// importcfg.link names its main `<import path>.test`. Each log is its lines as the test wrote them, `open
// <path>`, `stat <path>`, `chdir <path>` and `getenv <name>`, after its `# test log` header, so a reader starts each
// log from the package's directory again. Every work directory there is in it, one whose tests all replayed holding
// no log, since a package whose test replayed was never linked or run. A work folder that isn't there reads as none.
func testReads(work string) (map[string]map[string][]string, error) {
	entries, readError := os.ReadDir(work)
	if readError != nil && !errors.Is(readError, fs.ErrNotExist) {
		return nil, readError
	}
	reads := map[string]map[string][]string{}
	for _, entry := range entries {
		if entry.IsDir() {
			reads[entry.Name()] = map[string][]string{}
		}
	}
	logs := []string{}
	for _, name := range []string{"testlog.txt", wholeTreeTestLogName} {
		named, globError := filepath.Glob(filepath.Join(work, "*", "b*", name))
		if globError != nil {
			return nil, globError
		}
		logs = append(logs, named...)
	}
	for _, log := range logs {
		configuration, configurationError := os.ReadFile(filepath.Join(filepath.Dir(log), "importcfg.link"))
		if configurationError != nil {
			return nil, configurationError
		}
		tested := ""
		for line := range strings.SplitSeq(string(configuration), "\n") {
			name, _, found := strings.Cut(strings.TrimPrefix(line, "packagefile "), "=")
			if !found || !strings.HasPrefix(line, "packagefile ") {
				continue
			}
			if path, isMain := strings.CutSuffix(name, ".test"); isMain {
				tested = path
				break
			}
		}
		if tested == "" {
			continue
		}
		contents, logError := os.ReadFile(log)
		if logError != nil {
			return nil, logError
		}
		directory := filepath.Base(filepath.Dir(filepath.Dir(log)))
		// A link to a directory is no directory to ReadDir, and the glob follows it all the same.
		if reads[directory] == nil {
			reads[directory] = map[string][]string{}
		}
		reads[directory][tested] = append(reads[directory][tested], testLogHeader)
		for line := range strings.SplitSeq(string(contents), "\n") {
			if line != "" && !strings.HasPrefix(line, "#") {
				reads[directory][tested] = append(reads[directory][tested], line)
			}
		}
	}
	return reads, nil
}

// copiedTreeObjects is every path of merge's tree, its submodules' gitlinks among them, and each one's mode, type and
// object, `100644 blob <id>`, `040000 tree <id>` or `160000 commit <id>`, read in one ls-tree, so the next job compares
// what a test read by its object, as the tree stamp times each file by its object (stampTreeTimes).
func copiedTreeObjects(repository string, merge string) (map[string]string, error) {
	listing, listError := gitOutput(repository, "ls-tree", "-r", "-t", "-z", merge)
	if listError != nil {
		return nil, listError
	}
	objects := map[string]string{}
	for entry := range strings.SplitSeq(listing, "\x00") {
		header, path, found := strings.Cut(entry, "\t")
		fields := strings.Fields(header)
		if !found || len(fields) != 3 {
			continue
		}
		objects[path] = header
	}
	return objects, nil
}

// readsNamed is what rerunCause names a rerun reread: readsChanged of its log, once the last job's record holds the
// laid tree and this job read its own; nil when either is missing, so a record from before the tree, or a tree that
// couldn't be read, names nothing rather than every path the log holds as changed (the Go Square's must).
func readsNamed(log []string, directory string, root string, last *rerunRecord, now map[string]string) []string {
	if last == nil || last.Tree == nil || now == nil {
		return nil
	}
	return readsChanged(log, directory, root, last.Tree, now)
}

// isDirectoryObject reports whether a laid tree's object is a directory on disk: a tree, or a submodule's gitlink,
// which the lay checks out as one.
func isDirectoryObject(object string) bool {
	fields := strings.Fields(object)
	return len(fields) == 3 && (fields[1] == "tree" || fields[1] == "commit")
}

// readsChanged is each laid path a test log says its test read whose key moved since the last job, in the order it read
// them, each once, as go test's key reads it (computeTestInputsID): a file it opened or stat'd by its mode and blob,
// since the stamp times it by its blob; a directory it stat'd by the names and kinds in it, since the stamp times it by
// them (directoryTimes, #166), and its size on APFS follows their count; and a directory it opened by each entry's
// stat, its entries' names, its files' modes and blobs and each subdirectory's names. A path is named as treeReads
// names it, and one outside the tree isn't named.
func readsChanged(log []string, directory string, root string, last map[string]string, now map[string]string) []string {
	before, after := directoryEntries(last), directoryEntries(now)
	changed, said := []string{}, map[string]bool{}
	for _, read := range treeReads(log, directory, root) {
		if said[read.path] {
			continue
		}
		moved := last[read.path] != now[read.path]
		// The root is no entry of the tree's objects, and a directory all the same.
		if read.path == "." || isDirectoryObject(last[read.path]) || isDirectoryObject(now[read.path]) {
			moved = entryStampInput(before[read.path]) != entryStampInput(after[read.path])
			if read.kind == "open" {
				moved = !maps.Equal(entryKeys(before, before[read.path]), entryKeys(after, after[read.path]))
			}
		}
		if moved {
			said[read.path] = true
			changed = append(changed, read.path)
		}
	}
	return changed
}

// treeRead is one path a test log says its test opened or stat'd: kind is `open` or `stat`, and path is named from the
// laid tree's root, `.` for the root itself.
type treeRead struct {
	kind string
	path string
}

// treeReads is each open and stat a test log holds whose path is in the laid tree at root, in the order the log holds
// them. A path is the log's own, read from directory, the package's, and each chdir after it, every log starting from
// that directory again; a path outside the tree, the module cache's or the system's, is left out.
func treeReads(log []string, directory string, root string) []treeRead {
	roots := []string{filepath.Clean(root)}
	if resolved, resolveError := filepath.EvalSymlinks(root); resolveError == nil && resolved != roots[0] {
		roots = append(roots, resolved)
	}
	within := func(path string) (string, bool) {
		for _, candidate := range roots {
			if relative, relativeError := filepath.Rel(candidate, path); relativeError == nil &&
				relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
				return filepath.ToSlash(relative), true
			}
		}
		return "", false
	}
	working := directory
	reads := []treeRead{}
	for _, line := range log {
		if line == testLogHeader {
			working = directory
			continue
		}
		kind, path, found := strings.Cut(line, " ")
		if !found || (kind != "open" && kind != "stat" && kind != "chdir") {
			continue
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(working, path)
		}
		path = filepath.Clean(path)
		if kind == "chdir" {
			working = path
			continue
		}
		if relative, inTree := within(path); inTree {
			reads = append(reads, treeRead{kind: kind, path: relative})
		}
	}
	return reads
}

// openedDirectories is, for each test package with a test log in reads, every part's log of it read together, the
// laid tree's directories its test opened (treeReads), each once and sorted, the root as `.`, read against tree, this
// job's laid tree, which says which paths are directories; a package whose log opened none holds an empty list, so it
// reads as recorded. directories names each package's directory, as testBinaries read it, and a log of a package with
// none there is passed over, since its paths can't be placed. Each of packages with no log read, since go replayed it,
// holds the last record's entry unchanged, and one with none there holds nothing. Nil when tree is, since nothing then
// says which path is a directory. The forecast reads these against the next change (forecastReruns): go test keys a
// directory a test opened by its listing and its entries' stats, so a change to them reruns the test whatever its
// imports say.
func openedDirectories(reads map[string]map[string][]string, directories map[string]string, root string,
	tree map[string]string, last *rerunRecord, packages []string,
) map[string][]string {
	if tree == nil {
		return nil
	}
	opened := map[string]map[string]bool{}
	for _, logs := range reads {
		for importPath, log := range logs {
			directory, placed := directories[importPath]
			if !placed || directory == "" {
				continue
			}
			if opened[importPath] == nil {
				opened[importPath] = map[string]bool{}
			}
			for _, read := range treeReads(log, directory, root) {
				if read.kind == "open" && (read.path == "." || isDirectoryObject(tree[read.path])) {
					opened[importPath][read.path] = true
				}
			}
		}
	}
	recorded := map[string][]string{}
	for importPath, held := range opened {
		recorded[importPath] = slices.Sorted(maps.Keys(held))
	}
	if last == nil {
		return recorded
	}
	for _, importPath := range packages {
		if _, read := recorded[importPath]; read {
			continue
		}
		if carried, held := last.OpenedDirectories[importPath]; held {
			recorded[importPath] = carried
		}
	}
	return recorded
}

// directoryEntries is each directory of a laid tree's objects, the root as `.`, by the entries it holds, each by its
// whole path and its object.
func directoryEntries(objects map[string]string) map[string]map[string]string {
	entries := map[string]map[string]string{}
	for path, object := range objects {
		parent := filepath.ToSlash(filepath.Dir(path))
		if entries[parent] == nil {
			entries[parent] = map[string]string{}
		}
		entries[parent][path] = object
	}
	return entries
}

// entryStampInput is what a directory's stamped time follows of entries, the directory's, each by its whole path and
// its object: their names and kinds (directoryStampInput).
func entryStampInput(entries map[string]string) string {
	held := []directoryEntry{}
	for path, object := range entries {
		// An object reads `<mode> <type> <id>`, and its mode says its kind.
		mode, _, _ := strings.Cut(object, " ")
		held = append(held, directoryEntry{name: filepath.Base(path), kind: entryKind(mode)})
	}
	return directoryStampInput(held)
}

// entryKeys is what go test's key reads of a directory it opened, entry by entry: a file's mode and blob, which its
// stamped stat follows, and a subdirectory's or a submodule's names and kinds, which its stamped time follows.
func entryKeys(directories map[string]map[string]string, entries map[string]string) map[string]string {
	keys := map[string]string{}
	for path, object := range entries {
		if isDirectoryObject(object) {
			keys[filepath.Base(path)] = "directory holding " + entryStampInput(directories[path])
			continue
		}
		keys[filepath.Base(path)] = object
	}
	return keys
}

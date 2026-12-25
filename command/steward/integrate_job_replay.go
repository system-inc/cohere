package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/internal/documentation_data/capture"
	"github.com/system-inc/cohere/internal/last_used"
	"github.com/system-inc/cohere/internal/typescript_submodule"
)

// The integrate job's replay store (#etpnnw1): a check whose inputs are a passed run's needn't run again, so an
// integrate job that keeps a directory (replayDirectory) records each pass under the key its inputs read as,
// and a later job whose key matches replays it. Keys are another hand's work, an inputKey for each step
// (documentationKey, swiftTestsKey), so the store takes a key function of that shape.

// documentationFiles are the paths the documentation data reads by path rather than by import
// (internal/documentation_data, its sources.go and rules.go), each compared whole: what it writes, and checks against,
// the change log, the Swift engine's rules, the Swift verdicts on ours, the benchmark results, the rule names, and the
// TypeScript pin its packages build on.
var documentationFiles = []string{"documentation", "CHANGELOG.md", "swift_language",
	"internal/documentation_data/SwiftPortVerdicts.json", "bench/results", "internal/rule_names",
	typescript_submodule.Path}

// documentationKey keys the documentation check (checkDocumentation) for the replay store by everything its -check
// reads, from the tree's `HEAD` in git alone (#0g9pbgt): a change that touches none of it replays the check, which took
// 31 s on Shackler for a change to tests outside it (J-ttynkm3). The check builds the generator and command/cohere,
// whose help it reads, and runs `go test` of capture.Root, whose cases it recaptures; so its inputs are every directory
// those reach, tests and testdata included, compared whole, and the files the documentation data reads by path. Each
// input is a line, its path and its object, and the key their sha256. A key that moves when it needn't costs a run of
// the check, never a stale pass, and a tree that can't be read gives no key, so the check runs.
func documentationKey(root string) (string, []string, error) {
	return documentationKeyAt(root, "HEAD")
}

// documentationKeyAt is documentationKey of revision's tree in root's repository, which need not be checked out: the
// preflight keys a merge no ref holds (preflightOnlyDocumentation).
func documentationKeyAt(root string, revision string) (string, []string, error) {
	listing, listError := readTreeListing(root, revision)
	if listError != nil {
		return "", nil, listError
	}
	// What it builds and runs, the generator and the command whose help it reads, by what a build of each reads, so a
	// test of the command is no input; what it tests, every package of internal/lint, whole, since their tests and
	// testdata are what the examples are recaptured from.
	built, builtError := listing.importClosureOf(root, []string{strings.TrimPrefix(documentationGenerator, "./"),
		measuredSource}, false)
	if builtError != nil {
		return "", nil, builtError
	}
	captured := []string{}
	for entryPath := range listing.objects {
		directory := path.Dir(entryPath)
		if strings.HasSuffix(entryPath, ".go") &&
			(directory == capture.Root || strings.HasPrefix(directory, capture.Root+"/")) {
			captured = append(captured, directory)
		}
	}
	// A check that tests nothing is never a pass to replay: the tree it recaptures from moved, or isn't this one.
	if len(captured) == 0 {
		return "", nil, fmt.Errorf("the documentation recaptures from %s, which holds no Go package here", capture.Root)
	}
	tested, testedError := listing.importClosureOf(root, captured, true)
	if testedError != nil {
		return "", nil, testedError
	}
	inputs := []string{}
	// A path the tree doesn't hold is an input as it is, with no object: one that appears later moves the key.
	for _, input := range slices.Concat(buildModuleFiles, documentationFiles, tested) {
		inputs = append(inputs, input+" "+listing.object(input))
	}
	for _, directory := range built {
		reads, readsError := listing.builtInputs(root, directory)
		if readsError != nil {
			return "", nil, readsError
		}
		hash := sha256.Sum256([]byte(reads))
		inputs = append(inputs, directory+" built "+hex.EncodeToString(hash[:]))
	}
	slices.Sort(inputs)
	inputs = slices.Compact(inputs)
	hash := sha256.Sum256([]byte(strings.Join(inputs, "\n")))
	return hex.EncodeToString(hash[:]), inputs, nil
}

// integrateJobReplay is the integrate job's store of steps that passed, `<directory>/steps/<step>/<key>`, each written
// only on a pass, holding what the integrate job said of it and the inputs its key read. A step whose key matches a
// record replays it rather than running, since its inputs are those of a pass; a step with no key, or a store with no
// directory, as when the runner names no folder to keep it in, always runs.
type integrateJobReplay struct {
	directory string
	// by names the merge a record is written for, which a replay says, and say prints the account's line of a replay
	// (integrate_job_run_account.go), nil to print none.
	by  string
	say func(line string)
}

// replayKeyPattern is a key the store files a record under: a name of letters, digits, dots, dashes and underscores,
// never a path of its own.
var replayKeyPattern = regexp.MustCompile(`^[0-9A-Za-z_][0-9A-Za-z_.-]{0,127}$`)

// replayLastStep is the store's step each step's last recorded pass is named under: one file a step, by the step's
// name, holding that pass's key, so a run that misses can say what moved since (movedSinceLastPass) (#51pncv9).
const replayLastStep = "last"

// replayInputPart names a step's input line by its first word, the path or tool it reads, so a directory keyed by its
// object and by what a build of it reads (documentationKey) is one part.
func replayInputPart(input string) string {
	first, _, _ := strings.Cut(input, " ")
	return first
}

// run runs work, the step named step, at root, or replays a pass of it whose key, key's of root, matches, and returns
// its exit code and what the account says of it, empty when it checked nothing. A pass that checked something is
// recorded under its key, and named the step's last; a failure never is. What it replayed, and what it couldn't key or
// record, it says on errorStream, and a run that misses says in the account which of its inputs moved since the last
// pass recorded.
//
// A pass replayed is marked used, and the step's last name with it (markUsed).
func (store integrateJobReplay) run(
	errorStream *bufio.Writer,
	step string,
	key func(root string) (string, []string, error),
	root string,
	work func() (int, string),
) (int, string) {
	if store.directory == "" {
		return work()
	}
	keyed, inputs, keyError := key(root)
	if keyError != nil {
		fmt.Fprintf(errorStream, "steward: %s's inputs couldn't be keyed, so it runs: %v\n", step, keyError)
		return work()
	}
	if keyed == "" {
		return work()
	}
	if !replayKeyPattern.MatchString(keyed) {
		fmt.Fprintf(errorStream, "steward: %s's key %q names no record, so it runs\n", step, keyed)
		return work()
	}
	if said, by, found := store.recorded(step, keyed); found {
		store.markUsed(step, keyed, replayLastStep, step)
		fmt.Fprintf(errorStream, "steward: %s replayed: its inputs are a pass's, key %s (%s)\n", step, keyed,
			store.recordPath(step, keyed))
		if store.say != nil {
			store.say(fmt.Sprintf("skipped %s: replayed, key %s, %s", step, keyed[:min(12, len(keyed))], by))
		}
		return 0, said + ", replayed from a pass at key " + keyed[:min(12, len(keyed))]
	}
	if store.say != nil {
		store.say(fmt.Sprintf("%s runs: no pass at key %s%s", step, keyed[:min(12, len(keyed))],
			store.movedSinceLastPass(store.recordPath(replayLastStep, step), step, inputs, replayInputPart)))
	}
	code, said := work()
	if code != 0 || said == "" {
		return code, said
	}
	if recordError := store.record(step, keyed, said, inputs); recordError != nil {
		// The step passed, which is the landing's verdict; a record left unwritten only means the next job runs it.
		fmt.Fprintf(errorStream, "steward: %s passed, and its record couldn't be written: %v\n", step,
			recordError)
	} else if lastError := writeReplayRecord(store.recordPath(replayLastStep, step), keyed+"\n"); lastError != nil {
		// The record is the pass; a last name left unwritten only means the next miss can't say what moved.
		fmt.Fprintf(errorStream, "steward: %s's last pass couldn't be named: %v\n", step, lastError)
	}
	return code, said
}

// markUsed marks step's pass at key used, and the file under lastStep that names the last pass of what name is
// (last_used), since the runner that keeps the directory removes the files with the oldest times first when it needs
// room, and a record is written once and only read after. Whoever replays a pass calls it, a step (run) or a whole
// tree reader (wholeTreeStage.replays), and never recorded, which is also asked only whether the store holds one.
func (store integrateJobReplay) markUsed(step string, key string, lastStep string, name string) {
	now := time.Now()
	last_used.Mark(store.recordPath(step, key), now)
	last_used.Mark(store.recordPath(lastStep, name), now)
}

// recordPath is where the store files step's pass at key.
func (store integrateJobReplay) recordPath(step string, key string) string {
	return filepath.Join(store.directory, "steps", step, key)
}

// recorded is what the integrate job said of step's pass at key and who recorded it, and whether the store holds
// one; a store with no directory, or a key that names no record, holds none.
func (store integrateJobReplay) recorded(step string, key string) (string, string, bool) {
	if store.directory == "" || !replayKeyPattern.MatchString(key) {
		return "", "", false
	}
	contents, readError := os.ReadFile(store.recordPath(step, key))
	if readError != nil {
		return "", "", false
	}
	said, rest, _ := strings.Cut(string(contents), "\n")
	by, _, _ := strings.Cut(rest, "\n")
	return said, by, true
}

// record files step's pass at key: what was said of it, who recorded it and the inputs its key read.
func (store integrateJobReplay) record(step string, key string, said string, inputs []string) error {
	if store.directory == "" || !replayKeyPattern.MatchString(key) {
		return fmt.Errorf("the replay store keeps no record of %s at key %q", step, key)
	}
	return writeReplayRecord(store.recordPath(step, key), store.recordContents(said, inputs))
}

// recordContents is a record as record writes it, a line each: what was said of the pass, who recorded it, then each
// input its key read.
func (store integrateJobReplay) recordContents(said string, inputs []string) string {
	return said + "\nrecorded by " + shortCommit(store.by) + "\n" + strings.Join(inputs, "\n") + "\n"
}

// writeReplayRecord writes contents to record whole: to a file of its own beside it first, renamed over it, so a
// reader never finds half a record.
func writeReplayRecord(record string, contents string) error {
	if makeError := os.MkdirAll(filepath.Dir(record), 0o755); makeError != nil {
		return makeError
	}
	staged, createError := os.CreateTemp(filepath.Dir(record), ".record-")
	if createError != nil {
		return createError
	}
	_, writeError := staged.WriteString(contents)
	closeError := staged.Close()
	if writeError == nil {
		writeError = closeError
	}
	if writeError == nil {
		writeError = os.Rename(staged.Name(), record)
	}
	if writeError != nil {
		// Ignored: the staged file is the integrate job's own scratch, and the write's own error is the one said.
		_ = os.Remove(staged.Name())
	}
	return writeError
}

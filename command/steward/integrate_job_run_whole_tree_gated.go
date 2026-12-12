package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
)

// A gated whole tree reader (whole_tree_readers.Reader.Gate, #unexpl1) runs twice in a job: its package in Tests, its
// gate unset, under go's own key, and its gated tests in the whole-tree job, its gate at 1 and its run anchored to
// them, under steward's key. Each run's log is held apart, so the Tests one must read no root (rootReads) and the keyed
// one is proven against its key, and the keyed run keeps a pass only when every gated test passed there by name.

// wholeTreeGating is what an integrate job holds of its gated whole tree readers: each one wholeTree keyed, skipped or
// due, by import path (keyed), whose package stays in the module's go test with its gate unset and whose gated tests
// alone are keyed, and the tests' output's account of each package's two runs (runs), read before the logs are proven.
// A gated reader that failed closed is none of keyed, and runs in Tests with its gate open (testsGatesOpened).
type wholeTreeGating struct {
	keyed map[string]whole_tree_readers.Reader
	runs  gatedRuns
}

// gatedRuns is what the tests' output says of each package's two runs: its test log from the plain run's parts but the
// whole-tree job's (tests), from the whole-tree job's parts (keyed), and each top-level test's last end there, `pass`,
// `fail` or `skip`, by package (results).
type gatedRuns struct {
	tests   map[string][]string
	keyed   map[string][]string
	results map[string]map[string]string
}

// readGatedRuns is gatedRuns of output, the tests' script's, with reads, gotest.TestReads of the tests' work folder, by
// each part's work directory. A keyed run go replayed from its cache says its tests' ends in its replayed events as a
// run does, so it is read the same way. Output read only in part is no account of every part, so it returns none and
// why.
func readGatedRuns(output []byte, reads map[string]map[string][]string) (gatedRuns, error) {
	parts, partsError := testParts(output)
	return gatedRunsOf(parts, partsError, reads)
}

// gatedRunsOf is readGatedRuns of parts, the tests' go tests in order on either road (testParts, libraryTestParts),
// read only in part when partsError says why.
func gatedRunsOf(parts []testPart, partsError error, reads map[string]map[string][]string) (gatedRuns, error) {
	if partsError != nil {
		return gatedRuns{}, fmt.Errorf("the tests' output was read only in part: %w", partsError)
	}
	runs := gatedRuns{
		tests:   map[string][]string{},
		keyed:   map[string][]string{},
		results: map[string]map[string]string{},
	}
	for _, part := range parts {
		if strings.HasPrefix(part.name, "-race") {
			continue
		}
		logs := runs.tests
		if part.step == wholeTreeJobStep {
			logs = runs.keyed
			for importPath, ends := range gatedResults(part.Stream) {
				if runs.results[importPath] == nil {
					runs.results[importPath] = map[string]string{}
				}
				maps.Copy(runs.results[importPath], ends)
			}
		}
		for importPath, log := range reads[part.Work] {
			logs[importPath] = append(logs[importPath], log...)
		}
	}
	return runs, nil
}

// gatedResults is each top-level test's last pass, fail or skip in stream, a part's `go test -json` lines, by package.
// A subtest's end is its parent's to say.
func gatedResults(stream []byte) map[string]map[string]string {
	results := map[string]map[string]string{}
	scanner := bufio.NewScanner(bytes.NewReader(stream))
	scanner.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
	for scanner.Scan() {
		var event testEvent
		if json.Unmarshal(scanner.Bytes(), &event) != nil || event.Package == "" || event.Test == "" ||
			strings.Contains(event.Test, "/") {
			continue
		}
		if event.Action != "pass" && event.Action != "fail" && event.Action != "skip" {
			continue
		}
		if results[event.Package] == nil {
			results[event.Package] = map[string]string{}
		}
		results[event.Package][event.Test] = event.Action
	}
	return results
}

// readWholeTreeGatedRuns keeps what parts, the tests' go tests in order on either road (testParts, libraryTestParts),
// read only in part when partsError says why, say of each package's Tests run and keyed run apart (gatedRunsOf), from
// reads, gotest.TestReads of the tests' work folder. Output read only in part was refused before this when a reader
// was due; with none due only the walkers read it, and an account unread holds no gated reader's Tests log to them,
// which is said.
func (job *integrateJobRun) readWholeTreeGatedRuns(parts []testPart, partsError error,
	reads map[string]map[string][]string) {
	runs, runsError := gatedRunsOf(parts, partsError, reads)
	if runsError != nil {
		job.say("whole tree gated runs unread: %v", runsError)
	}
	job.wholeTreeGating.runs = runs
}

// testsGated is script, the tests' script, with wholeTreeLine for its whole tree line and the gates of readers' gated
// readers not keyed this job opened in its Tests run (withTestsGatesOpened), packages being the tests' import paths,
// and environment, the job's own, with every gate of readers taken out (withoutWholeTreeGates): what the tests run
// with, so a gate reaches the module's run and its plain shards only as the script opens it, and never a keyed
// reader's.
func (job *integrateJobRun) testsGated(readers []whole_tree_readers.Reader, packages []string, script string,
	wholeTreeLine string, environment []string) (string, []string, error) {
	lined, lineError := replacedOnce(script, macBoxWholeTreeLine, wholeTreeLine)
	gatedScript, scriptError := job.withTestsGatesOpened(readers, packages, lined, lineError)
	return gatedScript, withoutWholeTreeGates(environment, readers), scriptError
}

// withTestsGatesOpened is script, the tests' script with its whole tree line set, or scriptError when it couldn't be,
// with the gates of readers' gated readers not keyed this job opened in its Tests run (testsGatesOpened,
// macBoxTestsGatesLine), which it says. Under the runner's go-test verb a gate opened there reaches no test, since the
// verb's go reads root's environment alone, so the tree tests of such a reader among packages, the tests' import
// paths, would skip and the run go green without them: it is refused, naming the readers and their gates (#stewverb,
// M2). One whose package the tests don't hold runs nothing there either way.
func (job *integrateJobRun) withTestsGatesOpened(readers []whole_tree_readers.Reader, packages []string, script string,
	scriptError error) (string, error) {
	opened := testsGatesOpened(readers, job.wholeTreeGating.keyed)
	if scriptError != nil || len(opened) == 0 {
		return script, scriptError
	}
	if job.goTestRunner != "" {
		skipping := []string{}
		for _, reader := range readers {
			keyedThisJob := slices.ContainsFunc(slices.Collect(maps.Values(job.wholeTreeGating.keyed)),
				func(keyed whole_tree_readers.Reader) bool { return keyed.Directory == reader.Directory })
			listed := slices.ContainsFunc(packages, func(importPath string) bool {
				return strings.HasSuffix(importPath, "/"+reader.Directory)
			})
			if reader.Gate != "" && !keyedThisJob && listed {
				skipping = append(skipping, reader.Directory+" ("+reader.Gate+")")
			}
		}
		if len(skipping) > 0 {
			return "", fmt.Errorf("the gated whole tree readers not keyed this job, %s, need their gate open in "+
				"their Tests run, and the runner's go-test verb's environment can't carry it, so their tree tests "+
				"would skip", strings.Join(skipping, ", "))
		}
	}
	job.say("whole tree gates open in Tests, for the gated readers not keyed: %s", strings.Join(opened, " "))
	return replacedOnce(script, macBoxTestsGatesLine, "testsGates="+shellQuoted(strings.Join(opened, " ")))
}

// gatedTestsUnpassed is the refusal of each of reader's gated tests that didn't pass by name in its keyed run, whose
// top-level tests' ends are results, empty when every one passed. A test that skipped is one its gate never opened,
// and one that never ended is a name no test has, or a run that ran none: either way the key would vouch for a test
// that never ran.
func gatedTestsUnpassed(reader whole_tree_readers.Reader, results map[string]string) []string {
	refusals := []string{}
	for _, name := range reader.GatedTests {
		switch results[name] {
		case "pass":
		case "skip":
			refusals = append(refusals, fmt.Sprintf("%s's gated test %s skipped in its keyed run with its gate %s at "+
				"1, so it judged nothing and no pass of it is kept", reader.Directory, name, reader.Gate))
		case "fail":
			refusals = append(
				refusals,
				fmt.Sprintf("%s's gated test %s failed in its keyed run", reader.Directory, name),
			)
		default:
			refusals = append(refusals, fmt.Sprintf("%s's gated test %s never ran in its keyed run: no test has that "+
				"name, or the run ran none, so no pass of it is kept", reader.Directory, name))
		}
	}
	return refusals
}

// gatedWalkers is what wholeTreeWalkersUnlisted holds to the list, from readers and reads, the plain run's logs by
// import path: each gated reader keyed this job (gated, by import path) with its Tests run's log alone, from runs, and
// every other reader with its gate taken off, since one that failed closed into Tests ran there with its gate open
// (testsGatesOpened) and is held as any listed reader is.
func gatedWalkers(
	readers []whole_tree_readers.Reader,
	reads map[string][]string,
	gated map[string]whole_tree_readers.Reader,
	runs gatedRuns,
) ([]whole_tree_readers.Reader, map[string][]string) {
	keyedDirectories := []string{}
	walkerReads := maps.Clone(reads)
	for importPath, reader := range gated {
		keyedDirectories = append(keyedDirectories, reader.Directory)
		// A Tests run go replayed left no log, which says nothing either way.
		if log := runs.tests[importPath]; len(log) > 0 {
			walkerReads[importPath] = log
		} else {
			delete(walkerReads, importPath)
		}
	}
	walkerReaders := slices.Clone(readers)
	for index := range walkerReaders {
		if !slices.Contains(keyedDirectories, walkerReaders[index].Directory) {
			walkerReaders[index].Gate = ""
		}
	}
	return walkerReaders, walkerReads
}

// testsGatesOpened is the gate of each gated reader of readers that wasn't keyed this job, its directory none of
// gated's, each `<gate>=1`, sorted, each once: the Tests run's environment opens it, so a reader that failed closed
// into Tests still runs its tree tests there, as it did before it was keyed. Only its own tests read its gate, and go
// keys a test only on what it reads, so no other package's key moves.
func testsGatesOpened(readers []whole_tree_readers.Reader, gated map[string]whole_tree_readers.Reader) []string {
	keyedDirectories := []string{}
	for _, reader := range gated {
		keyedDirectories = append(keyedDirectories, reader.Directory)
	}
	opened := []string{}
	for _, reader := range readers {
		if reader.Gate == "" || slices.Contains(keyedDirectories, reader.Directory) {
			continue
		}
		if setting := reader.Gate + "=1"; !slices.Contains(opened, setting) {
			opened = append(opened, setting)
		}
	}
	slices.Sort(opened)
	return opened
}

// withoutWholeTreeGates is environment without any setting of a gate a reader of readers names, so the tests' every
// run starts with each gate unset, whatever the job's own environment holds: the Tests run opens one only for a gated
// reader that failed closed (testsGatesOpened), and a gated reader's keyed run its own through its wrapper.
func withoutWholeTreeGates(environment []string, readers []whole_tree_readers.Reader) []string {
	return slices.DeleteFunc(slices.Clone(environment), func(setting string) bool {
		name, _, _ := strings.Cut(setting, "=")
		return slices.ContainsFunc(readers, func(reader whole_tree_readers.Reader) bool {
			return reader.Gate != "" && reader.Gate == name
		})
	})
}

// gatedSkipsDropped is skipped, the tests a run skipped by import path, without each gated test of a gated reader keyed
// this job (gated, by import path), by its exact name: it skipped in Tests, its gate unset, and ran in its keyed run or
// is vouched for by the pass its key kept, so it ran somewhere. A subtest of one stays named: a gated test skips whole
// at its gate, before any subtest starts, so a subtest said skipped is a skip of its own. A gated reader that failed
// closed into Tests is none of gated, so a gated test it skipped stays named.
func gatedSkipsDropped(skipped map[string][]string, gated map[string]whole_tree_readers.Reader) map[string][]string {
	dropped := map[string][]string{}
	for importPath, names := range skipped {
		reader, isGated := gated[importPath]
		kept := slices.DeleteFunc(slices.Clone(names), func(name string) bool {
			return isGated && slices.Contains(reader.GatedTests, name)
		})
		if len(kept) > 0 {
			dropped[importPath] = kept
		}
	}
	return dropped
}

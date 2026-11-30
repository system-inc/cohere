package main

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// wholeTreeStep is the replay store's step a keyed reader's pass is filed under, one folder for every reader.
const wholeTreeStep = "whole-tree"

// wholeTreeWrapperName is the file in the job's scratch that a due reader's test runs through (wholeTreeExec), and
// wholeTreeBinariesName the folder its keyed binary is built into (wholeTreeBinaries).
const (
	wholeTreeWrapperName  = "whole-tree-exec"
	wholeTreeBinariesName = "whole-tree-binaries"
)

// wholeTreeWrapper runs, in place of the binary go test hands it, the reader's keyed binary: the one go test -c built
// for its directory, go test's working directory, in the build of the whole tree readers (wholeTreeBinaries), checked
// against the sha256 that build said and its key holds, so the binary keyed and the binary run are one file. go
// test's own binary is another, linked without debug information. It runs with no `PATH`, so a child the test starts
// fails rather than reading what no test log shows, and it asks for its test log where go test would have asked
// for one without -exec, beside go's binary, where testReads reads each. printf, sha256sum, cut, cat, dirname and env
// are found on the wrapper's own `PATH`, go test's. The word `BINARIES` stands for the folder.
const wholeTreeWrapper = `#!/bin/sh
log="$(dirname "$1")/testlog.txt"; shift
keyed="BINARIES/$(printf '%s' "$PWD" | sha256sum | cut -c1-16).test"
want=$(cat "$keyed.sum") || { echo "cohere-dev: no keyed binary for $PWD" >&2; exit 1; }
got=$(sha256sum "$keyed" | cut -c1-64)
if [ "$got" != "$want" ]; then
  echo "cohere-dev: the keyed binary $keyed is $got, not the $want its key holds" >&2
  exit 1
fi
exec env PATH= "$keyed" -test.testlogfile="$log" "$@"
`

// wholeTreeRunner is how a due reader's binary is run, which its key holds (wholeTreeKey), so a change to the line
// that runs it or to the wrapper reruns it rather than replaying a pass of the old way.
const wholeTreeRunner = wholeTreeTestLine + "\n" + wholeTreeWrapper

// dueWholeTreeReader is a keyed reader whose key matched no pass, so it runs, with what its key read.
type dueWholeTreeReader struct {
	reader     wholeTreeReader
	importPath string
	key        string
	inputs     []string
}

// wholeTree takes the keyed whole tree readers of readers, the list, out of packages, the gate's import paths
// (#zwaj870). Each one's test
// binary is built first, by build, which returns each one's sha256 by import path (wholeTreeBinaries). Then each whose
// key matches a pass the store keeps is skipped, said on the account with its key and its record, and each other is
// due, run in a go test of its own (macBoxWholeTreeLine). It returns the packages left, the due readers, and the
// script's line naming them, the line as it was when none is due. It fails closed: a tree that can't be listed, a laid
// tree that isn't its `HEAD`, a build that fails, a reader declaring a variable no key can read, or a judges pattern
// matching nothing leaves that reader in packages, run as before, and says why.
func (job *integrateJobRun) wholeTree(
	readers []wholeTreeReader,
	packages []string,
	build func(importPaths []string) (map[string]string, error),
) ([]string, []dueWholeTreeReader, string, error) {
	listing, listError := readTreeListing(job.tree, "HEAD")
	var modules map[string]string
	if listError == nil {
		modules, listError = listing.modules(job.tree)
	}
	if listError != nil {
		job.say("whole tree readers not keyed, so each runs in Tests: %v", listError)
		return packages, nil, macBoxWholeTreeLine, nil
	}
	listed := map[string]string{}
	for _, importPath := range packages {
		if directory, ours := ourDirectory(modules, importPath); ours {
			listed[directory] = importPath
		}
	}
	candidates := map[string]wholeTreeReader{}
	for _, reader := range readers {
		// An entry the gate lists no package for is cohere's own test's to refuse in cohere's tree
		// (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy), since another repository's gate lists none of them.
		importPath, isListed := listed[reader.directory]
		if !isListed || !reader.keyed {
			continue
		}
		if slices.ContainsFunc(reader.environment, func(name string) bool { return name != "PWD" }) {
			// Only `PWD`'s value is known here as the test will read it; the script sets every other variable its own
			// way.
			job.say("whole tree %s runs in Tests: it declares a variable other than PWD, whose value no key here reads",
				reader.directory)
			continue
		}
		candidates[importPath] = reader
	}
	if len(candidates) == 0 {
		return packages, nil, macBoxWholeTreeLine, nil
	}
	// A key reads the tree from git, so it vouches for the laid tree only when the tree is its `HEAD` and holds nothing
	// else: the lay's own proof and the tests' read-only hold keep it so, and this checks it where a skip is decided.
	dirty, statusError := gitOutput(job.tree, "status", "--porcelain", "--ignored", "--untracked-files=all")
	if statusError != nil || strings.TrimSpace(dirty) != "" {
		job.say("whole tree readers not keyed, so each runs in Tests: the laid tree isn't its `HEAD` alone (%v): %s",
			statusError, firstLine(dirty))
		return packages, nil, macBoxWholeTreeLine, nil
	}
	binaries, buildError := build(slices.Sorted(maps.Keys(candidates)))
	if buildError != nil {
		job.say("whole tree readers not keyed, so each runs in Tests: their binaries didn't build: %v", buildError)
		return packages, nil, macBoxWholeTreeLine, nil
	}
	store := integrateJobReplay{directory: job.replayDirectory(), by: job.merge}
	kept, due := []string{}, []dueWholeTreeReader{}
	for _, importPath := range packages {
		reader, isCandidate := candidates[importPath]
		binary := binaries[importPath]
		if !isCandidate || binary == "" {
			kept = append(kept, importPath)
			continue
		}
		key, inputs, keyError := wholeTreeKey(listing, reader, func(string) string {
			// go test runs a package's binary in its directory, which it names in PWD.
			return filepath.Join(job.tree, filepath.FromSlash(reader.directory))
		}, binary, wholeTreeRunner)
		if keyError != nil {
			job.say("whole tree %s runs in Tests: %v", reader.directory, keyError)
			kept = append(kept, importPath)
			continue
		}
		if _, by, found := store.recorded(wholeTreeStep, key); found {
			job.say("skipped %s: unchanged since %s, key %s (%s)", reader.directory, strings.TrimPrefix(by,
				"recorded by "), key, store.recordPath(wholeTreeStep, key))
			continue
		}
		due = append(due, dueWholeTreeReader{reader: reader, importPath: importPath, key: key, inputs: inputs})
	}
	if len(due) == 0 {
		return kept, nil, macBoxWholeTreeLine, nil
	}
	if len(kept) == 0 {
		return nil, nil, "", fmt.Errorf("every package the gate lists is a whole tree reader, which leaves its own " +
			"go test nothing to test")
	}
	wrapper := filepath.Join(job.scratch, wholeTreeWrapperName)
	if writeError := os.WriteFile(wrapper, []byte(strings.ReplaceAll(wholeTreeWrapper, "BINARIES",
		job.wholeTreeBinaries())), 0o755); writeError != nil {
		return nil, nil, "", fmt.Errorf("writing the whole tree readers' wrapper: %w", writeError)
	}
	paths := []string{}
	for _, each := range due {
		paths = append(paths, each.importPath)
		job.say("whole tree %s runs apart: no pass at key %s", each.reader.directory, each.key)
	}
	return kept, due, "wholeTreeDue=" + shellQuoted(strings.Join(paths, " ")) + "; wholeTreeExec=" +
		shellQuoted(wrapper) + `; wholeTreeBuild=""`, nil
}

// wholeTreeBinaries is the folder a job builds its keyed readers' test binaries into, made empty for each job.
func (job *integrateJobRun) wholeTreeBinaries() string {
	return filepath.Join(job.scratch, wholeTreeBinariesName)
}

// buildWholeTreeReaders builds the test binary of each of importPaths into the job's binaries folder, made empty
// first, by script, the tests' own script with every line set but the forecast's and the readers', in its build mode
// (macBoxWholeTreeLine), so each is built under the go, the flags and the environment its run will have, and returns
// each one's sha256 by import path. A reader the build says nothing of is an error, since its key would read no
// binary.
func (job *integrateJobRun) buildWholeTreeReaders(script string, pin string, importPaths []string) (map[string]string,
	error) {
	binaries := job.wholeTreeBinaries()
	if prepareError := errors.Join(os.RemoveAll(binaries), os.MkdirAll(binaries, 0o755)); prepareError != nil {
		return nil, prepareError
	}
	built, replaceError := replacedOnce(script, macBoxBesideLine, "besideAsked=off")
	if replaceError == nil {
		built, replaceError = replacedOnce(built, macBoxWholeTreeLine, `wholeTreeDue=""; wholeTreeExec=""; `+
			"wholeTreeBuild="+shellQuoted(binaries))
	}
	if replaceError != nil {
		return nil, replaceError
	}
	started := time.Now()
	output, runError := runIntegrateJobScript(job.scratch, built, append([]string{job.merge, pin, ""}, importPaths...))
	if runError != nil {
		return nil, fmt.Errorf("the build script: %w: %s", runError, lastLines(output, 1))
	}
	sums := readWholeTreeBinaries(output)
	for _, importPath := range importPaths {
		if sums[importPath] == "" {
			return nil, fmt.Errorf("the build said no binary of %s", importPath)
		}
	}
	job.say("whole tree binaries %d built in %s", len(sums), integrateJobSeconds(time.Since(started)))
	return sums, nil
}

// lastLines is output's last count lines.
func lastLines(output []byte, count int) string {
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	return strings.Join(lines[max(0, len(lines)-count):], "\n")
}

// readWholeTreeBinaries is the sha256 of each binary a build of the whole tree readers said, by import path, from the
// build script's output (boxWholeTreeBinaryMarker).
func readWholeTreeBinaries(output []byte) map[string]string {
	binaries := map[string]string{}
	for line := range strings.SplitSeq(string(output), "\n") {
		said, isBinary := strings.CutPrefix(line, boxWholeTreeBinaryMarker)
		if fields := strings.Fields(said); isBinary && len(fields) == 3 {
			binaries[fields[0]] = fields[1]
		}
	}
	return binaries
}

// firstLine is text's first line.
func firstLine(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	return line
}

// proveWholeTree holds each due reader's test log to its key, and every test log to the list (#zwaj870), once the
// tests ran: a read its key can't vouch for refuses the job, and so does a package the list doesn't name that opened
// the root, or a keyed reader that no longer did. A due reader whose test passed and whose log is proven is kept to
// be recorded once the job passes (keepWholeTreePasses); one that left no log is said and never recorded.
func (job *integrateJobRun) proveWholeTree(
	readers []wholeTreeReader,
	due []dueWholeTreeReader,
	reads map[string][]string,
	failed func(importPath string) bool,
) error {
	listing, listError := readTreeListing(job.tree, "HEAD")
	if listError != nil {
		return fmt.Errorf("the laid tree couldn't be listed to prove the whole tree readers' reads: %w", listError)
	}
	modules, modulesError := listing.modules(job.tree)
	if modulesError != nil {
		return fmt.Errorf("the laid tree's modules couldn't be read to prove the whole tree readers' reads: %w",
			modulesError)
	}
	refusals := wholeTreeWalkersUnlisted(job.tree, reads, readers, func(importPath string) (string, bool) {
		return ourDirectory(modules, importPath)
	})
	for _, each := range due {
		log := reads[each.importPath]
		if len(log) == 0 {
			job.say("whole tree %s left no test log, so no pass of it is kept", each.reader.directory)
			continue
		}
		outside := wholeTreeReadsOutside(job.tree, listing, each.reader, log)
		for _, read := range outside {
			refusals = append(refusals, each.reader.directory+" read what its key can't vouch for: "+read)
		}
		if len(outside) == 0 && !failed(each.importPath) {
			job.wholeTreePasses = append(job.wholeTreePasses, each)
		}
	}
	if len(refusals) > 0 {
		return fmt.Errorf("the whole tree readers and the list disagree, so nothing integrates:\n  %s",
			strings.Join(refusals, "\n  "))
	}
	return nil
}

// keepWholeTreePasses files each proven pass in the replay store, once the job has passed, so a job that refuses
// keeps none. A record left unwritten only means the next job runs that reader.
func (job *integrateJobRun) keepWholeTreePasses() {
	store := integrateJobReplay{directory: job.replayDirectory(), by: job.merge}
	for _, each := range job.wholeTreePasses {
		if recordError := store.record(wholeTreeStep, each.key, "whole tree "+each.reader.directory+" passed",
			each.inputs); recordError != nil {
			job.say("whole tree %s passed, and its record couldn't be kept: %v", each.reader.directory, recordError)
			continue
		}
		job.say("whole tree %s passed, kept at key %s", each.reader.directory, each.key[:12])
	}
}

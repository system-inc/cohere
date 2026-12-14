package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/system-inc/cohere/command/steward/internal/whole_tree_readers"
	"github.com/system-inc/cohere/internal/git_tree"
)

// wholeTreeStep is the replay store's step a keyed reader's pass is filed under, one folder for every reader.
const wholeTreeStep = "whole-tree"

// wholeTreeWrapperName is the file in the job's scratch that a due reader's test runs through (wholeTreeExec),
// wholeTreeRaceWrapperName the one its -race test does, and wholeTreeBinariesName the folder its keyed binary is built
// into (wholeTreeBinaries). go keys a test's result on the path -exec names and never on the wrapper's bytes, so the
// wrappers are named apart from the ones that wrote their log where go reads one (#kew2qrw): a result go saved through
// those, J-fq59ycv's load -race run among them, is one no lookup through these finds.
const (
	wholeTreeWrapperName     = "whole-tree-run"
	wholeTreeRaceWrapperName = "whole-tree-race-run"
	wholeTreeBinariesName    = "whole-tree-binaries"
)

// wholeTreeTestLogName is the name the wrapper has a reader's test write its log under, beside go's binary, where
// gotest.TestReads reads it. It is never go's own name, testlog.txt: go saves a run's result whenever a log of that
// name is beside its binary once the run ends, -exec or not, and replays it on the next run of the same binary,
// arguments and wrapper path without starting the wrapper (#kew2qrw). So a reader's run is saved by steward's key
// alone, never by go's, and a run go replays leaves no log, which J-7zc2639's load -race run did in 0 s and the job
// passed.
const wholeTreeTestLogName = "whole-tree-testlog.txt"

// wholeTreeWrapperTemplate is the wrapper, from which wholeTreeWrapper and wholeTreeRaceWrapper are made by the suffix
// of the binary each finds. It runs, in place of the binary go test hands it, the reader's keyed binary: the one go
// test -c built for its directory, go test's working directory, in the build of the whole tree readers
// (wholeTreeBinaries), checked against the sha256 that build said and its key holds, so the binary keyed and the binary
// run are one file. go test's own binary is another, linked without debug information. It runs with no `PATH`, so a
// child the test starts fails rather than reading what no test log shows, but for a reader that starts go
// (whole_tree_readers.Reader.StartsGo), git (whole_tree_readers.Reader.StartsGit) or cc
// (whole_tree_readers.Reader.StartsCc), whose `PATH` is exactly the `bin` of the go that built its binary and a
// directory of the job's own for each tool, holding that tool's one script (integrateJobRun.wholeTreePath), which the
// job writes beside it as `<binary>.path` (wholeTreePathName) and nothing else can. A reader that starts go runs with
// `CGO_ENABLED` at what its go answered under the build's whole `PATH`, which the job writes as `<binary>.cgo`
// (wholeTreeCgoName), so its go child never decides cgo's default by looking cc up. A reader that keeps verdicts
// (whole_tree_readers.Reader.VerdictStore) runs with `COHERE_VERDICT_STORE` at its own folder of the job's verdict
// store, which the job writes as `<binary>.verdicts` (wholeTreeVerdictsName), and `COHERE_VERDICT_PENDING` at the
// folder the job made beside its binary for what it writes (wholeTreeVerdictsPendingName). A gated reader
// (whole_tree_readers.Reader.Gate) runs with its gate at 1 and only its gated tests, anchored, which the job writes as
// `<binary>.gate` (wholeTreeGateName) and `<binary>.run` (wholeTreeRunName), the run last among the binary's arguments
// so it is the one the flag package keeps. Its `TMPDIR` and `GOTMPDIR` are a temporary root made fresh beside the
// binary for the run and removed after (wholeTreeTemporaryName), the one root outside the tree any reader may read
// under (wholeTreeOutside). Every `GIT_` variable it inherits is unset first, `GIT_DIR`, `GIT_INDEX_FILE`,
// `GIT_CONFIG_COUNT` and `GIT_CONFIG_PARAMETERS` among them, so none steers which index a reader's git reads or what
// configuration it takes past the script's seal (#tbhxvrw), and so are `COHERE_VERDICT_STORE` and
// `COHERE_VERDICT_PENDING`, so a reader is handed a store by its job alone. It asks for its test log beside go's
// binary, as go test would have without -exec, under a name of its own (wholeTreeTestLogName), where gotest.TestReads
// reads each. printf, sha256sum, cut, cat, dirname, mkdir, rm, sed and env are found on the wrapper's own `PATH`, go
// test's. The word `BINARIES` stands for the folder, and `SUFFIX` for what follows the directory's hash in the binary's
// name (wholeTreeBinarySuffix, wholeTreeRaceBinarySuffix).
const wholeTreeWrapperTemplate = `#!/bin/sh
log="$(dirname "$1")/` + wholeTreeTestLogName + `"; shift
keyed="BINARIES/$(printf '%s' "$PWD" | sha256sum | cut -c1-16)SUFFIX"
want=$(cat "$keyed.sum") || { echo "steward: no keyed binary for $PWD" >&2; exit 1; }
got=$(sha256sum "$keyed" | cut -c1-64)
if [ "$got" != "$want" ]; then
  echo "steward: the keyed binary $keyed is $got, not the $want its key holds" >&2
  exit 1
fi
child=""
if [ -e "$keyed.path" ]; then child=$(cat "$keyed.path") || exit 1; fi
cgo=""
if [ -e "$keyed.cgo" ]; then cgo="CGO_ENABLED=$(cat "$keyed.cgo")" || exit 1; fi
verdicts=""
pending=""
if [ -e "$keyed.verdicts" ]; then
  verdicts="COHERE_VERDICT_STORE=$(cat "$keyed.verdicts")" || exit 1
  pending="COHERE_VERDICT_PENDING=$keyed.verdicts-pending"
fi
gate=""
run=""
if [ -e "$keyed.gate" ]; then
  gate="$(cat "$keyed.gate")=1" || exit 1
  run="-test.run=$(cat "$keyed.run")" || exit 1
fi
for variable in $(env | sed -n 's/^\(GIT_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$variable"; done
unset COHERE_VERDICT_STORE COHERE_VERDICT_PENDING
temporary="$keyed.tmp"
rm -rf "$temporary" && mkdir "$temporary" || { echo "steward: no temporary root at $temporary" >&2; exit 1; }
env PATH="$child" TMPDIR="$temporary" GOTMPDIR="$temporary" ${cgo:+"$cgo"} ${verdicts:+"$verdicts"} \
  ${pending:+"$pending"} ${gate:+"$gate"} "$keyed" -test.testlogfile="$log" "$@" ${run:+"$run"}
status=$?
rm -rf "$temporary"
exit "$status"
`

// wholeTreeBinarySuffix and wholeTreeRaceBinarySuffix end the name of a reader's keyed binary built by go test -c and
// by go test -c -race, which the two wrappers find by.
const (
	wholeTreeBinarySuffix     = ".test"
	wholeTreeRaceBinarySuffix = ".race.test"
)

// wholeTreeWrapper runs a reader's plain binary (wholeTreeBinarySuffix), wholeTreeRaceWrapper its -race one
// (wholeTreeRaceBinarySuffix), each as wholeTreeWrapperTemplate says.
var (
	wholeTreeWrapper     = strings.ReplaceAll(wholeTreeWrapperTemplate, "SUFFIX", wholeTreeBinarySuffix)
	wholeTreeRaceWrapper = strings.ReplaceAll(wholeTreeWrapperTemplate, "SUFFIX", wholeTreeRaceBinarySuffix)
)

// wholeTreePathName, wholeTreeCgoName, wholeTreeVerdictsName and wholeTreeTemporaryName are what follow a keyed
// binary's name for the `PATH` its wrapper gives a reader that starts a child, for the `CGO_ENABLED` it gives a reader
// that starts go, for the verdict store it hands a reader that keeps verdicts, and for the temporary root the wrapper
// makes for each run (wholeTreeWrapper); wholeTreeGitName and wholeTreeCcName for the
// directories holding the one script its `PATH` finds git and cc as (integrateJobRun.wholeTreeTools); wholeTreeGateName
// and wholeTreeRunName for a gated reader's gate and the anchored run of its gated tests
// (whole_tree_readers.Reader.Gate).
const (
	wholeTreeGateName            = ".gate"
	wholeTreeRunName             = ".run"
	wholeTreePathName            = ".path"
	wholeTreeCgoName             = ".cgo"
	wholeTreeVerdictsName        = ".verdicts"
	wholeTreeVerdictsPendingName = ".verdicts-pending"
	wholeTreeTemporaryName       = ".tmp"
	wholeTreeGitName             = ".git"
	wholeTreeCcName              = ".cc"
	wholeTreeGoOutsideName       = ".go-outside"
)

// keyedBinary is the path the build of the readers writes directory's keyed binary at, in binaries, and the wrapper
// finds it by: the first 16 of the sha256 of its directory, as go test's working directory names it. keyedRaceBinary is
// the path of the -race binary built beside it, for a reader whose -race run is keyed too.
func keyedBinary(binaries string, directory string) string {
	return keyedBinaryNamed(binaries, directory, wholeTreeBinarySuffix)
}

func keyedRaceBinary(binaries string, directory string) string {
	return keyedBinaryNamed(binaries, directory, wholeTreeRaceBinarySuffix)
}

func keyedBinaryNamed(binaries string, directory string, suffix string) string {
	hash := sha256.Sum256([]byte(directory))
	return filepath.Join(binaries, hex.EncodeToString(hash[:])[:16]+suffix)
}

// keyedBinaryOf is the keyed binary the job runs for reader: its -race one when race, its plain one otherwise.
func (job *integrateJobRun) keyedBinaryOf(reader whole_tree_readers.Reader, race bool) string {
	if race {
		return keyedRaceBinary(job.wholeTreeBinaries(), job.readerDirectory(reader))
	}
	return keyedBinary(job.wholeTreeBinaries(), job.readerDirectory(reader))
}

// wholeTreeRunner is how a due reader's binary is run, which its key holds (wholeTreeKey), so a change to the line
// that runs it or to the wrapper reruns it rather than replaying a pass of the old way. wholeTreeRaceRunner is how its
// -race binary is run under run, the token's run pattern, which a change to reruns it.
var wholeTreeRunner = wholeTreeTestLine + "\n" + wholeTreeWrapper

// wholeTreeRunnerOf is how reader's plain binary is run: wholeTreeRunner, and for a gated reader its gate set to 1 and
// the anchored run of its gated tests, which its wrapper adds (wholeTreeWrapper), so a change to either reruns it.
func wholeTreeRunnerOf(reader whole_tree_readers.Reader) string {
	if reader.Gate == "" {
		return wholeTreeRunner
	}
	return wholeTreeRunner + "\n" + reader.Gate + "=1 -test.run=" + reader.GatedRun()
}

func wholeTreeRaceRunner(run string) string {
	return wholeTreeRaceTestLine + "\n" + run + "\n" + wholeTreeRaceWrapper
}

// dueWholeTreeReader is a keyed reader whose key matched no pass, so it runs, with what its key read. A reader whose
// -race run is keyed is due twice at most: once for its plain run, and once, with race set, for the race token it runs
// under.
type dueWholeTreeReader struct {
	reader     whole_tree_readers.Reader
	importPath string
	key        string
	inputs     []string
	// binary is the sha256 of the keyed binary its run runs, which its verdict store's files are named by.
	binary string
	// verdicts is its own folder of the job's verdict store (readerVerdictStore), empty when it keeps none.
	verdicts string
	race     bool
	// token is the race token a race reader runs under (racePatterns), empty for a plain one.
	token string
}

// wholeTreeBuilt is what a build of the whole tree readers said: the sha256 of each plain binary and of each -race
// binary, by import path.
type wholeTreeBuilt struct {
	plain map[string]string
	race  map[string]string
}

// wholeTree takes the keyed whole tree readers of readers, the list, out of packages, the gate's import paths
// (#zwaj870), but a gated one (whole_tree_readers.Reader.Gate), whose package stays and is noted in
// job.wholeTreeGating, and one whose gate is misdeclared (GateMisdeclared), which stays as an unkeyed one does. Each
// one's test binary is built first, by build, which returns each one's sha256 by import path (wholeTreeBuilt). Then
// each whose key matches a pass the store keeps is skipped, said on the account with its key and its record, and each
// other is due, run in a go test of its own (macBoxWholeTreeLine). It returns the packages left, the due readers, and
// the script's line naming them, the line as it was when none is due. It fails closed: a tree that can't be listed, a
// copied tree that isn't its `HEAD`, a build that fails, a reader declaring a variable no key can read, or a judges
// pattern matching nothing leaves that reader in packages, run as before, and says why. A go.work above the binaries
// folder refuses the job before any reader is judged to replay or runs (goWorkAboveReaders), since the proof vouches
// for its absence.
//
// A keyed reader that is also race-gated has a race token in races, racePatterns' tokens, and its -race run is keyed
// the same way (#24pasb6): build also builds its -race binary, and its key holds that binary and how it is run
// (wholeTreeRaceRunner). A token whose key matches a pass is skipped, and each other is due, in a job of its own
// (wholeTreeRaceTestLine). Either way the token is noted in job.wholeTreeRacesTaken, for the caller to take out of the
// -race run's tokens, and the due ones come back among the due readers with race set. A token left in the -race run
// is one whose reader failed closed, for any of the reasons above, and says why.
func (job *integrateJobRun) wholeTree(
	readers []whole_tree_readers.Reader,
	packages []string,
	races []string,
	build func(importPaths []string, raceImportPaths []string) (wholeTreeBuilt, error),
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
	candidates := map[string]whole_tree_readers.Reader{}
	for _, reader := range readers {
		// An entry the gate lists no package for is cohere's own test's to refuse in cohere's tree
		// (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy), since another repository's gate lists none of them.
		importPath, isListed := listed[reader.Directory]
		if !isListed || !reader.Keyed {
			continue
		}
		if why := reader.GateMisdeclared(); why != "" {
			job.say("whole tree %s runs in Tests: %s", reader.Directory, why)
			continue
		}
		candidates[importPath] = reader
	}
	if len(candidates) == 0 {
		return packages, nil, macBoxWholeTreeLine, nil
	}
	// A key reads the tree from git, so it vouches for a copied tree only when the tree is its `HEAD` and holds nothing
	// else: the copy's own proof and the tests' read-only hold keep it so, and this checks it where a skip is decided.
	dirty, statusError := gitOutput(job.tree, "status", "--porcelain", "--ignored", "--untracked-files=all")
	if statusError != nil || strings.TrimSpace(dirty) != "" {
		job.say("whole tree readers not keyed, so each runs in Tests: the copy isn't its `HEAD` alone (%v): %s",
			statusError, firstLine(dirty))
		return packages, nil, macBoxWholeTreeLine, nil
	}
	if why := submodulesNotClean(gitOutput, job.tree, listing); why != "" {
		job.say("whole tree readers not keyed, so each runs in Tests: %s", why)
		return packages, nil, macBoxWholeTreeLine, nil
	}
	// Each race token whose package is a candidate, by token, with that package's import path: a reader whose -race run
	// is keyed. A token is `./<directory>` or `./<directory>@<run>`, its directory the reader's, from the tree's root.
	raceCandidates := map[string]string{}
	for _, token := range races {
		directory, _, _ := strings.Cut(token, raceRunSeparator)
		directory = strings.TrimPrefix(directory, "./")
		if importPath, isCandidate := importPathOfDirectory(candidates, directory); isCandidate {
			raceCandidates[token] = importPath
		}
	}
	built, buildError := build(slices.Sorted(maps.Keys(candidates)),
		slices.Compact(slices.Sorted(maps.Values(raceCandidates))))
	binaries := built.plain
	if buildError != nil {
		job.say("whole tree readers not keyed, so each runs in Tests: their binaries didn't build: %v", buildError)
		return packages, nil, macBoxWholeTreeLine, nil
	}
	job.wholeTreeBuiltBinaries = slices.Concat(slices.Collect(maps.Values(built.plain)),
		slices.Collect(maps.Values(built.race)))
	for importPath, reader := range candidates {
		if why := job.wholeTreeEnvironmentUnknown(reader); why != "" {
			job.say("whole tree %s runs in Tests: %s", reader.Directory, why)
			delete(candidates, importPath)
		}
	}
	for token, importPath := range raceCandidates {
		if _, isCandidate := candidates[importPath]; !isCandidate {
			delete(raceCandidates, token)
		}
	}
	// What a go child reads in the tree, for the readers that start one; a tree whose packages can't be read leaves
	// childReads nil, which keys no reader that starts go (wholeTreeKey).
	var childReads func(string) bool
	if graph, graphError := readImportGraph(listing, job.tree); graphError == nil {
		childReads = goChildReads(graph)
	} else {
		job.say("whole tree packages not read, so a reader that starts go runs in Tests: %v", graphError)
	}
	// The copied tree's repository, for the readers that read it; one that can't be read leaves repository nil, which
	// keys no such reader (wholeTreeKey).
	repository, repositoryError := readWholeTreeRepository(job.tree, listing)
	if repositoryError != nil {
		job.say("whole tree repository not read, so a reader that reads it runs in Tests: %v", repositoryError)
	}
	// Before any reader is judged to replay or runs: the proof vouches for go.work above each temporary root as an
	// absence (wholeTreeOutside), which this makes so.
	if workspaceError := job.goWorkAboveReaders(); workspaceError != nil {
		return nil, nil, "", workspaceError
	}
	store := integrateJobReplay{directory: job.replayDirectory(), by: job.merge}
	// Each reader's temporary root lies in the binaries folder, and a test reads its whole path through t.TempDir with
	// no read its proof would see, so a key names its shape as it names the tree's, and a folder whose path no key can
	// stand for keys no reader that reads one (#zbaxvhs).
	var temporaryRefusal string
	job.wholeTreeTemporaryShape, temporaryRefusal = wholeTreeRootShape(job.wholeTreeBinaries())
	readsTemporary := func(reader whole_tree_readers.Reader) bool {
		return slices.Contains(reader.Environment, "TMPDIR") || slices.Contains(reader.Environment, "GOTMPDIR")
	}
	// A pass the replay store lacks is asked of the runner's verdict-cache program before each reader's record is
	// looked for, so one kept on another layer replays here (getWholeTreePass, #treeshare).
	passes := &verdictCacheSession{program: job.verdictProgram, waits: job.verdictWaits}
	kept, due := []string{}, []dueWholeTreeReader{}
	for _, importPath := range packages {
		reader, isCandidate := candidates[importPath]
		binary := binaries[importPath]
		if !isCandidate || binary == "" {
			kept = append(kept, importPath)
			continue
		}
		if temporaryRefusal != "" && readsTemporary(reader) {
			job.say("whole tree %s runs in Tests: its temporary root: %s", reader.Directory, temporaryRefusal)
			kept = append(kept, importPath)
			continue
		}
		key, inputs, keyError := wholeTreeKey(job.tree, listing, reader, func(name string) string {
			return job.wholeTreeValue(reader, name, false)
		}, binary, wholeTreeRunnerOf(reader), job.wholeTreeGo, job.wholeTreeGit, job.wholeTreeCc, repository,
			childReads, job.wholeTreeHost)
		if keyError != nil {
			job.say("whole tree %s runs in Tests: %v", reader.Directory, keyError)
			kept = append(kept, importPath)
			continue
		}
		if job.wholeTreeKeyed == nil {
			job.wholeTreeKeyed = map[string]whole_tree_readers.Reader{}
		}
		job.wholeTreeKeyed[importPath] = reader
		// A gated reader's package stays in Tests, run there with its gate unset under go's own key, and only its
		// gated tests are keyed, skipped or run apart.
		if reader.Gate != "" {
			kept = append(kept, importPath)
			if job.wholeTreeGating.keyed == nil {
				job.wholeTreeGating.keyed = map[string]whole_tree_readers.Reader{}
			}
			job.wholeTreeGating.keyed[importPath] = reader
		} else {
			job.wholeTreeTaken = append(job.wholeTreeTaken, importPath)
		}
		job.getWholeTreePass(passes, store, reader.Directory, false, key)
		if _, by, found := store.recorded(wholeTreeStep, key); found {
			job.say("skipped %s: unchanged since %s, key %s (%s)", reader.Directory, strings.TrimPrefix(by,
				"recorded by "), key, store.recordPath(wholeTreeStep, key))
			continue
		}
		due = append(due, dueWholeTreeReader{reader: reader, importPath: importPath, key: key, inputs: inputs,
			binary: binary, verdicts: job.readerVerdictStore(reader, inputs)})
	}
	// The -race runs, each token in the order the gate lists them. A token's reader is a candidate still, with a binary
	// its -race build said, or it stays in the -race run: its key reads no binary of that build otherwise.
	for _, token := range races {
		importPath, isRaceReader := raceCandidates[token]
		if !isRaceReader {
			continue
		}
		// A reader whose -race run reads apart from the tree is keyed and proven as that run reads (ForRace).
		reader := candidates[importPath].ForRace()
		binary := built.race[importPath]
		if binary == "" {
			job.say("whole tree %s -race runs in Tests: its -race binary was not built", reader.Directory)
			continue
		}
		_, run, _ := strings.Cut(token, raceRunSeparator)
		if temporaryRefusal != "" && readsTemporary(reader) {
			job.say("whole tree %s -race runs in Tests: its temporary root: %s", reader.Directory, temporaryRefusal)
			continue
		}
		key, inputs, keyError := wholeTreeKey(job.tree, listing, reader, func(name string) string {
			return job.wholeTreeValue(reader, name, true)
		}, binary, wholeTreeRaceRunner(run), job.wholeTreeGo, job.wholeTreeGit, job.wholeTreeCc, repository,
			raceChildReads(reader, childReads), job.wholeTreeHost)
		if keyError != nil {
			job.say("whole tree %s -race runs in Tests: %v", reader.Directory, keyError)
			continue
		}
		job.wholeTreeRacesTaken = append(job.wholeTreeRacesTaken, token)
		job.getWholeTreePass(passes, store, reader.Directory, true, key)
		if _, by, found := store.recorded(wholeTreeStep, key); found {
			job.say("skipped %s -race: unchanged since %s, key %s (%s)", reader.Directory, strings.TrimPrefix(by,
				"recorded by "), key, store.recordPath(wholeTreeStep, key))
			continue
		}
		due = append(due, dueWholeTreeReader{reader: reader, importPath: importPath, key: key, inputs: inputs,
			binary: binary, verdicts: job.readerVerdictStore(reader, inputs), race: true, token: token})
	}
	passes.stop(job, "the whole tree passes were got")
	if len(due) == 0 {
		return kept, nil, macBoxWholeTreeLine, nil
	}
	if len(kept) == 0 {
		return nil, nil, "", fmt.Errorf("every package the gate lists is a whole tree reader, which leaves its own " +
			"go test nothing to test")
	}
	wrapper, raceWrapper := job.wholeTreeWrapperPath(false), job.wholeTreeWrapperPath(true)
	for place, text := range map[string]string{wrapper: wholeTreeWrapper, raceWrapper: wholeTreeRaceWrapper} {
		if writeError := os.WriteFile(place, []byte(strings.ReplaceAll(text, "BINARIES", job.wholeTreeBinaries())),
			0o755); writeError != nil {
			return nil, nil, "", fmt.Errorf("writing the whole tree readers' wrapper: %w", writeError)
		}
	}
	paths := []string{}
	for _, each := range due {
		if !each.race {
			paths = append(paths, each.importPath)
		}
		if childrenError := job.writeWholeTreeChildren(each.reader, each.race, each.verdicts); childrenError != nil {
			return nil, nil, "", fmt.Errorf("writing %s's children: %w", each.reader.Directory, childrenError)
		}
		missed := store.wholeTreeMissed(each)
		job.say("whole tree %s%s runs apart: no pass at key %s%s", each.reader.Directory, raceSaid(each.race), each.key,
			missed)
		if job.wholeTreeRanApart == nil {
			job.wholeTreeRanApart = map[string]string{}
		}
		job.wholeTreeRanApart[each.importPath+raceSaid(each.race)] = "no pass at key " +
			each.key[:min(12, len(each.key))] + missed
	}
	return kept, due, "wholeTreeDue=" + shellQuoted(strings.Join(paths, " ")) + "; wholeTreeExec=" +
		shellQuoted(wrapper) + `; wholeTreeBuild=""; wholeTreeRaceDue=` + shellQuoted(strings.Join(
		dueRaceTokens(due), ",")) + "; wholeTreeRaceExec=" + shellQuoted(raceWrapper) + `; wholeTreeRaceBuild=""`, nil
}

// wholeTreeWrapperPath is where the job writes the wrapper a due reader's test runs through, in its scratch: the -race
// one (wholeTreeRaceWrapperName) when race, the plain one (wholeTreeWrapperName) otherwise. The script's `-exec` names
// it (wholeTreeTestLine), and so does the library's test plan (testsPlanJobs).
func (job *integrateJobRun) wholeTreeWrapperPath(race bool) string {
	if race {
		return filepath.Join(job.scratch, wholeTreeRaceWrapperName)
	}
	return filepath.Join(job.scratch, wholeTreeWrapperName)
}

// racesLeft is races, the gate's -race tokens, without each of taken, the tokens whose reader's -race run wholeTree
// keyed, skipped or run apart (#24pasb6): every other token stays, in its order, so none runs twice and none runs
// nowhere.
func racesLeft(races []string, taken []string) []string {
	return slices.DeleteFunc(slices.Clone(races), func(token string) bool {
		return slices.Contains(taken, token)
	})
}

// raceChildReads is what the key and the proof hold a reader's -race go child to read in the tree: the run's
// childReads, or nothing for a reader whose -race run reads apart from the tree (RaceTree), whose reason says what
// holds its go child out of the tree. Nothing, rather than nil, since a key reads nil as go's reads unknown.
func raceChildReads(reader whole_tree_readers.Reader, childReads func(string) bool) func(string) bool {
	if !reader.RacedApart {
		return childReads
	}
	return func(string) bool { return false }
}

// raceSaid is what follows a reader's directory where a line says its -race run: ` -race`, or nothing for its plain
// run.
func raceSaid(race bool) string {
	if race {
		return " -race"
	}
	return ""
}

// dueRaceTokens is the race token of each due reader that runs under -race, in order, as the script's
// wholeTreeRaceDue lists them, comma-separated as the gate's race tokens are.
func dueRaceTokens(due []dueWholeTreeReader) []string {
	tokens := []string{}
	for _, each := range due {
		if each.race {
			tokens = append(tokens, each.token)
		}
	}
	return tokens
}

// importPathOfDirectory is the import path of the candidate whose directory is directory, and whether one is.
func importPathOfDirectory(candidates map[string]whole_tree_readers.Reader, directory string) (string, bool) {
	for importPath, reader := range candidates {
		if reader.Directory == directory {
			return importPath, true
		}
	}
	return "", false
}

// submodulesNotClean is why a submodule of listing, the copied tree's `HEAD`, holds anything its commit doesn't, empty
// when none does. The superproject's status reports a submodule off its pin or with a tracked or untracked change in
// it, but never an ignored file inside it, and a reader that judges a gitlink, or starts go and so keys every gitlink,
// has each read inside that submodule vouched by its commit alone (#a7n5308, #tbhxvrw). So each submodule must be a
// repository of its own at its gitlink's commit, which judgedModulePins reads its go.sum files from, and its own
// status, its ignored files included, must say nothing. A submodule copied as files alone would answer for the
// superproject, whose `HEAD` is never the gitlink's commit, so it keeps the readers in Tests here rather than failing
// the proof later, which refuses the whole integration.
func submodulesNotClean(git gitReader, tree string, listing *treeListing) string {
	for _, entryPath := range slices.Sorted(maps.Keys(listing.modes)) {
		if listing.modes[entryPath] != git_tree.ModeGitlink {
			continue
		}
		directory := filepath.Join(tree, filepath.FromSlash(entryPath))
		head, headError := git(directory, "rev-parse", "HEAD")
		if headError != nil || head != listing.objects[entryPath] {
			return fmt.Sprintf("the submodule %s isn't a repository at its pin %s (%v): its HEAD is %q", entryPath,
				listing.objects[entryPath], headError, head)
		}
		dirty, statusError := git(directory, "status", "--porcelain", "--ignored", "--untracked-files=all")
		if statusError != nil || strings.TrimSpace(dirty) != "" {
			return fmt.Sprintf("the submodule %s holds what its commit doesn't (%v): %s", entryPath, statusError,
				firstLine(dirty))
		}
	}
	return ""
}

// wholeTreeBinaries is the folder a job builds its keyed readers' test binaries into, made empty for each job.
func (job *integrateJobRun) wholeTreeBinaries() string {
	return filepath.Join(job.scratch, wholeTreeBinariesName)
}

// goWorkAboveReaders is why a whole tree reader's go could find a workspace outside the tree, nil when none could: a
// go.work, any entry at that name, a file, a directory or a link, in the binaries folder or any directory above it up
// to the file system's root, each walked by the path the job names the folder and by its real path. Each reader's
// temporary root lies in that folder (wholeTreeTemporaryName), and go looks for go.work in every directory above where
// it runs, so one there would steer every go child a reader starts from a fixture under its root, by a file no key
// holds, and the key would replay over it. wholeTreeOutside vouches for each such lookup as an absence on the strength
// of this, so a name that can't be read refuses too.
func (job *integrateJobRun) goWorkAboveReaders() error {
	for _, start := range []string{job.wholeTreeBinaries(), resolvedPath(job.wholeTreeBinaries())} {
		for directory := filepath.Clean(start); ; directory = filepath.Dir(directory) {
			workspace := filepath.Join(directory, "go.work")
			_, statError := os.Lstat(workspace)
			if statError == nil {
				return fmt.Errorf("%s lies above the whole tree readers' temporary roots, where go would take it as "+
					"the workspace of every go they start, which no key holds; it has to go before a reader runs",
					workspace)
			}
			if !errors.Is(statError, os.ErrNotExist) {
				return fmt.Errorf("%s couldn't be read to show no workspace lies above the whole tree readers' "+
					"temporary roots: %w", workspace, statError)
			}
			if filepath.Dir(directory) == directory {
				break
			}
		}
	}
	return nil
}

// buildWholeTreeReaders builds the test binary of each of importPaths into the job's binaries folder, made empty
// first, by script, the tests' own script with every line set but the forecast's and the readers', in its build mode
// (macBoxWholeTreeLine), so each is built under the go, the flags and the environment its run will have, and the -race
// binary of each of raceImportPaths beside it, and returns each one's sha256 by import path. A reader the build says
// nothing of is an error, since its key would read no binary.
func (job *integrateJobRun) buildWholeTreeReaders(script string, pin string, importPaths []string,
	raceImportPaths []string) (wholeTreeBuilt, error) {
	binaries := job.wholeTreeBinaries()
	if prepareError := errors.Join(os.RemoveAll(binaries), os.MkdirAll(binaries, 0o755)); prepareError != nil {
		return wholeTreeBuilt{}, prepareError
	}
	built, replaceError := replacedOnce(script, macBoxBesideLine, "besideAsked=off")
	if replaceError == nil {
		built, replaceError = replacedOnce(built, macBoxWholeTreeLine, `wholeTreeDue=""; wholeTreeExec=""; `+
			`wholeTreeRaceDue=""; wholeTreeRaceExec=""; wholeTreeBuild=`+shellQuoted(binaries)+"; wholeTreeRaceBuild="+
			shellQuoted(strings.Join(raceImportPaths, " "))+"; wholeTreeVariables="+shellQuoted(strings.Join(
			wholeTreeDeclared(whole_tree_readers.Readers), " ")))
	}
	if replaceError != nil {
		return wholeTreeBuilt{}, replaceError
	}
	started := time.Now()
	// The job's own environment: the script builds the readers' test binaries and runs none, so it reads no
	// toolchain of the tests' (withTestsSwiftToolchain).
	output, runError := runIntegrateJobScript(job.scratch, built,
		append([]string{job.merge, pin, "", job.typeScript}, importPaths...), os.Environ(), job.errorStream)
	if runError != nil {
		return wholeTreeBuilt{}, fmt.Errorf("the build script: %w: %s", runError, lastLines(output, 1))
	}
	sums := readWholeTreeBinaries(output, boxWholeTreeBinaryMarker)
	for _, importPath := range importPaths {
		if sums[importPath] == "" {
			return wholeTreeBuilt{}, fmt.Errorf("the build said no binary of %s", importPath)
		}
	}
	raceSums := readWholeTreeBinaries(output, boxWholeTreeRaceBinaryMarker)
	for _, importPath := range raceImportPaths {
		if raceSums[importPath] == "" {
			return wholeTreeBuilt{}, fmt.Errorf("the build said no -race binary of %s", importPath)
		}
	}
	job.say("whole tree binaries %d built, %d -race, in %s", len(sums), len(raceSums),
		integrateJobSeconds(time.Since(started)))
	// A build that says no go keys no reader that starts one, nor any variable but those the wrapper sets, and says so;
	// the others are keyed as before.
	child, goError := readWholeTreeGo(output)
	if goError != nil {
		job.say("whole tree go not read, so a reader that starts go or reads the build's variables runs in Tests: %v",
			goError)
	}
	if child != nil {
		child.toolchain = job.wholeTreeToolchain(child)
		// The build ran in this process's environment, so its `GOCACHEPROG` is this one's.
		if runnerVerdictCache() {
			child.verdictCacheProgram = strings.TrimSpace(os.Getenv("GOCACHEPROG"))
		}
	}
	job.wholeTreeGo = child
	// A build that says no git keys no reader that starts one, and says so; the others are keyed as before.
	// On darwin a tool in /usr/bin, where macOS keeps its git, is xcrun's stand-in for the real one.
	git, gitError := readWholeTreeGit(output, filepath.Dir(shimGit))
	if gitError != nil {
		job.say("whole tree git not read, so a reader that starts git runs in Tests: %v", gitError)
	}
	job.wholeTreeGit = git
	// A build that says no cc keys no reader whose go child runs one, and says so.
	cc, ccError := readWholeTreeCc(output, filepath.Dir(shimGit))
	if ccError != nil {
		job.say("whole tree cc not read, so a reader whose go runs cc runs in Tests: %v", ccError)
	}
	job.wholeTreeCc = cc
	// A build that says no operating system build keys no reader, and says so (wholeTreeKey).
	host, hostError := wholeTreeSaid(output, boxWholeTreeHostMarker)
	job.wholeTreeHost = strings.TrimSpace(host["os"])
	if hostError != nil || job.wholeTreeHost == "" {
		job.say("whole tree host not read, so every reader runs in Tests: %v", hostError)
	}
	return wholeTreeBuilt{plain: sums, race: raceSums}, nil
}

// wholeTreeToolchain is child's toolchain, what its go is, which every key of a reader that starts go holds in place
// of its root's path (#zbaxvhs): the pinned digest the build checked it against, as said, or, for a go that isn't the
// pinned toolchain's root, its root digested here once a job by the same rule (goRootDigest), each said with its
// seconds. One that can't be read is empty, which keys no such reader, and says so; the others are keyed as before.
func (job *integrateJobRun) wholeTreeToolchain(child *wholeTreeGo) string {
	if child.toolchain != "" {
		job.say("whole tree go's toolchain %s, the pinned digest its build checked", child.toolchain[:min(12,
			len(child.toolchain))])
		return child.toolchain
	}
	digestStarted := time.Now()
	toolchain, files, toolchainError := goRootDigest(child.root)
	if toolchainError != nil {
		job.say("whole tree go's toolchain not digested, so a reader that starts go runs in Tests: %v", toolchainError)
		return ""
	}
	job.say("whole tree go's toolchain digested, %d files, %s, in %s", files, toolchain[:12],
		integrateJobSeconds(time.Since(digestStarted)))
	return toolchain
}

// wrapperVariables are the variables whose value a reader's test reads from the wrapper or go test rather than from
// the environment the build saw: its directory, its temporary root and its `PATH` (wholeTreeValue).
var wrapperVariables = []string{"PWD", "TMPDIR", "GOTMPDIR", "PATH"}

// wholeTreeDeclared is every variable a reader of readers declares that the wrapper doesn't set, sorted, each once:
// what the build of the readers is asked to say the value of (boxWholeTreeGoMarker). A gated reader's gate is the
// wrapper's to set (wholeTreeValue).
func wholeTreeDeclared(readers []whole_tree_readers.Reader) []string {
	declared := map[string]bool{}
	for _, reader := range readers {
		for _, name := range reader.Environment {
			if !slices.Contains(wrapperVariables, name) && name != reader.Gate {
				declared[name] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(declared))
}

// readerDirectory is reader's package directory in the copied tree, where go test runs its binary, naming it in `PWD`.
func (job *integrateJobRun) readerDirectory(reader whole_tree_readers.Reader) string {
	return filepath.Join(job.tree, filepath.FromSlash(reader.Directory))
}

// wholeTreeValue is what reader's key holds of name, a variable its test reads, which is what the value is and never
// where it lies (#zbaxvhs): `PWD`, its directory, by keyedReaderDirectory, since the key's reader input names it from
// the tree's root; `TMPDIR` and `GOTMPDIR`, the temporary root its wrapper makes fresh for each run, by
// keyedTemporaryRoot; `PATH`, what its wrapper gives it, by the role of each directory (wholeTreePathDirectories); any
// other, the value the build of the readers found (wholeTreeGo), `GOFLAGS` less any -p, which says how many
// packages go builds at once and never what (withoutPoolFlags). The real paths are the wrapper's and the read proof's
// alone. wholeTreeEnvironmentUnknown has said, before this is asked, that each is known. A reader's -race run, race
// set, has tool directories of its own, beside its -race binary.
// A gated reader's gate is 1 in its plain run, which its wrapper sets, and unset in its -race run, as in every run
// the job starts but that one (withoutWholeTreeGates).
func (job *integrateJobRun) wholeTreeValue(reader whole_tree_readers.Reader, name string, race bool) string {
	if reader.Gate != "" && name == reader.Gate {
		if race {
			return ""
		}
		return "1"
	}
	switch name {
	case "PWD":
		return keyedReaderDirectory
	case "TMPDIR", "GOTMPDIR":
		return keyedTemporaryRoot + ", " + job.wholeTreeTemporaryShape
	case "PATH":
		roles := []string{}
		for _, each := range job.wholeTreePathDirectories(reader, race) {
			roles = append(roles, each.role)
		}
		return strings.Join(roles, string(os.PathListSeparator))
	}
	if job.wholeTreeGo == nil {
		return ""
	}
	if name == "GOFLAGS" {
		return withoutPoolFlags(job.wholeTreeGo.variables[name])
	}
	return job.wholeTreeGo.variables[name]
}

// wholeTreePathDirectory is one directory of the `PATH` a reader's wrapper gives its test, and the role its key names
// it by, since it holds only what the key holds by what it is.
type wholeTreePathDirectory struct {
	directory string
	role      string
}

// wholeTreePath is the `PATH` reader's wrapper gives its test (wholeTreeWrapper), whose roles its key reads
// (wholeTreeValue): its go's `bin` when it starts go, then the directory of each tool script it is given
// (wholeTreeTools), and nothing else, empty when it starts no child. A reader that starts one the build of the readers
// said nothing of gets no key (wholeTreeKey), so never runs on it.
func (job *integrateJobRun) wholeTreePath(reader whole_tree_readers.Reader, race bool) string {
	directories := []string{}
	for _, each := range job.wholeTreePathDirectories(reader, race) {
		directories = append(directories, each.directory)
	}
	return strings.Join(directories, string(os.PathListSeparator))
}

// wholeTreePathDirectories is each directory of wholeTreePath in order, with its role: go's bin as keyedGoBin, which
// holds what go's toolchain digest does, and each tool's directory by the tool it holds the one script of.
func (job *integrateJobRun) wholeTreePathDirectories(
	reader whole_tree_readers.Reader,
	race bool,
) []wholeTreePathDirectory {
	directories := []wholeTreePathDirectory{}
	// A reader whose -race run reads apart from the tree finds go as its witness script, among its tools, and never
	// the real go's bin.
	if reader.StartsGo != "" && job.wholeTreeGo != nil && !reader.RacedApart {
		directories = append(directories, wholeTreePathDirectory{directory: filepath.Join(job.wholeTreeGo.root, "bin"),
			role: keyedGoBin})
	}
	for _, tool := range slices.Sorted(maps.Keys(job.wholeTreeTools(reader, race))) {
		role := keyedGoWitness
		switch {
		case strings.HasSuffix(filepath.Dir(tool), wholeTreeGitName):
			role = keyedGitScript
		case strings.HasSuffix(filepath.Dir(tool), wholeTreeCcName):
			role = keyedCcScript
		}
		directories = append(directories, wholeTreePathDirectory{directory: filepath.Dir(tool), role: role})
	}
	return directories
}

// wholeTreeTools is each tool script the job writes for reader by its whole path, with its bytes: for a reader that
// starts git, git in `<binary>.git`, and for one whose go child runs cc, cc's script in `<binary>.cc`, named as `go
// env CC` answers, since that is the name go looks up. Each directory holds that one file, so its `PATH` finds that
// tool and never the real tool's neighbors: on a Mac git and cc both live in the Command Line Tools' bin, python3
// and the rest beside them.
func (job *integrateJobRun) wholeTreeTools(reader whole_tree_readers.Reader, race bool) map[string]string {
	keyed := job.keyedBinaryOf(reader, race)
	tools := map[string]string{}
	if reader.StartsGit != "" && job.wholeTreeGit != nil {
		tools[filepath.Join(keyed+wholeTreeGitName, "git")] = job.wholeTreeGit.script(reader.GitArguments)
	}
	if reader.StartsCc != "" && job.wholeTreeCc != nil {
		tools[filepath.Join(keyed+wholeTreeCcName, filepath.Base(job.wholeTreeCc.name))] = job.wholeTreeCc.script
	}
	if reader.RacedApart && reader.StartsGo != "" && job.wholeTreeGo != nil {
		tools[filepath.Join(keyed+wholeTreeGoOutsideName, "go")] = wholeTreeGoOutside(job.tree, job.wholeTreeGo.root)
	}
	return tools
}

// writeWholeTreeChildren writes beside reader's keyed binary what its wrapper reads to run its children: its `PATH`
// (wholeTreePath), each tool script (wholeTreeTools), and for a reader that starts go, the `CGO_ENABLED` its go is held
// at. Each is set when its reader is due, since a key that needed one and had none keyed no reader. For a gated
// reader's plain run it writes its gate and the anchored run of its gated tests (wholeTreeRunnerOf), never for its
// -race run, which runs with the gate unset.
func (job *integrateJobRun) writeWholeTreeChildren(reader whole_tree_readers.Reader, race bool, verdicts string) error {
	keyed := job.keyedBinaryOf(reader, race)
	if reader.Gate != "" && !race {
		if writeError := errors.Join(os.WriteFile(keyed+wholeTreeGateName, []byte(reader.Gate), 0o644),
			os.WriteFile(keyed+wholeTreeRunName, []byte(reader.GatedRun()), 0o644)); writeError != nil {
			return writeError
		}
	}
	if childPath := job.wholeTreePath(reader, race); childPath != "" {
		if writeError := os.WriteFile(keyed+wholeTreePathName, []byte(childPath), 0o644); writeError != nil {
			return writeError
		}
	}
	if verdicts != "" {
		// The pending folder is made beside the binary, in the job's binaries folder, which each job makes empty.
		if writeError := errors.Join(os.MkdirAll(verdicts, 0o755), os.MkdirAll(keyed+wholeTreeVerdictsPendingName,
			0o755), os.WriteFile(keyed+wholeTreeVerdictsName, []byte(verdicts), 0o644)); writeError != nil {
			return writeError
		}
	}
	if reader.StartsGo != "" && job.wholeTreeGo != nil {
		if writeError := os.WriteFile(keyed+wholeTreeCgoName, []byte(job.wholeTreeGo.variables["CGO_ENABLED"]),
			0o644); writeError != nil {
			return writeError
		}
	}
	for tool, script := range job.wholeTreeTools(reader, race) {
		if writeError := errors.Join(os.MkdirAll(filepath.Dir(tool), 0o755), os.WriteFile(tool, []byte(script),
			0o755)); writeError != nil {
			return writeError
		}
	}
	return nil
}

// wholeTreeEnvironmentUnknown is why reader's key can't hold what its test reads of its environment, empty when it can:
// a reader that starts go, or declares a variable the wrapper doesn't set, its gate or one of wrapperVariables, needs
// the go the build of the readers said.
func (job *integrateJobRun) wholeTreeEnvironmentUnknown(reader whole_tree_readers.Reader) string {
	needsGo := reader.StartsGo != "" || slices.ContainsFunc(reader.Environment, func(name string) bool {
		return !slices.Contains(wrapperVariables, name) && name != reader.Gate
	})
	if needsGo && job.wholeTreeGo == nil {
		return "it starts go or reads a variable of the build's environment, and the build of the readers said no go"
	}
	return ""
}

// lastLines is output's last count lines.
func lastLines(output []byte, count int) string {
	lines := strings.Split(strings.TrimSpace(string(output)), "\n")
	return strings.Join(lines[max(0, len(lines)-count):], "\n")
}

// readWholeTreeBinaries is the sha256 of each binary a build of the whole tree readers said under marker, by import
// path, from the build script's output: boxWholeTreeBinaryMarker for the plain binaries and
// boxWholeTreeRaceBinaryMarker for the -race ones.
func readWholeTreeBinaries(output []byte, marker string) map[string]string {
	binaries := map[string]string{}
	for line := range strings.SplitSeq(string(output), "\n") {
		said, isBinary := strings.CutPrefix(line, marker)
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

// proveWholeTree holds each due reader's test log to its key, and every test log to the list (#zwaj870), reads the
// plain parts' and raceReads the -race parts', once the tests ran: a read its key can't vouch for refuses the job, and
// so does a package the list doesn't name that read the root, or a keyed reader that no longer did
// (wholeTreeWalkersUnlisted). A due reader whose test passed and whose log is proven is kept to
// be recorded once the job passes (keepWholeTreePasses); one that left no log is said and never recorded. A reader due
// for its -race run only (dueWholeTreeReader.race) is proven by proveWholeTreeRaces.
//
// A gated reader keyed this job (wholeTreeGating.keyed) has two logs, which wholeTreeGating.runs holds apart: its Tests
// run's is held to the list (gatedWalkers), and its keyed run's to its key, and to read the root (rootReads), since a
// gate that reads nothing of it lists a reader that isn't one. A due one keeps its pass only when each gated test
// passed by name in its keyed run (gatedTestsUnpassed), and each that didn't refuses the job.
func (job *integrateJobRun) proveWholeTree(
	readers []whole_tree_readers.Reader,
	due []dueWholeTreeReader,
	reads map[string][]string,
	raceReads map[string][]string,
	failed func(importPath string) bool,
) error {
	listing, listError := readTreeListing(job.tree, "HEAD")
	if listError != nil {
		return fmt.Errorf("the copied tree couldn't be listed to prove the whole tree readers' reads: %w", listError)
	}
	modules, modulesError := listing.modules(job.tree)
	if modulesError != nil {
		return fmt.Errorf("the copied tree's modules couldn't be read to prove the whole tree readers' reads: %w",
			modulesError)
	}
	walkerReaders, walkerReads := gatedWalkers(readers, reads, job.wholeTreeGating.keyed, job.wholeTreeGating.runs)
	refusals := wholeTreeWalkersUnlisted(job.tree, walkerReads, raceReads, walkerReaders,
		func(importPath string) (string, bool) { return ourDirectory(modules, importPath) })
	for _, each := range due {
		if each.race {
			continue
		}
		log, failedHere := reads[each.importPath], failed(each.importPath)
		if each.reader.Gate != "" {
			log = job.wholeTreeGating.runs.keyed[each.importPath]
			unpassed := gatedTestsUnpassed(each.reader, job.wholeTreeGating.runs.results[each.importPath])
			refusals = append(refusals, unpassed...)
			failedHere = failedHere || len(unpassed) > 0
			if len(log) > 0 && len(rootReads(job.tree, each.reader.Directory, log, rootTargets(job.tree))) == 0 {
				refusals = append(refusals, noLongerWalks(each.reader.Directory))
				failedHere = true
			}
		}
		reasons, proveError := job.proveDueReader(listing, each, log, failedHere)
		if proveError != nil {
			return proveError
		}
		refusals = append(refusals, reasons...)
	}
	return refusalsError(refusals)
}

// proveWholeTreeRaces is proveWholeTree for the readers due for their -race run: each one's log, from the -race parts
// of the tests' go tests (logsOfRunParts), is held to its -race key by the same reads, and its pass kept only if its
// -race test passed. The list holds the -race parts' logs in proveWholeTree, beside the plain ones
// (wholeTreeWalkersUnlisted).
func (job *integrateJobRun) proveWholeTreeRaces(
	due []dueWholeTreeReader,
	reads map[string][]string,
	failed func(importPath string) bool,
) error {
	listing, listError := readTreeListing(job.tree, "HEAD")
	if listError != nil {
		return fmt.Errorf("the copied tree couldn't be listed to prove the whole tree readers' -race reads: %w",
			listError)
	}
	refusals := []string{}
	for _, each := range due {
		if !each.race {
			continue
		}
		reasons, proveError := job.proveDueReader(listing, each, reads[each.importPath], failed(each.importPath))
		if proveError != nil {
			return proveError
		}
		refusals = append(refusals, reasons...)
	}
	return refusalsError(refusals)
}

// refusalsError is the error a job's refusals make, nil when there are none.
func refusalsError(refusals []string) error {
	if len(refusals) > 0 {
		return fmt.Errorf("the whole tree readers and the list disagree, so nothing integrates:\n  %s",
			strings.Join(refusals, "\n  "))
	}
	return nil
}

// proveDueReader holds log, a due reader's test log, to its key: the reads outside what the key vouches for, each as a
// refusal, and an error when what a proof reads of the tree can't be. A log read whole and clean of a test that
// passed keeps the reader's pass for the job's end (keepWholeTreePasses). An empty log keeps none, and is held apart
// (unloggedRefusal): unless a pass kept of the same binary proves the result go replayed, it refuses the job once the
// tests' verdict is green (wholeTreeUnprovenError).
func (job *integrateJobRun) proveDueReader(listing *treeListing, each dueWholeTreeReader, log []string,
	failed bool) ([]string, error) {
	if len(log) == 0 {
		job.say("whole tree %s%s left no test log, so no pass of it is kept", each.reader.Directory,
			raceSaid(each.race))
		if refusal := job.unloggedRefusal(each); refusal != "" {
			job.wholeTreeUnproven = append(job.wholeTreeUnproven, refusal)
		}
		return nil, nil
	}
	binary := job.keyedBinaryOf(each.reader, each.race)
	allowed := wholeTreeOutside{temporary: binary + wholeTreeTemporaryName, binary: binary}
	if each.reader.StartsGo != "" {
		pins, pinsError := judgedModulePins(job.tree, listing, each.reader)
		if pinsError != nil {
			return nil, fmt.Errorf("the go.sum files %s judges couldn't be read to prove its reads: %w",
				each.reader.Directory, pinsError)
		}
		graph, graphError := readImportGraph(listing, job.tree)
		if graphError != nil {
			return nil, fmt.Errorf("the packages %s's go reads couldn't be read to prove its reads: %w",
				each.reader.Directory, graphError)
		}
		allowed.child, allowed.pins, allowed.childReads = job.wholeTreeGo, pins, goChildReads(graph)
		if each.reader.RacedApart {
			// Its go child reads nothing of the tree (raceChildReads), so its test's own reads there are vouched only
			// as RaceJudges are.
			allowed.childReads = raceChildReads(each.reader, nil)
		}
	}
	allowed.tools = slices.Collect(maps.Keys(job.wholeTreeTools(each.reader, each.race)))
	if each.reader.ReadsRepository != "" {
		repository, repositoryError := readWholeTreeRepository(job.tree, listing)
		if repositoryError != nil {
			return nil, fmt.Errorf("the repository %s reads couldn't be read to prove its reads: %w",
				each.reader.Directory, repositoryError)
		}
		allowed.repository = repository
	}
	if each.verdicts != "" {
		allowed.verdicts, allowed.verdictsPending, allowed.verdictsBinary = each.verdicts, binary+
			wholeTreeVerdictsPendingName, each.binary
		job.sayVerdictCounts(each)
	}
	outside := wholeTreeReadsOutside(job.tree, listing, each.reader, allowed, log)
	refusals := []string{}
	for _, read := range outside {
		refusals = append(refusals, each.reader.Directory+raceSaid(each.race)+
			" read what its key can't vouch for: "+read)
	}
	if len(outside) == 0 && !failed {
		job.wholeTreePasses = append(job.wholeTreePasses, each)
	}
	return refusals, nil
}

// keepWholeTreePasses files each proven pass in the replay store, once the job has passed, so a job that refuses
// keeps none. A record left unwritten only means the next job runs that reader. Each record kept is put to the runner's
// verdict-cache program too (putWholeTreePass, #treeshare), so no pass travels but one kept here.
func (job *integrateJobRun) keepWholeTreePasses() {
	store := integrateJobReplay{directory: job.replayDirectory(), by: job.merge}
	passes := &verdictCacheSession{program: job.verdictProgram, waits: job.verdictWaits}
	for _, each := range job.wholeTreePasses {
		said := wholeTreePassSaid(each.reader.Directory, each.race)
		if recordError := store.record(wholeTreeStep, each.key, said, each.inputs); recordError != nil {
			job.say("whole tree %s%s passed, and its record couldn't be kept: %v", each.reader.Directory,
				raceSaid(each.race), recordError)
			continue
		}
		// The record is the pass; a last name left unwritten only means the next miss can't say what moved.
		if lastError := store.keepWholeTreeLast(each); lastError != nil {
			job.say("whole tree %s%s's last pass couldn't be named: %v", each.reader.Directory, raceSaid(each.race),
				lastError)
		}
		job.say("whole tree %s%s passed, kept at key %s", each.reader.Directory, raceSaid(each.race), each.key[:12])
		job.keepWholeTreeVerdicts(each)
		job.putWholeTreePass(passes, store, each.reader.Directory, each.race, each.key,
			store.recordContents(said, each.inputs))
	}
	passes.stop(job, "the whole tree passes were put")
	job.sweepVerdictStore(job.wholeTreeBuiltBinaries, time.Now())
}

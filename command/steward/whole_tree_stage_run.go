package main

import (
	"bufio"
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
	"github.com/system-inc/cohere/internal/executable_file"
	"github.com/system-inc/cohere/internal/git_tree"
	"github.com/system-inc/cohere/internal/testing/package_closure"
	"github.com/system-inc/cohere/internal/testing/test_log"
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
// directory of the job's own for each tool, holding that tool's one script (wholeTreeStage.wholeTreePath), which the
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
// `COHERE_VERDICT_PENDING`, so a reader is handed a store by its job alone, and `GOROOT`, which a test binary reads
// with no line in its log, so no proof could show which one a job had handed it. The runner's test-exec never passes it
// (wholeTreeThroughRunner), so a reader finds go's root the same way behind it and without it, by the go on its `PATH`
// (go_root.Find, #dfrzt8p). It asks for its test log beside go's binary, as go test would have without -exec, under a
// name of its own (wholeTreeTestLogName), where gotest.TestReads reads each. printf, sha256sum, cut, cat, dirname,
// mkdir, rm, sed and env are found on the wrapper's own `PATH`, go test's. The word `BINARIES` stands for the folder,
// and `SUFFIX` for what follows the directory's hash in the binary's name (wholeTreeBinarySuffix,
// wholeTreeRaceBinarySuffix).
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
unset GOROOT COHERE_VERDICT_STORE COHERE_VERDICT_PENDING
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

// wholeTreeExecAt is where the last command of wholeTreeWrapperTemplate runs the keyed binary, after the gate it sets:
// a stage's exec prefix goes between the two (wholeTreeStage.execPrefix).
const wholeTreeExecAt = `${gate:+"$gate"} "$keyed"`

// wholeTreeWrapper runs a reader's plain binary (wholeTreeBinarySuffix), wholeTreeRaceWrapper its -race one
// (wholeTreeRaceBinarySuffix), each as wholeTreeWrapperTemplate says, behind the stage's exec prefix.
func (stage *wholeTreeStage) wholeTreeWrapper() string {
	return stage.wholeTreeWrapperOf(wholeTreeBinarySuffix)
}

func (stage *wholeTreeStage) wholeTreeRaceWrapper() string {
	return stage.wholeTreeWrapperOf(wholeTreeRaceBinarySuffix)
}

// wholeTreeWrapperOf is wholeTreeWrapperTemplate for the binary ending in suffix, each word of the exec prefix
// shell-quoted and set just before the binary it runs (wholeTreeExecAt). An empty prefix leaves the wrapper as the
// template says, so a pass kept before the prefix was read still replays.
func (stage *wholeTreeStage) wholeTreeWrapperOf(suffix string) string {
	wrapper := strings.ReplaceAll(wholeTreeWrapperTemplate, "SUFFIX", suffix)
	if len(stage.execPrefix) == 0 {
		return wrapper
	}
	words := []string{}
	for _, word := range stage.execPrefix {
		words = append(words, shellQuoted(word))
	}
	return strings.Replace(wrapper, wholeTreeExecAt, `${gate:+"$gate"} `+strings.Join(words, " ")+` "$keyed"`, 1)
}

// wholeTreePathName, wholeTreeCgoName, wholeTreeVerdictsName and wholeTreeTemporaryName are what follow a keyed
// binary's name for the `PATH` its wrapper gives a reader that starts a child, for the `CGO_ENABLED` it gives a reader
// that starts go, for the verdict store it hands a reader that keeps verdicts, and for the temporary root the wrapper
// makes for each run (wholeTreeWrapper); wholeTreeGitName and wholeTreeCcName for the
// directories holding the one script its `PATH` finds git and cc as (wholeTreeStage.wholeTreeTools); wholeTreeGateName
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
func (stage *wholeTreeStage) keyedBinaryOf(reader whole_tree_readers.Reader, race bool) string {
	if race {
		return keyedRaceBinary(stage.wholeTreeBinaries(), stage.readerDirectory(reader))
	}
	return keyedBinary(stage.wholeTreeBinaries(), stage.readerDirectory(reader))
}

// wholeTreeRunner is how a due reader's binary is run, which its key holds (wholeTreeKey), so a change to the line
// that runs it, to the wrapper or to the exec prefix the wrapper runs it behind reruns it rather than replaying a pass
// of the old way. wholeTreeRaceRunner is how its -race binary is run under run, the token's run pattern, which a
// change to reruns it.
func (stage *wholeTreeStage) wholeTreeRunner() string {
	return wholeTreeTestLine + "\n" + stage.wholeTreeWrapper()
}

// wholeTreeRunnerOf is how reader's plain binary is run: wholeTreeRunner, and for a gated reader its gate set to 1 and
// the anchored run of its gated tests, which its wrapper adds (wholeTreeWrapper), so a change to either reruns it.
func (stage *wholeTreeStage) wholeTreeRunnerOf(reader whole_tree_readers.Reader) string {
	if reader.Gate == "" {
		return stage.wholeTreeRunner()
	}
	return stage.wholeTreeRunner() + "\n" + reader.Gate + "=1 -test.run=" + reader.GatedRun()
}

func (stage *wholeTreeStage) wholeTreeRaceRunner(run string) string {
	return wholeTreeRaceTestLine + "\n" + run + "\n" + stage.wholeTreeRaceWrapper()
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

// plan takes the keyed whole tree readers of readers, the list, out of packages, the gate's import paths
// (#zwaj870), but a gated one (whole_tree_readers.Reader.Gate), whose package stays and is noted in
// stage.gating, and one whose gate is misdeclared (GateMisdeclared), which stays as an unkeyed one does. Each
// one's test binary is built first, by build, which returns each one's sha256 by import path (wholeTreeBuilt). Then
// each whose key matches a pass the store keeps is skipped, said on the account with its key and its record and noted
// in stage.skips (skipped), and each other is due, run in a go test of its own (macBoxWholeTreeLine), its wrappers and
// the files beside its binary written for it. It returns the packages left, the due readers, and each keyed run it
// left in packages with why (wholeTreeFallback). It fails closed: a tree that can't be listed, a copied tree that
// isn't its `HEAD`, a build that fails, a reader declaring a variable no key can read, or a judges pattern matching
// nothing leaves that reader in packages, run as before, says why, and returns it among the fallbacks; a tree that
// can't be listed names every keyed reader of readers, since which the gate lists can't be told. A go.work above the
// binaries folder refuses the job before any reader is judged to replay or runs (goWorkAboveReaders), since the proof
// vouches for its absence. With the module's go test beside the due readers (moduleRun), a gate of due readers alone
// is refused before any wrapper is written or any reader said to run apart, since that run would test nothing. Each
// reader with no key is noted in stage.unkeyed, and each keyed one the gate lists no package of in stage.unlisted.
//
// A keyed reader that is also race-gated has a race token in races, racePatterns' tokens, and its -race run is keyed
// the same way (#24pasb6): build also builds its -race binary, and its key holds that binary and how it is run
// (wholeTreeRaceRunner). A token whose key matches a pass is skipped, and each other is due, in a job of its own
// (wholeTreeRaceTestLine). Either way the token is noted in stage.racesTaken, for the caller to take out of the
// -race run's tokens, and the due ones come back among the due readers with race set. A token left in the -race run
// is one whose reader failed closed, for any of the reasons above, and says why, and is among the fallbacks.
func (stage *wholeTreeStage) plan(
	readers []whole_tree_readers.Reader,
	packages []string,
	races []string,
	build func(importPaths []string, raceImportPaths []string) (wholeTreeBuilt, error),
) ([]string, []dueWholeTreeReader, []wholeTreeFallback, error) {
	for _, reader := range readers {
		if !reader.Keyed {
			stage.unkeyed = append(stage.unkeyed, reader.Directory)
		}
	}
	listing, listError := readTreeListing(stage.tree, "HEAD")
	var modules map[string]string
	if listError == nil {
		modules, listError = listing.modules(stage.tree)
	}
	if listError != nil {
		why := listError.Error()
		stage.say("whole tree readers not keyed, so each runs in Tests: %s", why)
		keyed := slices.DeleteFunc(slices.Clone(readers), func(reader whole_tree_readers.Reader) bool {
			return !reader.Keyed
		})
		return packages, nil, wholeTreeFallbacks(keyed, races, why), nil
	}
	listed := map[string]string{}
	for _, importPath := range packages {
		if directory, ours := package_closure.OurDirectory(modules, importPath); ours {
			listed[directory] = importPath
		}
	}
	fallbacks := []wholeTreeFallback{}
	candidates := map[string]whole_tree_readers.Reader{}
	for _, reader := range readers {
		// An entry the gate lists no package for is cohere's own test's to refuse in cohere's tree
		// (TestEveryWholeTreeReaderIsATestPackageThatSaysWhy), since another repository's gate lists none of them.
		importPath, isListed := listed[reader.Directory]
		if !isListed && reader.Keyed {
			stage.unlisted = append(stage.unlisted, reader.Directory)
		}
		if !isListed || !reader.Keyed {
			continue
		}
		if why := reader.GateMisdeclared(); why != "" {
			stage.say("whole tree %s runs in Tests: %s", reader.Directory, why)
			fallbacks = append(fallbacks, wholeTreeFallbacks([]whole_tree_readers.Reader{reader}, races, why)...)
			continue
		}
		candidates[importPath] = reader
	}
	if len(candidates) == 0 {
		return packages, nil, fallbacks, nil
	}
	// Every candidate, by import path, for a fallback that leaves each of them in packages.
	everyCandidate := func() []whole_tree_readers.Reader {
		every := []whole_tree_readers.Reader{}
		for _, importPath := range slices.Sorted(maps.Keys(candidates)) {
			every = append(every, candidates[importPath])
		}
		return every
	}
	// A key reads the tree from git, so it vouches for a copied tree only when the tree is its `HEAD` and holds nothing
	// else: the copy's own proof and the tests' read-only hold keep it so, and this checks it where a skip is decided.
	dirty, statusError := gitOutput(stage.tree, "status", "--porcelain", "--ignored", "--untracked-files=all")
	if statusError != nil || strings.TrimSpace(dirty) != "" {
		why := fmt.Sprintf("the copy isn't its `HEAD` alone (%v): %s", statusError, firstLine(dirty))
		stage.say("whole tree readers not keyed, so each runs in Tests: %s", why)
		return packages, nil, append(fallbacks, wholeTreeFallbacks(everyCandidate(), races, why)...), nil
	}
	if why := submodulesNotClean(gitOutput, stage.tree, listing); why != "" {
		stage.say("whole tree readers not keyed, so each runs in Tests: %s", why)
		return packages, nil, append(fallbacks, wholeTreeFallbacks(everyCandidate(), races, why)...), nil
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
		why := fmt.Sprintf("their binaries didn't build: %v", buildError)
		stage.say("whole tree readers not keyed, so each runs in Tests: %s", why)
		return packages, nil, append(fallbacks, wholeTreeFallbacks(everyCandidate(), races, why)...), nil
	}
	stage.builtBinaries = slices.Concat(slices.Collect(maps.Values(built.plain)),
		slices.Collect(maps.Values(built.race)))
	for _, importPath := range slices.Sorted(maps.Keys(candidates)) {
		reader := candidates[importPath]
		if why := stage.wholeTreeEnvironmentUnknown(reader); why != "" {
			stage.say("whole tree %s runs in Tests: %s", reader.Directory, why)
			fallbacks = append(fallbacks, wholeTreeFallbacks([]whole_tree_readers.Reader{reader}, races, why)...)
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
	if graph, graphError := readImportGraph(listing, stage.tree); graphError == nil {
		childReads = goChildReads(graph)
	} else {
		stage.say("whole tree packages not read, so a reader that starts go runs in Tests: %v", graphError)
	}
	// The copied tree's repository, for the readers that read it; one that can't be read leaves repository nil, which
	// keys no such reader (wholeTreeKey).
	repository, repositoryError := readWholeTreeRepository(stage.tree, listing)
	if repositoryError != nil {
		stage.say("whole tree repository not read, so a reader that reads it runs in Tests: %v", repositoryError)
	}
	// Before any reader is judged to replay or runs: the proof vouches for go.work above each temporary root as an
	// absence (wholeTreeOutside), which this makes so.
	if workspaceError := stage.goWorkAboveReaders(); workspaceError != nil {
		return nil, nil, nil, workspaceError
	}
	store := integrateJobReplay{directory: stage.replay, by: stage.merge}
	// Each reader's temporary root lies in the binaries folder, and a test reads its whole path through t.TempDir with
	// no read its proof would see, so a key names its shape as it names the tree's, and a folder whose path no key can
	// stand for keys no reader that reads one (#zbaxvhs).
	var temporaryRefusal string
	stage.temporaryShape, temporaryRefusal = wholeTreeRootShape(stage.wholeTreeBinaries())
	readsTemporary := func(reader whole_tree_readers.Reader) bool {
		return slices.Contains(reader.Environment, "TMPDIR") || slices.Contains(reader.Environment, "GOTMPDIR")
	}
	// A pass the replay store lacks is asked of the runner's verdict-cache program before each reader's record is
	// looked for, so one kept on another layer replays here (getWholeTreePass, #treeshare).
	passes := &verdictCacheSession{program: stage.verdictProgram, waits: stage.verdictWaits}
	kept, due := []string{}, []dueWholeTreeReader{}
	for _, importPath := range packages {
		reader, isCandidate := candidates[importPath]
		binary := binaries[importPath]
		if !isCandidate || binary == "" {
			kept = append(kept, importPath)
			continue
		}
		if temporaryRefusal != "" && readsTemporary(reader) {
			why := "its temporary root: " + temporaryRefusal
			stage.say("whole tree %s runs in Tests: %s", reader.Directory, why)
			fallbacks = append(fallbacks, wholeTreeFallback{directory: reader.Directory, why: why})
			kept = append(kept, importPath)
			continue
		}
		readerReads, keyError := goChildReadsOf(reader, stage.tree, listing, childReads)
		var key string
		var inputs []string
		if keyError == nil {
			key, inputs, keyError = wholeTreeKey(stage.tree, listing, reader, func(name string) string {
				return stage.wholeTreeValue(reader, name, false)
			}, binary, stage.wholeTreeRunnerOf(reader), stage.goTool, stage.git, stage.cc, repository, readerReads,
				stage.host)
		}
		if keyError != nil {
			stage.say("whole tree %s runs in Tests: %v", reader.Directory, keyError)
			fallbacks = append(fallbacks, wholeTreeFallback{directory: reader.Directory, why: keyError.Error()})
			kept = append(kept, importPath)
			continue
		}
		if stage.keyed == nil {
			stage.keyed = map[string]whole_tree_readers.Reader{}
		}
		stage.keyed[importPath] = reader
		// A gated reader's package stays in Tests, run there with its gate unset under go's own key, and only its
		// gated tests are keyed, skipped or run apart.
		if reader.Gate != "" {
			kept = append(kept, importPath)
			if stage.gating.keyed == nil {
				stage.gating.keyed = map[string]whole_tree_readers.Reader{}
			}
			stage.gating.keyed[importPath] = reader
		} else {
			stage.taken = append(stage.taken, importPath)
		}
		stage.getWholeTreePass(passes, store, reader.Directory, false, key)
		each := dueWholeTreeReader{reader: reader, importPath: importPath, key: key, inputs: inputs, binary: binary,
			verdicts: stage.readerVerdictStore(reader, inputs)}
		if stage.replays(store, each) {
			continue
		}
		due = append(due, each)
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
			why := "its -race binary was not built"
			stage.say("whole tree %s -race runs in Tests: %s", reader.Directory, why)
			fallbacks = append(fallbacks, wholeTreeFallback{directory: reader.Directory, token: token, why: why})
			continue
		}
		_, run, _ := strings.Cut(token, raceRunSeparator)
		if temporaryRefusal != "" && readsTemporary(reader) {
			why := "its temporary root: " + temporaryRefusal
			stage.say("whole tree %s -race runs in Tests: %s", reader.Directory, why)
			fallbacks = append(fallbacks, wholeTreeFallback{directory: reader.Directory, token: token, why: why})
			continue
		}
		readerReads, keyError := goChildReadsOf(reader, stage.tree, listing, childReads)
		var key string
		var inputs []string
		if keyError == nil {
			key, inputs, keyError = wholeTreeKey(stage.tree, listing, reader, func(name string) string {
				return stage.wholeTreeValue(reader, name, true)
			}, binary, stage.wholeTreeRaceRunner(run), stage.goTool, stage.git, stage.cc, repository,
				raceChildReads(reader, readerReads), stage.host)
		}
		if keyError != nil {
			stage.say("whole tree %s -race runs in Tests: %v", reader.Directory, keyError)
			fallbacks = append(fallbacks, wholeTreeFallback{directory: reader.Directory, token: token,
				why: keyError.Error()})
			continue
		}
		stage.racesTaken = append(stage.racesTaken, token)
		stage.getWholeTreePass(passes, store, reader.Directory, true, key)
		each := dueWholeTreeReader{reader: reader, importPath: importPath, key: key, inputs: inputs, binary: binary,
			verdicts: stage.readerVerdictStore(reader, inputs), race: true, token: token}
		if stage.replays(store, each) {
			continue
		}
		due = append(due, each)
	}
	passes.stop(stage.account, "the whole tree passes were got")
	if len(due) == 0 {
		return kept, nil, fallbacks, nil
	}
	if stage.moduleRun && len(kept) == 0 {
		return nil, nil, nil, errors.New("every package the gate lists is a whole tree reader, which leaves its own " +
			"go test nothing to test")
	}
	// The wrapper written is the one each key's runner holds, its folder named: the template's one `BINARIES`, which
	// comes before the exec prefix, so a prefix word spelling it stays as it is.
	for place, text := range map[string]string{stage.wholeTreeWrapperPath(false): stage.wholeTreeWrapper(),
		stage.wholeTreeWrapperPath(true): stage.wholeTreeRaceWrapper()} {
		contents := []byte(strings.Replace(text, "BINARIES", stage.wholeTreeBinaries(), 1))
		if writeError := executable_file.Write(place, contents, 0o755); writeError != nil {
			return nil, nil, nil, fmt.Errorf("writing the whole tree readers' wrapper: %w", writeError)
		}
	}
	for _, each := range due {
		if childrenError := stage.writeWholeTreeChildren(each.reader, each.race, each.verdicts); childrenError != nil {
			return nil, nil, nil, fmt.Errorf("writing %s's children: %w", each.reader.Directory, childrenError)
		}
		missed := store.wholeTreeMissed(each)
		stage.say("whole tree %s%s runs apart: no pass at key %s%s", each.reader.Directory, raceSaid(each.race),
			each.key, missed)
		if stage.ranApart == nil {
			stage.ranApart = map[string]string{}
		}
		stage.ranApart[each.importPath+raceSaid(each.race)] = "no pass at key " + each.key[:min(12, len(each.key))] +
			missed
	}
	return kept, due, fallbacks, nil
}

// replays reports whether store holds a pass at each's key, so its run is skipped, which it says. The pass is marked
// used, and each's last name with it (markUsed): a reader that replays writes nothing, and a lost pass costs its whole
// run.
func (stage *wholeTreeStage) replays(store integrateJobReplay, each dueWholeTreeReader) bool {
	_, by, found := store.recorded(wholeTreeStep, each.key)
	if !found {
		return false
	}
	store.markUsed(wholeTreeStep, each.key, wholeTreeLastStep, wholeTreeLastName(each))
	stage.skipped(each.reader.Directory, each.race, fmt.Sprintf("unchanged since %s, key %s (%s)",
		strings.TrimPrefix(by, "recorded by "), each.key, store.recordPath(wholeTreeStep, each.key)))
	return true
}

// wholeTreeWrapperPath is where the job writes the wrapper a due reader's test runs through, in its scratch: the -race
// one (wholeTreeRaceWrapperName) when race, the plain one (wholeTreeWrapperName) otherwise. The script's `-exec` names
// it (wholeTreeTestLine), and so does the library's test plan (testsPlanJobs).
func (stage *wholeTreeStage) wholeTreeWrapperPath(race bool) string {
	if race {
		return filepath.Join(stage.scratch, wholeTreeRaceWrapperName)
	}
	return filepath.Join(stage.scratch, wholeTreeWrapperName)
}

// racesLeft is races, the gate's -race tokens, without each of taken, the tokens whose reader's -race run plan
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
func (stage *wholeTreeStage) wholeTreeBinaries() string {
	return filepath.Join(stage.scratch, wholeTreeBinariesName)
}

// goWorkAboveReaders is why a whole tree reader's go could find a workspace outside the tree, nil when none could: a
// go.work, any entry at that name, a file, a directory or a link, in the binaries folder or any directory above it up
// to the file system's root, each walked by the path the job names the folder and by its real path. Each reader's
// temporary root lies in that folder (wholeTreeTemporaryName), and go looks for go.work in every directory above where
// it runs, so one there would steer every go child a reader starts from a fixture under its root, by a file no key
// holds, and the key would replay over it. wholeTreeOutside vouches for each such lookup as an absence on the strength
// of this, so a name that can't be read refuses too.
func (stage *wholeTreeStage) goWorkAboveReaders() error {
	for _, start := range []string{stage.wholeTreeBinaries(), resolvedPath(stage.wholeTreeBinaries())} {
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
// binary of each of raceImportPaths beside it, and returns each one's sha256 by import path. The script is handed the
// merge, its TypeScript pin, pin, and where the merge holds TypeScript, typeScript, as the tests' run is, and what it
// prints goes to errorStream, the run's stream as the step that builds them has it. A reader the build says nothing of
// is an error, since its key would read no binary.
func (stage *wholeTreeStage) buildWholeTreeReaders(script string, pin string, typeScript string, importPaths []string,
	raceImportPaths []string, errorStream *bufio.Writer) (wholeTreeBuilt, error) {
	binaries := stage.wholeTreeBinaries()
	// A reader stopped at another's red leaves its fixture copies here write-protected, which only removeWhole clears.
	if prepareError := errors.Join(removeWhole(binaries), os.MkdirAll(binaries, 0o755)); prepareError != nil {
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
	output, runError := runIntegrateJobScript(stage.scratch, built,
		append([]string{stage.merge, pin, "", typeScript}, importPaths...), os.Environ(), errorStream)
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
	stage.say("whole tree binaries %d built, %d -race, in %s", len(sums), len(raceSums),
		integrateJobSeconds(time.Since(started)))
	// A build that says no go keys no reader that starts one, nor any variable but those the wrapper sets, and says so;
	// the others are keyed as before.
	child, goError := readWholeTreeGo(output)
	if goError != nil {
		stage.say("whole tree go not read, so a reader that starts go or reads the build's variables runs in Tests: %v",
			goError)
	}
	if child != nil {
		child.toolchain = stage.wholeTreeToolchain(child)
		// The build ran in this process's environment, so its `GOCACHEPROG` is this one's.
		if runnerVerdictCache() {
			child.verdictCacheProgram = strings.TrimSpace(os.Getenv("GOCACHEPROG"))
		}
	}
	stage.goTool = child
	// A build that says no git keys no reader that starts one, and says so; the others are keyed as before.
	// On darwin a tool in /usr/bin, where macOS keeps its git, is xcrun's stand-in for the real one.
	git, gitError := readWholeTreeGit(output, filepath.Dir(shimGit), stage.tree)
	if gitError != nil {
		stage.say("whole tree git not read, so a reader that starts git runs in Tests: %v", gitError)
	}
	stage.git = git
	// A build that says no cc keys no reader whose go child runs one, and says so.
	cc, ccError := readWholeTreeCc(output, filepath.Dir(shimGit))
	if ccError != nil {
		stage.say("whole tree cc not read, so a reader whose go runs cc runs in Tests: %v", ccError)
	}
	stage.cc = cc
	// A build that says no operating system build keys no reader, and says so (wholeTreeKey).
	host, hostError := wholeTreeSaid(output, boxWholeTreeHostMarker)
	stage.host = strings.TrimSpace(host["os"])
	if hostError != nil || stage.host == "" {
		stage.say("whole tree host not read, so every reader runs in Tests: %v", hostError)
	}
	return wholeTreeBuilt{plain: sums, race: raceSums}, nil
}

// wholeTreeToolchain is child's toolchain, what its go is, which every key of a reader that starts go holds in place
// of its root's path (#zbaxvhs): the pinned digest the build checked it against, as said, or, for a go that isn't the
// pinned toolchain's root, its root digested here once a job by the same rule (folderDigest), each said with its
// seconds. One that can't be read is empty, which keys no such reader, and says so; the others are keyed as before.
func (stage *wholeTreeStage) wholeTreeToolchain(child *wholeTreeGo) string {
	if child.toolchain != "" {
		stage.say("whole tree go's toolchain %s, the pinned digest its build checked", child.toolchain[:min(12,
			len(child.toolchain))])
		return child.toolchain
	}
	digestStarted := time.Now()
	toolchain, files, toolchainError := folderDigest(child.root)
	if toolchainError != nil {
		stage.say("whole tree go's toolchain not digested, so a reader that starts go runs in Tests: %v",
			toolchainError)
		return ""
	}
	stage.say("whole tree go's toolchain digested, %d files, %s, in %s", files, toolchain[:12],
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
func (stage *wholeTreeStage) readerDirectory(reader whole_tree_readers.Reader) string {
	return filepath.Join(stage.tree, filepath.FromSlash(reader.Directory))
}

// wholeTreeValue is what reader's key holds of name, a variable its test reads, which is what the value is and never
// where it lies (#zbaxvhs): `PWD`, its directory, by keyedReaderDirectory, since the key's reader input names it from
// the tree's root; `TMPDIR` and `GOTMPDIR`, the temporary root its wrapper makes fresh for each run, by
// keyedTemporaryRoot; `PATH`, what its wrapper gives it, by the role of each directory (wholeTreePathDirectories); any
// other, the value the build of the readers found (goTool), `GOFLAGS` less any -p, which says how many
// packages go builds at once and never what (withoutPoolFlags). The real paths are the wrapper's and the read proof's
// alone. wholeTreeEnvironmentUnknown has said, before this is asked, that each is known. A reader's -race run, race
// set, has tool directories of its own, beside its -race binary.
// A gated reader's gate is 1 in its plain run, which its wrapper sets, and unset in its -race run, as in every run
// the job starts but that one (withoutWholeTreeGates).
func (stage *wholeTreeStage) wholeTreeValue(reader whole_tree_readers.Reader, name string, race bool) string {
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
		return keyedTemporaryRoot + ", " + stage.temporaryShape
	case "PATH":
		roles := []string{}
		for _, each := range stage.wholeTreePathDirectories(reader, race) {
			roles = append(roles, each.role)
		}
		return strings.Join(roles, string(os.PathListSeparator))
	case "GOROOT":
		// Its wrapper hands it none, whatever the build of the readers had.
		return ""
	}
	if stage.goTool == nil {
		return ""
	}
	if name == "GOFLAGS" {
		return withoutPoolFlags(stage.goTool.variables[name])
	}
	return stage.goTool.variables[name]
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
func (stage *wholeTreeStage) wholeTreePath(reader whole_tree_readers.Reader, race bool) string {
	directories := []string{}
	for _, each := range stage.wholeTreePathDirectories(reader, race) {
		directories = append(directories, each.directory)
	}
	return strings.Join(directories, string(os.PathListSeparator))
}

// wholeTreePathDirectories is each directory of wholeTreePath in order, with its role: go's bin as keyedGoBin, which
// holds what go's toolchain digest does, and each tool's directory by the tool it holds the one script of.
func (stage *wholeTreeStage) wholeTreePathDirectories(
	reader whole_tree_readers.Reader,
	race bool,
) []wholeTreePathDirectory {
	directories := []wholeTreePathDirectory{}
	// A reader whose -race run reads apart from the tree finds go as its witness script, among its tools, and never
	// the real go's bin.
	if reader.StartsGo != "" && stage.goTool != nil && !reader.RacedApart {
		directories = append(directories, wholeTreePathDirectory{directory: filepath.Join(stage.goTool.root, "bin"),
			role: keyedGoBin})
	}
	for _, tool := range slices.Sorted(maps.Keys(stage.wholeTreeTools(reader, race))) {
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
func (stage *wholeTreeStage) wholeTreeTools(reader whole_tree_readers.Reader, race bool) map[string]string {
	keyed := stage.keyedBinaryOf(reader, race)
	tools := map[string]string{}
	if reader.StartsGit != "" && stage.git != nil {
		script := stage.git.script(reader.GitArguments)
		if reader.RacedApart {
			script = gitHeldOutOfTree(script, resolvedPath(stage.tree))
		}
		tools[filepath.Join(keyed+wholeTreeGitName, "git")] = script
	}
	if reader.StartsCc != "" && stage.cc != nil {
		tools[filepath.Join(keyed+wholeTreeCcName, filepath.Base(stage.cc.name))] = stage.cc.script
	}
	if reader.RacedApart && reader.StartsGo != "" && stage.goTool != nil {
		tools[filepath.Join(keyed+wholeTreeGoOutsideName, "go")] = wholeTreeGoOutside(stage.tree, stage.goTool.root)
	}
	return tools
}

// writeWholeTreeChildren writes beside reader's keyed binary what its wrapper reads to run its children: its `PATH`
// (wholeTreePath), each tool script (wholeTreeTools), and for a reader that starts go, the `CGO_ENABLED` its go is held
// at. Each is set when its reader is due, since a key that needed one and had none keyed no reader. For a gated
// reader's plain run it writes its gate and the anchored run of its gated tests (wholeTreeRunnerOf), never for its
// -race run, which runs with the gate unset.
func (stage *wholeTreeStage) writeWholeTreeChildren(
	reader whole_tree_readers.Reader,
	race bool,
	verdicts string,
) error {
	keyed := stage.keyedBinaryOf(reader, race)
	if reader.Gate != "" && !race {
		if writeError := errors.Join(os.WriteFile(keyed+wholeTreeGateName, []byte(reader.Gate), 0o644),
			os.WriteFile(keyed+wholeTreeRunName, []byte(reader.GatedRun()), 0o644)); writeError != nil {
			return writeError
		}
	}
	if childPath := stage.wholeTreePath(reader, race); childPath != "" {
		if writeError := os.WriteFile(keyed+wholeTreePathName, []byte(childPath), 0o644); writeError != nil {
			return writeError
		}
	}
	if verdicts != "" {
		// The pending folder is made beside the binary, in the job's binaries folder, which each job makes empty. The
		// reader's store folder is only named: keepWholeTreeVerdicts makes it once a pass is kept, so a run that keeps
		// none writes nothing into the store, and verdict_store reads a folder that isn't there as holding no verdict.
		if writeError := errors.Join(os.MkdirAll(keyed+wholeTreeVerdictsPendingName, 0o755),
			os.WriteFile(keyed+wholeTreeVerdictsName, []byte(verdicts), 0o644)); writeError != nil {
			return writeError
		}
	}
	if reader.StartsGo != "" && stage.goTool != nil {
		if writeError := os.WriteFile(keyed+wholeTreeCgoName, []byte(stage.goTool.variables["CGO_ENABLED"]),
			0o644); writeError != nil {
			return writeError
		}
	}
	for tool, script := range stage.wholeTreeTools(reader, race) {
		if writeError := errors.Join(os.MkdirAll(filepath.Dir(tool), 0o755),
			executable_file.Write(tool, []byte(script), 0o755)); writeError != nil {
			return writeError
		}
	}
	return nil
}

// wholeTreeEnvironmentUnknown is why reader's key can't hold what its test reads of its environment, empty when it can:
// a reader that starts go, or declares a variable the wrapper doesn't set, its gate or one of wrapperVariables, needs
// the go the build of the readers said.
func (stage *wholeTreeStage) wholeTreeEnvironmentUnknown(reader whole_tree_readers.Reader) string {
	needsGo := reader.StartsGo != "" || slices.ContainsFunc(reader.Environment, func(name string) bool {
		return !slices.Contains(wrapperVariables, name) && name != reader.Gate
	})
	if needsGo && stage.goTool == nil {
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

// provePlain holds the log of each of due's plain runs, the readers that ran, to its key, from runs, what their run
// said of them: its refusals, or an error when what a proof reads of the tree can't be read. proveRaces does the same
// for due's -race runs, and is the caller's to run whatever this returned, so an error in one leaves the other's lines
// said. Each reads nothing but due, runs and the copied tree's `HEAD`. A due reader whose test passed and whose log is
// proven is kept to be recorded once the job passes (keepWholeTreePasses); one that left no log is said and never
// recorded (unloggedRefusal).
//
// A reader's plain run is held to its plain key by the plain parts' log, and its pass kept only if its test passed
// there. A gated reader's log is its keyed run's (gatedRuns.keyed), held to read the root (rootReads) too, since a gate
// that reads nothing of it lists a reader that isn't one. It keeps its pass only when each gated test passed by name in
// its keyed run (gatedTestsUnpassed), and each that didn't is refused. A reader due for its -race run is held to its
// -race key by the -race parts' log, and its pass kept only if its -race test passed.
//
// A run a red elsewhere stopped (wholeTreeEnds.stopped) proves nothing and refuses nothing, since the red is the job's
// one failure: its reader is said and keeps no pass.
func (stage *wholeTreeStage) provePlain(due []dueWholeTreeReader, runs wholeTreeRunsRead) ([]string, error) {
	listing, listError := readTreeListing(stage.tree, "HEAD")
	if listError != nil {
		return nil, fmt.Errorf("the copied tree couldn't be listed to prove the whole tree readers' reads: %w",
			listError)
	}
	refusals := []string{}
	for _, each := range due {
		if each.race {
			continue
		}
		if runs.ends.stopped(each) {
			stage.sayStopped(each)
			continue
		}
		log, failed := runs.reads[each.importPath], slices.Contains(runs.failed, each.importPath)
		if each.reader.Gate != "" {
			log = runs.gated.keyed[each.importPath]
			unpassed := gatedTestsUnpassed(each.reader, runs.gated.results[each.importPath])
			refusals = append(refusals, unpassed...)
			failed = failed || len(unpassed) > 0
			if len(log) > 0 && len(rootReads(stage.tree, each.reader.Directory, log, rootTargets(stage.tree))) == 0 {
				refusals = append(refusals, noLongerWalks(each.reader.Directory))
				failed = true
			}
		}
		reasons, proveError := stage.proveDueReader(listing, each, log, failed, runs)
		if proveError != nil {
			return nil, proveError
		}
		refusals = append(refusals, reasons...)
	}
	return refusals, nil
}

func (stage *wholeTreeStage) proveRaces(due []dueWholeTreeReader, runs wholeTreeRunsRead) ([]string, error) {
	listing, listError := readTreeListing(stage.tree, "HEAD")
	if listError != nil {
		return nil, fmt.Errorf("the copied tree couldn't be listed to prove the whole tree readers' -race reads: %w",
			listError)
	}
	refusals := []string{}
	for _, each := range due {
		if !each.race {
			continue
		}
		if runs.ends.stopped(each) {
			stage.sayStopped(each)
			continue
		}
		reasons, proveError := stage.proveDueReader(listing, each, runs.raceReads[each.importPath],
			slices.Contains(runs.raceFailed, each.importPath), runs)
		if proveError != nil {
			return nil, proveError
		}
		refusals = append(refusals, reasons...)
	}
	return refusals, nil
}

// sayStopped says on the account that a red stopped each's run, so no pass of it is kept.
func (stage *wholeTreeStage) sayStopped(each dueWholeTreeReader) {
	stage.say("whole tree %s%s was stopped at the run's first red, so no pass of it is kept", each.reader.Directory,
		raceSaid(each.race))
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
// passed, its end read as `pass` and none of its tests skipped, keeps the reader's pass for the job's end
// (keepWholeTreePasses). An empty log keeps none, and is held apart (unloggedRefusal, by runs' replays): unless a pass
// kept of the same binary proves the result go replayed, it refuses the job once the tests' verdict is green
// (wholeTreeUnprovenError).
//
// A log of a test that passed keeps no pass and refuses the job the same way when it doesn't reach its end
// (wholeTreeLogEnded), its header alone among them: what it lacks may be the read its key can't vouch for.
//
// The log opens when the tests start, so what a reader's package variables, `init` and TestMain read before
// `tests.Run()` is in no log, and no proof sees it.
//
// A run that failed is judged by the reads of its log go would read back (test_log.KeptLines), so its red names the
// failing test and not beside it each read outside the module (#kfrwbwk). It keeps no pass, so nothing rests on what
// that leaves unsaid, and a run that passes is refused each of those reads.
func (stage *wholeTreeStage) proveDueReader(listing *treeListing, each dueWholeTreeReader, log []string,
	failed bool, runs wholeTreeRunsRead) ([]string, error) {
	if len(log) == 0 {
		stage.say("whole tree %s%s left no test log, so no pass of it is kept", each.reader.Directory,
			raceSaid(each.race))
		if refusal := stage.unloggedRefusal(each, runs.replays); refusal != "" {
			stage.unproven = append(stage.unproven, refusal)
		}
		return nil, nil
	}
	judged := log
	if runs.ends.of(each) == "fail" {
		judged = test_log.KeptLines(log, stage.readerDirectory(each.reader))
	}
	binary := stage.keyedBinaryOf(each.reader, each.race)
	allowed := wholeTreeOutside{temporary: binary + wholeTreeTemporaryName, binary: binary}
	if each.reader.StartsGo != "" {
		pins, pinsError := judgedModulePins(stage.tree, listing, each.reader)
		if pinsError != nil {
			return nil, fmt.Errorf("the go.sum files %s judges couldn't be read to prove its reads: %w",
				each.reader.Directory, pinsError)
		}
		graph, graphError := readImportGraph(listing, stage.tree)
		if graphError != nil {
			return nil, fmt.Errorf("the packages %s's go reads couldn't be read to prove its reads: %w",
				each.reader.Directory, graphError)
		}
		readerReads, readsError := goChildReadsOf(each.reader, stage.tree, listing, goChildReads(graph))
		if readsError != nil {
			return nil, fmt.Errorf("what %s's go reads couldn't be read to prove its reads: %w",
				each.reader.Directory, readsError)
		}
		allowed.child, allowed.pins, allowed.childReads = stage.goTool, pins, readerReads
		if each.reader.RacedApart {
			// Its go child reads nothing of the tree (raceChildReads), so its test's own reads there are vouched only
			// as RaceJudges are.
			allowed.childReads = raceChildReads(each.reader, nil)
		}
	}
	allowed.tools = slices.Collect(maps.Keys(stage.wholeTreeTools(each.reader, each.race)))
	if each.reader.ReadsRepository != "" {
		repository, repositoryError := readWholeTreeRepository(stage.tree, listing)
		if repositoryError != nil {
			return nil, fmt.Errorf("the repository %s reads couldn't be read to prove its reads: %w",
				each.reader.Directory, repositoryError)
		}
		allowed.repository = repository
	}
	if each.verdicts != "" {
		allowed.verdicts, allowed.verdictsPending, allowed.verdictsBinary = each.verdicts, binary+
			wholeTreeVerdictsPendingName, each.binary
		stage.sayVerdictCounts(each)
	}
	outside := wholeTreeReadsOutside(stage.tree, listing, each.reader, allowed, judged)
	refusals := []string{}
	for _, read := range outside {
		refusals = append(refusals, each.reader.Directory+raceSaid(each.race)+
			" read what its key can't vouch for: "+read)
	}
	if len(outside) > 0 || failed {
		return refusals, nil
	}
	// A run nobody read to its end may have skipped a test, or not have passed.
	if end := runs.ends.of(each); end != "pass" {
		stage.say("whole tree %s%s's run was never read to a pass (its end reads %q), so no pass of it is kept",
			each.reader.Directory, raceSaid(each.race), end)
		return refusals, nil
	}
	if !wholeTreeLogEnded(log) {
		stage.say("whole tree %s%s left a test log with no end, so no pass of it is kept", each.reader.Directory,
			raceSaid(each.race))
		stage.unproven = append(stage.unproven, each.reader.Directory+raceSaid(each.race)+
			" left a test log with no end, so nothing proves it holds every read")
		return refusals, nil
	}
	// What made a test skip may be in no key, as the machine's one core isn't, so a pass kept without that test would
	// replay where it would have run.
	if skipped := runs.ends.skipped(each); len(skipped) > 0 {
		stage.say("whole tree %s%s passed with %d of its tests skipped, so no pass of it is kept: %s",
			each.reader.Directory, raceSaid(each.race), len(skipped), strings.Join(skipped, ", "))
		return refusals, nil
	}
	stage.passes = append(stage.passes, each)
	return refusals, nil
}

// keepWholeTreePasses files each proven pass in the replay store, once the job has passed, so a job that refuses
// keeps none. A record left unwritten only means the next job runs that reader, and is noted with any verdict left
// unkept (notKept). Each record kept is put to the runner's verdict-cache program too (putWholeTreePass, #treeshare),
// so no pass travels but one kept here.
func (stage *wholeTreeStage) keepWholeTreePasses() {
	store := integrateJobReplay{directory: stage.replay, by: stage.merge}
	passes := &verdictCacheSession{program: stage.verdictProgram, waits: stage.verdictWaits}
	for _, each := range stage.passes {
		said := wholeTreePassSaid(each.reader.Directory, each.race)
		if recordError := store.record(wholeTreeStep, each.key, said, each.inputs); recordError != nil {
			stage.say("whole tree %s%s passed, and its record couldn't be kept: %v", each.reader.Directory,
				raceSaid(each.race), recordError)
			stage.notKept(each, fmt.Sprintf("its record couldn't be kept: %v", recordError))
			continue
		}
		// The record is the pass; a last name left unwritten only means the next miss can't say what moved.
		if lastError := store.keepWholeTreeLast(each); lastError != nil {
			stage.say("whole tree %s%s's last pass couldn't be named: %v", each.reader.Directory, raceSaid(each.race),
				lastError)
		}
		stage.say("whole tree %s%s passed, kept at key %s", each.reader.Directory, raceSaid(each.race), each.key[:12])
		stage.keepWholeTreeVerdicts(each)
		stage.putWholeTreePass(passes, store, each.reader.Directory, each.race, each.key,
			store.recordContents(said, each.inputs))
	}
	passes.stop(stage.account, "the whole tree passes were put")
	stage.sweepVerdictStore(stage.builtBinaries, time.Now())
}

// notKept notes that what keepWholeTreePasses keeps of each's pass couldn't be kept, and why, as an outcome steward
// whole-tree says beside the pass (wholeTreeUnkept), since the runner reads its output and never its account.
func (stage *wholeTreeStage) notKept(each dueWholeTreeReader, why string) {
	stage.unkept = append(stage.unkept, wholeTreeOutcome{directory: each.reader.Directory, race: each.race,
		said: wholeTreeUnkept, why: why})
}

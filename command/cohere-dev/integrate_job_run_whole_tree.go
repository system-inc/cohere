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

	"github.com/system-inc/cohere/internal/git_tree"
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
// against the sha256 that build said and its key holds, so the binary keyed and the binary run are one file. go test's
// own binary is another, linked without debug information. It runs with no `PATH`, so a child the test starts fails
// rather than reading what no test log shows, but for a reader that starts go (wholeTreeReader.startsGo), git
// (wholeTreeReader.startsGit) or cc (wholeTreeReader.startsCc), whose `PATH` is exactly the `bin` of the go that built
// its binary and a directory of the job's own for each tool, holding that tool's one script
// (integrateJobRun.wholeTreePath), which the job writes beside it as `<binary>.path` (wholeTreePathName) and nothing
// else can. A reader that starts go runs with `CGO_ENABLED` at what its go answered under the build's whole `PATH`,
// which the job writes as `<binary>.cgo` (wholeTreeCgoName), so its go child never decides cgo's default by looking cc
// up. Its `TMPDIR` and `GOTMPDIR` are a temporary root made fresh beside the binary for the run and removed after
// (wholeTreeTemporaryName), the one root outside the tree any reader may read under (wholeTreeOutside). Every `GIT_`
// variable it inherits is unset first, `GIT_DIR`, `GIT_INDEX_FILE`, `GIT_CONFIG_COUNT` and `GIT_CONFIG_PARAMETERS`
// among them, so none steers which index a reader's git reads or what configuration it takes past the script's seal
// (#tbhxvrw). It asks for its test log where go test would have asked for one without -exec, beside go's binary, where
// testReads reads each. printf, sha256sum, cut, cat, dirname, mkdir, rm, sed and env are found on the wrapper's own
// `PATH`, go test's. The word `BINARIES` stands for the folder.
const wholeTreeWrapper = `#!/bin/sh
log="$(dirname "$1")/testlog.txt"; shift
keyed="BINARIES/$(printf '%s' "$PWD" | sha256sum | cut -c1-16).test"
want=$(cat "$keyed.sum") || { echo "cohere-dev: no keyed binary for $PWD" >&2; exit 1; }
got=$(sha256sum "$keyed" | cut -c1-64)
if [ "$got" != "$want" ]; then
  echo "cohere-dev: the keyed binary $keyed is $got, not the $want its key holds" >&2
  exit 1
fi
child=""
if [ -e "$keyed.path" ]; then child=$(cat "$keyed.path") || exit 1; fi
cgo=""
if [ -e "$keyed.cgo" ]; then cgo="CGO_ENABLED=$(cat "$keyed.cgo")" || exit 1; fi
for variable in $(env | sed -n 's/^\(GIT_[A-Za-z0-9_]*\)=.*/\1/p'); do unset "$variable"; done
temporary="$keyed.tmp"
rm -rf "$temporary" && mkdir "$temporary" || { echo "cohere-dev: no temporary root at $temporary" >&2; exit 1; }
env PATH="$child" TMPDIR="$temporary" GOTMPDIR="$temporary" ${cgo:+"$cgo"} "$keyed" -test.testlogfile="$log" "$@"
status=$?
rm -rf "$temporary"
exit "$status"
`

// wholeTreePathName, wholeTreeCgoName and wholeTreeTemporaryName are what follow a keyed binary's name for the `PATH`
// its wrapper gives a reader that starts a child, for the `CGO_ENABLED` it gives a reader that starts go, and for the
// temporary root the wrapper makes for each run (wholeTreeWrapper); wholeTreeGitName and wholeTreeCcName for the
// directories holding the one script its `PATH` finds git and cc as (integrateJobRun.wholeTreeTools).
const (
	wholeTreePathName      = ".path"
	wholeTreeCgoName       = ".cgo"
	wholeTreeTemporaryName = ".tmp"
	wholeTreeGitName       = ".git"
	wholeTreeCcName        = ".cc"
)

// keyedBinary is the path the build of the readers writes directory's keyed binary at, in binaries, and the wrapper
// finds it by: the first 16 of the sha256 of its directory, as go test's working directory names it.
func keyedBinary(binaries string, directory string) string {
	hash := sha256.Sum256([]byte(directory))
	return filepath.Join(binaries, hex.EncodeToString(hash[:])[:16]+".test")
}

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
	if why := submodulesNotClean(gitOutput, job.tree, listing); why != "" {
		job.say("whole tree readers not keyed, so each runs in Tests: %s", why)
		return packages, nil, macBoxWholeTreeLine, nil
	}
	binaries, buildError := build(slices.Sorted(maps.Keys(candidates)))
	if buildError != nil {
		job.say("whole tree readers not keyed, so each runs in Tests: their binaries didn't build: %v", buildError)
		return packages, nil, macBoxWholeTreeLine, nil
	}
	for importPath, reader := range candidates {
		if why := job.wholeTreeEnvironmentUnknown(reader); why != "" {
			job.say("whole tree %s runs in Tests: %s", reader.directory, why)
			delete(candidates, importPath)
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
	// The laid tree's repository, for the readers that read it; one that can't be read leaves repository nil, which
	// keys no such reader (wholeTreeKey).
	repository, repositoryError := readWholeTreeRepository(job.tree, listing)
	if repositoryError != nil {
		job.say("whole tree repository not read, so a reader that reads it runs in Tests: %v", repositoryError)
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
		key, inputs, keyError := wholeTreeKey(job.tree, listing, reader, func(name string) string {
			return job.wholeTreeValue(reader, name)
		}, binary, wholeTreeRunner, job.wholeTreeGo, job.wholeTreeGit, job.wholeTreeCc, repository, childReads)
		if keyError != nil {
			job.say("whole tree %s runs in Tests: %v", reader.directory, keyError)
			kept = append(kept, importPath)
			continue
		}
		job.wholeTreeTaken = append(job.wholeTreeTaken, importPath)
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
		if layError := job.layWholeTreeChildren(each.reader); layError != nil {
			return nil, nil, "", fmt.Errorf("laying %s's children: %w", each.reader.directory, layError)
		}
		job.say("whole tree %s runs apart: no pass at key %s", each.reader.directory, each.key)
	}
	return kept, due, "wholeTreeDue=" + shellQuoted(strings.Join(paths, " ")) + "; wholeTreeExec=" +
		shellQuoted(wrapper) + `; wholeTreeBuild=""`, nil
}

// submodulesNotClean is why a submodule of listing, the laid tree's `HEAD`, holds anything its commit doesn't, empty
// when none does. The superproject's status reports a submodule off its pin or with a tracked or untracked change in
// it, but never an ignored file inside it, and a reader that judges a gitlink, or starts go and so keys every gitlink,
// has each read inside that submodule vouched by its commit alone (#a7n5308, #tbhxvrw). So each submodule must be a
// repository of its own at its gitlink's commit, which judgedModulePins reads its go.sum files from, and its own
// status, its ignored files included, must say nothing. A submodule laid as files alone would answer for the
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
			"wholeTreeBuild="+shellQuoted(binaries)+"; wholeTreeVariables="+shellQuoted(strings.Join(
			wholeTreeDeclared(wholeTreeReaders), " ")))
	}
	if replaceError != nil {
		return nil, replaceError
	}
	started := time.Now()
	// The job's own environment: the script builds the readers' test binaries and runs none, so it reads no
	// toolchain of the tests' (withTestsSwiftToolchain).
	output, runError := runIntegrateJobScript(job.scratch, built,
		append([]string{job.merge, pin, ""}, importPaths...), os.Environ())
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
	// A build that says no go keys no reader that starts one, nor any variable but those the wrapper sets, and says so;
	// the others are keyed as before.
	child, goError := readWholeTreeGo(output)
	if goError != nil {
		job.say("whole tree go not read, so a reader that starts go or reads the build's variables runs in Tests: %v",
			goError)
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
	return sums, nil
}

// wrapperVariables are the variables whose value a reader's test reads from the wrapper or go test rather than from
// the environment the build saw: its directory, its temporary root and its `PATH` (wholeTreeValue).
var wrapperVariables = []string{"PWD", "TMPDIR", "GOTMPDIR", "PATH"}

// wholeTreeDeclared is every variable a reader of readers declares that the wrapper doesn't set, sorted, each once:
// what the build of the readers is asked to say the value of (boxWholeTreeGoMarker).
func wholeTreeDeclared(readers []wholeTreeReader) []string {
	declared := map[string]bool{}
	for _, reader := range readers {
		for _, name := range reader.environment {
			if !slices.Contains(wrapperVariables, name) {
				declared[name] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(declared))
}

// readerDirectory is reader's package directory in the laid tree, which go test runs its binary in and names in `PWD`.
func (job *integrateJobRun) readerDirectory(reader wholeTreeReader) string {
	return filepath.Join(job.tree, filepath.FromSlash(reader.directory))
}

// wholeTreeValue is the value reader's test reads of name: `PWD`, its directory; `TMPDIR` and `GOTMPDIR`, the temporary
// root its wrapper makes; `PATH`, what its wrapper gives it (wholeTreePath); any other, the value the build of
// the readers found (wholeTreeGo). wholeTreeEnvironmentUnknown has said, before this is asked, that each is known.
func (job *integrateJobRun) wholeTreeValue(reader wholeTreeReader, name string) string {
	switch name {
	case "PWD":
		return job.readerDirectory(reader)
	case "TMPDIR", "GOTMPDIR":
		return keyedBinary(job.wholeTreeBinaries(), job.readerDirectory(reader)) + wholeTreeTemporaryName
	case "PATH":
		return job.wholeTreePath(reader)
	}
	if job.wholeTreeGo == nil {
		return ""
	}
	return job.wholeTreeGo.variables[name]
}

// wholeTreePath is the `PATH` reader's wrapper gives its test (wholeTreeWrapper), which its key reads too: its go's
// `bin` when it starts go, then the directory of each tool script it is given (wholeTreeTools), and nothing else,
// empty when it starts no child. A reader that starts one the build of the readers said nothing of gets no key
// (wholeTreeKey), so never runs on it.
func (job *integrateJobRun) wholeTreePath(reader wholeTreeReader) string {
	directories := []string{}
	if reader.startsGo != "" && job.wholeTreeGo != nil {
		directories = append(directories, filepath.Join(job.wholeTreeGo.root, "bin"))
	}
	for _, tool := range slices.Sorted(maps.Keys(job.wholeTreeTools(reader))) {
		directories = append(directories, filepath.Dir(tool))
	}
	return strings.Join(directories, string(os.PathListSeparator))
}

// wholeTreeTools is each tool script the job writes for reader by its whole path, with its bytes: for a reader that
// starts git, git in `<binary>.git`, and for one whose go child runs cc, cc's script in `<binary>.cc`, named as `go
// env CC` answers, since that is the name go looks up. Each directory holds that one file, so its `PATH` finds that
// tool and never the real tool's neighbors: on a Mac git and cc both live in the Command Line Tools' bin, python3
// and the rest beside them.
func (job *integrateJobRun) wholeTreeTools(reader wholeTreeReader) map[string]string {
	keyed := keyedBinary(job.wholeTreeBinaries(), job.readerDirectory(reader))
	tools := map[string]string{}
	if reader.startsGit != "" && job.wholeTreeGit != nil {
		tools[filepath.Join(keyed+wholeTreeGitName, "git")] = job.wholeTreeGit.script(reader.gitArguments)
	}
	if reader.startsCc != "" && job.wholeTreeCc != nil {
		tools[filepath.Join(keyed+wholeTreeCcName, filepath.Base(job.wholeTreeCc.name))] = job.wholeTreeCc.script
	}
	return tools
}

// layWholeTreeChildren writes beside reader's keyed binary what its wrapper reads to run its children: its `PATH`
// (wholeTreePath), each tool script (wholeTreeTools), and for a reader that starts go, the `CGO_ENABLED` its go is held
// at. Each is set when its reader is due, since a key that needed one and had none keyed no reader.
func (job *integrateJobRun) layWholeTreeChildren(reader wholeTreeReader) error {
	keyed := keyedBinary(job.wholeTreeBinaries(), job.readerDirectory(reader))
	if childPath := job.wholeTreePath(reader); childPath != "" {
		if writeError := os.WriteFile(keyed+wholeTreePathName, []byte(childPath), 0o644); writeError != nil {
			return writeError
		}
	}
	if reader.startsGo != "" && job.wholeTreeGo != nil {
		if writeError := os.WriteFile(keyed+wholeTreeCgoName, []byte(job.wholeTreeGo.variables["CGO_ENABLED"]),
			0o644); writeError != nil {
			return writeError
		}
	}
	for tool, script := range job.wholeTreeTools(reader) {
		if writeError := errors.Join(os.MkdirAll(filepath.Dir(tool), 0o755), os.WriteFile(tool, []byte(script),
			0o755)); writeError != nil {
			return writeError
		}
	}
	return nil
}

// wholeTreeEnvironmentUnknown is why reader's key can't hold what its test reads of its environment, empty when it can:
// a reader that starts go, or declares a variable the wrapper doesn't set, needs the go the build of the readers said.
func (job *integrateJobRun) wholeTreeEnvironmentUnknown(reader wholeTreeReader) string {
	needsGo := reader.startsGo != "" || slices.ContainsFunc(reader.environment, func(name string) bool {
		return !slices.Contains(wrapperVariables, name)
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
		binary := keyedBinary(job.wholeTreeBinaries(), job.readerDirectory(each.reader))
		allowed := wholeTreeOutside{temporary: binary + wholeTreeTemporaryName, binary: binary}
		if each.reader.startsGo != "" {
			pins, pinsError := judgedModulePins(job.tree, listing, each.reader)
			if pinsError != nil {
				return fmt.Errorf("the go.sum files %s judges couldn't be read to prove its reads: %w",
					each.reader.directory, pinsError)
			}
			graph, graphError := readImportGraph(listing, job.tree)
			if graphError != nil {
				return fmt.Errorf("the packages %s's go reads couldn't be read to prove its reads: %w",
					each.reader.directory, graphError)
			}
			allowed.child, allowed.pins, allowed.childReads = job.wholeTreeGo, pins, goChildReads(graph)
		}
		allowed.tools = slices.Collect(maps.Keys(job.wholeTreeTools(each.reader)))
		if each.reader.readsRepository != "" {
			repository, repositoryError := readWholeTreeRepository(job.tree, listing)
			if repositoryError != nil {
				return fmt.Errorf("the repository %s reads couldn't be read to prove its reads: %w",
					each.reader.directory, repositoryError)
			}
			allowed.repository = repository
		}
		outside := wholeTreeReadsOutside(job.tree, listing, each.reader, allowed, log)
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

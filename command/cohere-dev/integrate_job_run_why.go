package main

import (
	"bytes"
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
// cache off whole. So the account reads the cause from what cohere-dev can read itself, against a record the last job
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
//   - unexplained: its binary is the last job's and nothing named moved, the case that says something not yet known.
//
// The -race run's packages are compiled under other flags and aren't explained.

// testLogHeader opens every test log, as the testing package writes it.
const testLogHeader = "# test log"

// readsChangedShown is how many changed paths a why-line names before it counts the rest.
const readsChangedShown = 5

// rerunRecordName is the record's file in rerunRecordDirectory.
const rerunRecordName = "cohere-dev-test-binaries.json"

// rerunRecord is what one integrate job leaves for the next to explain its reruns against: every test package's
// fingerprint, the paths its tests left off the stamp, and its tests' environment as the account said it.
type rerunRecord struct {
	Binaries    map[string]string `json:"binaries"`
	Moved       []string          `json:"moved"`
	Environment []string          `json:"environment"`
	// Tree is the laid tree's every path and its object (laidTreeObjects), so the next job can say which path a
	// rerun's test log names changed since, nil in a record from before it.
	Tree map[string]string `json:"tree,omitempty"`
	// Stamp is the scheme the laid tree's times were stamped by (treeStampScheme), empty in a record from before it,
	// which claims nothing about the scheme.
	Stamp string `json:"stamp,omitempty"`
}

// rerunRecordDirectory is where the record is kept between jobs, never in the laid tree: the integrate job's kept
// cache, or else the runner's shared Go cache folder, which every integrate job reads and writes in place. Empty when
// neither is set, and nothing is kept.
func (job *integrateJobRun) rerunRecordDirectory() string {
	if job.cache != "" {
		return job.cache
	}
	return runnerSharedCache()
}

// testBinaries lists each test package of packages by its fingerprint, and each package by its directory: the sha256
// of its test main's build ID and the build ID of every package that main is built from, in `go list -test -export
// -deps` of them in the gate's
// environment, after the tests, so every compile is a cache hit. A test package's key is its own import path.
func testBinaries(worktree string, packages []string, environment []string) (map[string]string, map[string]string,
	error,
) {
	command := exec.Command("go", append([]string{"list", "-e", "-test", "-export", "-deps", "-f",
		`{{.ImportPath}}{{"\t"}}{{.BuildID}}{{"\t"}}{{.Dir}}{{"\t"}}{{join .Deps "|"}}`}, packages...)...)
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
		causes = append(causes, fmt.Sprintf("the laid tree's stamp changed since the last job, from %q to %q, so the "+
			"times of the paths it reads moved", last.Stamp, treeStampScheme))
	}
	if len(changed) > 0 {
		shown := changed[:min(len(changed), readsChangedShown)]
		reads := "it reads " + strings.Join(shown, ", ")
		if rest := len(changed) - len(shown); rest > 0 {
			reads += fmt.Sprintf(" and %d more", rest)
		}
		causes = append(causes, reads+", which changed since the last job")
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

// sayWhy says, for each test package that ran rather than replayed, why it ran (rerunCause), against the record the
// last job left in rerunRecordDirectory, then leaves this job's record there for the next. Nothing it can't read stops
// the job: the account says what it couldn't read, and the tests' verdict is the tests'.
func (job *integrateJobRun) sayWhy(output []byte, packages []string, moved []string, environment []string,
	listing []string, reads map[string][]string,
) {
	plain, _, _ := bytes.Cut(output, []byte("\n"+boxRaceMarker+"\n"))
	_, _, ran := packagesCached(plain)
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
	tree, treeError := laidTreeObjects(job.repository, job.merge)
	if treeError != nil {
		job.say("why tests the laid tree's objects are unread, so no read is named: %v", treeError)
	}
	job.say("why tests %d test binaries read, %d test logs, against the record at %s (%s)", len(binaries),
		len(reads), place, integrateJobSeconds(time.Since(started)))
	for _, line := range ran {
		ranPackage, _, _ := strings.Cut(line, " ")
		changed := readsNamed(reads[ranPackage], directories[ranPackage], job.tree, last, tree)
		job.say("why tests %s: %s", ranPackage, rerunCause(ranPackage, binaries, last, environment, changed))
	}
	encoded, encodeError := json.Marshal(rerunRecord{Binaries: binaries, Moved: moved, Environment: environment,
		Tree: tree, Stamp: treeStampScheme})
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

// testReads reads every test log the go tests left in work, each package's by its import path: each work directory's
// b-folder holding testlog.txt, the test that ran there, whose importcfg.link names its main `<import path>.test`.
// Each log is its lines as the test wrote them, `open <path>`, `stat <path>`, `chdir <path>` and `getenv <name>`, after
// its `# test log` header, so a reader starts each log from the package's directory again. A -race binary's log,
// whose importcfg.link links runtime/race, is left out: the -race run's packages aren't explained (the Go Square's
// should). A package whose test replayed was never linked or run, so it left none. A work directory that isn't there
// reads as none.
func testReads(work string) (map[string][]string, error) {
	logs, globError := filepath.Glob(filepath.Join(work, "*", "b*", "testlog.txt"))
	if globError != nil {
		return nil, globError
	}
	reads := map[string][]string{}
	for _, log := range logs {
		configuration, readError := os.ReadFile(filepath.Join(filepath.Dir(log), "importcfg.link"))
		if readError != nil {
			return nil, readError
		}
		tested, raced := "", false
		for line := range strings.SplitSeq(string(configuration), "\n") {
			name, _, found := strings.Cut(strings.TrimPrefix(line, "packagefile "), "=")
			if !found || !strings.HasPrefix(line, "packagefile ") {
				continue
			}
			if name == "runtime/race" {
				raced = true
			}
			if path, isMain := strings.CutSuffix(name, ".test"); isMain && tested == "" {
				tested = path
			}
		}
		if tested == "" || raced {
			continue
		}
		contents, logError := os.ReadFile(log)
		if logError != nil {
			return nil, logError
		}
		reads[tested] = append(reads[tested], testLogHeader)
		for line := range strings.SplitSeq(string(contents), "\n") {
			if line != "" && !strings.HasPrefix(line, "#") {
				reads[tested] = append(reads[tested], line)
			}
		}
	}
	return reads, nil
}

// laidTreeObjects is every path of merge's tree, its submodules' gitlinks among them, and each one's mode, type and
// object, `100644 blob <id>`, `040000 tree <id>` or `160000 commit <id>`, read in one ls-tree, so the next job compares
// what a test read by its object, as the tree stamp times each file by its object (stampTreeTimes).
func laidTreeObjects(repository string, merge string) (map[string]string, error) {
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
// stat, its entries' names, its files' modes and blobs and each subdirectory's names. A path is the log's own, read
// from the package's directory and each chdir after it, every log starting from that directory again, and named from
// the laid tree's root; a path outside the tree, the module cache's or the system's, isn't named.
func readsChanged(log []string, directory string, root string, last map[string]string, now map[string]string) []string {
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
	before, after := directoryEntries(last), directoryEntries(now)
	working := directory
	changed, said := []string{}, map[string]bool{}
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
		relative, inTree := within(path)
		if !inTree || said[relative] {
			continue
		}
		moved := last[relative] != now[relative]
		// The root is no entry of the tree's objects, and a directory all the same.
		if relative == "." || isDirectoryObject(last[relative]) || isDirectoryObject(now[relative]) {
			moved = entryStampInput(before[relative]) != entryStampInput(after[relative])
			if kind == "open" {
				moved = !maps.Equal(entryKeys(before, before[relative]), entryKeys(after, after[relative]))
			}
		}
		if moved {
			said[relative] = true
			changed = append(changed, relative)
		}
	}
	return changed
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

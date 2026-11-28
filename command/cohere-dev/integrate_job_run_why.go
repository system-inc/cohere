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
//   - unexplained: its binary is the last job's and nothing named moved, the case that says something not yet known.
//
// The -race run's packages are compiled under other flags and aren't explained.

// rerunRecordName is the record's file in rerunRecordDirectory.
const rerunRecordName = "cohere-dev-test-binaries.json"

// rerunRecord is what one integrate job leaves for the next to explain its reruns against: every test package's
// fingerprint, the paths its tests left off the stamp, and its tests' environment as the account said it.
type rerunRecord struct {
	Binaries    map[string]string `json:"binaries"`
	Moved       []string          `json:"moved"`
	Environment []string          `json:"environment"`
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

// testBinaries lists each test package of packages by its fingerprint: the sha256 of its test main's build ID and
// the build ID of every package that main is built from, in `go list -test -export -deps` of them in the gate's
// environment, after the tests, so every compile is a cache hit. A test package's key is its own import path.
func testBinaries(worktree string, packages []string, environment []string) (map[string]string, error) {
	command := exec.Command("go", append([]string{"list", "-e", "-test", "-export", "-deps", "-f",
		`{{.ImportPath}}{{"\t"}}{{.BuildID}}{{"\t"}}{{join .Deps "|"}}`}, packages...)...)
	command.Dir, command.Env = worktree, environment
	var standardError bytes.Buffer
	command.Stderr = &standardError
	output, listError := command.Output()
	if listError != nil {
		return nil, fmt.Errorf("go list -test -export: %w: %s", listError, strings.TrimSpace(standardError.String()))
	}
	buildIds, dependencies := map[string]string{}, map[string][]string{}
	// Each line on its own, never the whole output trimmed: a package built from nothing ends its line on the tab
	// before an empty list, and trimming the output dropped the last one's.
	for line := range strings.SplitSeq(string(output), "\n") {
		fields := strings.SplitN(line, "\t", 3)
		if len(fields) != 3 {
			continue
		}
		buildIds[fields[0]] = fields[1]
		// Joined by `|`, never a space: a test variant's import path holds one, as `x [x.test]`.
		dependencies[fields[0]] = strings.FieldsFunc(fields[2], func(character rune) bool { return character == '|' })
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
	return binaries, nil
}

// rerunCause is why ran, a test package that ran rather than replayed, ran this job, against last, the record the last
// job left, nil when none was read: one line, never a guess.
func rerunCause(ran string, binaries map[string]string, last *rerunRecord, environment []string) string {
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
	listing []string,
) {
	plain, _, _ := bytes.Cut(output, []byte("\n"+boxRaceMarker+"\n"))
	_, _, ran := packagesCached(plain)
	directory := job.rerunRecordDirectory()
	if directory == "" {
		job.say("why tests not read: no kept cache and no runner's shared Go cache to keep the record in")
		return
	}
	started := time.Now()
	binaries, listError := testBinaries(job.tree, packages, listing)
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
	job.say("why tests %d test binaries read, against the record at %s (%s)", len(binaries), place,
		integrateJobSeconds(time.Since(started)))
	for _, line := range ran {
		ranPackage, _, _ := strings.Cut(line, " ")
		job.say("why tests %s: %s", ranPackage, rerunCause(ranPackage, binaries, last, environment))
	}
	encoded, encodeError := json.Marshal(rerunRecord{Binaries: binaries, Moved: moved, Environment: environment})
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

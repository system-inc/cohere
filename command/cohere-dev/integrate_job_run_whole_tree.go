package main

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

// wholeTreeStep is the replay store's step a keyed reader's pass is filed under, one folder for every reader.
const wholeTreeStep = "whole-tree"

// wholeTreeWrapperName is the file in the job's scratch that a due reader's test binary runs through (wholeTreeExec).
const wholeTreeWrapperName = "whole-tree-exec"

// wholeTreeWrapper runs a test binary go test hands it, with its arguments, under no `PATH`, and asks it for its test
// log beside it, where go test would have asked for one were it run without -exec and where testReads reads each, so
// a child the test starts fails rather than reading what no test log shows. env and dirname are found on the
// wrapper's own `PATH`, go test's.
const wholeTreeWrapper = `#!/bin/sh
binary="$1"; shift
exec env PATH= "$binary" -test.testlogfile="$(dirname "$binary")/testlog.txt" "$@"
`

// wholeTreeToolchainVariables are what a reader's test binary is built and run with that its key holds as the
// toolchain (wholeTreeKey): the go its build is, the platform, the flags and experiments, and cgo.
var wholeTreeToolchainVariables = []string{"GOVERSION", "GOROOT", "GOOS", "GOARCH", "GOFLAGS", "GOEXPERIMENT",
	"CGO_ENABLED", "GODEBUG", "GOAMD64", "GOARM64"}

// dueWholeTreeReader is a keyed reader whose key matched no pass, so it runs, with what its key read.
type dueWholeTreeReader struct {
	reader     wholeTreeReader
	importPath string
	key        string
	inputs     []string
}

// wholeTree takes the keyed whole tree readers out of packages, the gate's import paths (#zwaj870): each whose key
// matches a pass the store keeps is skipped, said on the account as unchanged since the merge that recorded it, and
// each other is due, run in a go test of its own (macBoxWholeTreeLine). It returns the packages left, the due readers,
// and the script's line naming them, the line as it was when none is due. A tree whose readers can't be keyed leaves
// every reader in packages, run as before, and says why.
func (job *integrateJobRun) wholeTree(packages []string, environment []string) ([]string, []dueWholeTreeReader,
	string, error) {
	store := integrateJobReplay{directory: job.replayDirectory(), by: job.merge}
	listing, listError := readTreeListing(job.tree, "HEAD")
	var modules map[string]string
	if listError == nil {
		modules, listError = listing.modules(job.tree)
	}
	toolchain, toolchainError := wholeTreeToolchain(job.tree, environment)
	if listError != nil || toolchainError != nil {
		job.say("whole tree readers not keyed, so each runs in Tests: %v", errors.Join(listError, toolchainError))
		return packages, nil, macBoxWholeTreeLine, nil
	}
	kept, due := []string{}, []dueWholeTreeReader{}
	for _, importPath := range packages {
		directory, ours := ourDirectory(modules, importPath)
		index := slices.IndexFunc(wholeTreeReaders, func(reader wholeTreeReader) bool {
			return reader.directory == directory
		})
		if !ours || index < 0 || !wholeTreeReaders[index].keyed {
			kept = append(kept, importPath)
			continue
		}
		reader := wholeTreeReaders[index]
		key, inputs := wholeTreeKey(listing, reader, func(name string) string {
			if name == "PWD" {
				// go test runs a package's binary in its directory, which it names in PWD.
				return filepath.Join(job.tree, filepath.FromSlash(reader.directory))
			}
			return lastValueOf(environment, name)
		}, toolchain)
		if _, by, found := store.recorded(wholeTreeStep, key); found {
			job.say("skipped %s: unchanged since %s, key %s", reader.directory, strings.TrimPrefix(by, "recorded by "),
				key[:12])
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
	if writeError := os.WriteFile(wrapper, []byte(wholeTreeWrapper), 0o755); writeError != nil {
		return nil, nil, "", fmt.Errorf("writing the whole tree readers' wrapper: %w", writeError)
	}
	paths := []string{}
	for _, each := range due {
		paths = append(paths, each.importPath)
		job.say("whole tree %s runs apart: no pass at key %s", each.reader.directory, each.key[:12])
	}
	return kept, due, "wholeTreeDue=" + shellQuoted(strings.Join(paths, " ")) + "; wholeTreeExec=" +
		shellQuoted(wrapper), nil
}

// wholeTreeToolchain is the toolchain every reader's key holds: go env's answer, under environment, for each of
// wholeTreeToolchainVariables, digested.
func wholeTreeToolchain(tree string, environment []string) (string, error) {
	command := exec.Command("go", append([]string{"env"}, wholeTreeToolchainVariables...)...)
	command.Dir, command.Env = tree, environment
	output, outputError := command.Output()
	if outputError != nil {
		return "", fmt.Errorf("go env: %w", outputError)
	}
	hash := sha256.Sum256(output)
	return hex.EncodeToString(hash[:]), nil
}

// proveWholeTree holds each due reader's test log to its key, and every test log to the list (#zwaj870), once the
// tests ran: a read its key can't vouch for refuses the job, and so does a package the list doesn't name that opened
// the root, or a keyed reader that no longer did. A due reader whose test passed and whose log is proven is kept to
// be recorded once the job passes (keepWholeTreePasses); one that left no log is said and never recorded.
func (job *integrateJobRun) proveWholeTree(due []dueWholeTreeReader, reads map[string][]string,
	failed func(importPath string) bool) error {
	listing, listError := readTreeListing(job.tree, "HEAD")
	if listError != nil {
		return fmt.Errorf("the laid tree couldn't be listed to prove the whole tree readers' reads: %w", listError)
	}
	modules, modulesError := listing.modules(job.tree)
	if modulesError != nil {
		return fmt.Errorf("the laid tree's modules couldn't be read to prove the whole tree readers' reads: %w",
			modulesError)
	}
	refusals := wholeTreeWalkersUnlisted(job.tree, reads, wholeTreeReaders, func(importPath string) (string, bool) {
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

// lastValueOf is the value environment, each `NAME=value`, gives name, the last where it names one twice, as a child
// given it reads it, and empty where it names none.
func lastValueOf(environment []string, name string) string {
	value := ""
	for _, variable := range environment {
		if variableName, variableValue, _ := strings.Cut(variable, "="); variableName == name {
			value = variableValue
		}
	}
	return value
}

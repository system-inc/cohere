package main

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"
)

// What the integrate job's account says of cohere-swift during the tests (#9b9d4x3): the Swift-judged tests take it
// from the runner's shared folder when it holds their binary's key, and build it otherwise, about 200 s, leaving each
// build in the job's layer under the name its key gives it (fillSwiftEngineLayer in internal/release/dispatch). On
// J-r3qsydr the plain run's Swift shard took 46 s and the -race run's the same three tests 236 s, so one of them built
// what the other took. The account names each binary built during the tests, the seconds into the tests it was
// finished, and whether the shared folder holds that name, so a landing says which key missed, read beside the steps'
// times for the run it fell in. A build of a key the shared folder holds is one that never looked or never matched.

// swiftEngineFolders are the runner's shared folder and the job's layer, by their variables, shared first. Either is
// empty when unset.
func swiftEngineFolders() (string, string) {
	return strings.TrimSpace(
		os.Getenv(swiftEngineSharedVariable),
	), strings.TrimSpace(os.Getenv(swiftEngineLayerVariable))
}

// swiftEngineEntries is each cohere-swift binary in folder, by name, with its modification time: every regular file
// but the sums beside them and a sum's partial write. A folder that isn't there holds none.
func swiftEngineEntries(folder string) (map[string]time.Time, error) {
	entries := map[string]time.Time{}
	if folder == "" {
		return entries, nil
	}
	listing, readError := os.ReadDir(folder)
	if errors.Is(readError, fs.ErrNotExist) {
		return entries, nil
	}
	if readError != nil {
		return nil, readError
	}
	for _, entry := range listing {
		name := entry.Name()
		if !entry.Type().IsRegular() || strings.Contains(name, ".sha256") {
			continue
		}
		information, informationError := entry.Info()
		if informationError != nil {
			return nil, informationError
		}
		entries[name] = information.ModTime()
	}
	return entries, nil
}

// swiftEngineLayerBefore is the job's layer's binaries before the tests, nil when the runner names no layer.
func (job *integrateJobRun) swiftEngineLayerBefore() map[string]time.Time {
	_, layer := swiftEngineFolders()
	if layer == "" {
		return nil
	}
	entries, entriesError := swiftEngineEntries(layer)
	if entriesError != nil {
		job.say("swift engine layer %s unread before the tests: %v", layer, entriesError)
		return nil
	}
	return entries
}

// saySwiftEngines says each cohere-swift the tests built: a binary in the layer that wasn't there before them, or one
// written again since, with the seconds after testsStarted it was finished and whether the shared folder holds its
// name. A name built twice during the tests, once by each run, is said once, at its last write: the layer keeps one
// file a name. A job whose runner names no layer says so once, and one whose tests built none says that.
func (job *integrateJobRun) saySwiftEngines(before map[string]time.Time, testsStarted time.Time) {
	shared, layer := swiftEngineFolders()
	if layer == "" {
		job.say("swift engine not read: the runner names no layer")
		return
	}
	after, afterError := swiftEngineEntries(layer)
	if afterError != nil {
		job.say("swift engine layer %s unread after the tests: %v", layer, afterError)
		return
	}
	held, heldError := swiftEngineEntries(shared)
	if heldError != nil {
		job.say("swift engine shared folder %s unread: %v", shared, heldError)
	}
	built := 0
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for name := range after {
			if !yield(name) {
				return
			}
		}
	}) {
		finished := after[name]
		if was, existed := before[name]; existed && !finished.After(was) {
			continue
		}
		built++
		_, inShared := held[name]
		holds := "the shared folder doesn't hold it"
		switch {
		case heldError != nil:
			holds = "the shared folder unread"
		case inShared:
			holds = "the shared folder holds it, so this build never looked or never matched"
		}
		job.say("swift engine built %s, finished %s into the tests, %s", name,
			integrateJobSeconds(finished.Sub(testsStarted)), holds)
	}
	if built == 0 {
		job.say("swift engine built none during the tests: each came from the shared folder or the cache")
	}
}

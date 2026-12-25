package main

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"
)

// What the integrate job's account says of cohere-swift during the self-check (#xxs53kc) and the tests (#9b9d4x3).
//
// The self-check's cohere compiles it whenever a change moved anything Swift is built from, a minute to three of that
// step, and none of its records names the wait. The Swift-judged tests take it from the runner's shared folder when it
// holds their binary's key, and build it otherwise, about 200 s. Each build is left under the name its key gives it in
// the job's layer, or with no layer in the shared folder itself, which a cache the job's kind owns reads and writes in
// place (fillSwiftEngineFolder in internal/release/dispatch). On J-r3qsydr the plain run's Swift shard took 46 s and
// the -race run's the same three tests 236 s, so one of them built what the other took.
//
// The account names each binary built during either, the seconds into it that the binary was finished, and whether the
// shared folder holds that name, so a landing says which key missed, read beside the steps' times for the run it fell
// in. A build of a key the shared folder holds is one that never looked or never matched.

// swiftEngineTests and swiftEngineSelfCheck name what a cohere-swift may be built during, as the account says it.
const (
	swiftEngineTests     = "the tests"
	swiftEngineSelfCheck = "the self-check"
)

// swiftEngineFolders are the runner's shared folder and the job's layer, by their variables, shared first. Either is
// empty when unset.
func swiftEngineFolders() (string, string) {
	return strings.TrimSpace(
		os.Getenv(swiftEngineSharedVariable),
	), strings.TrimSpace(os.Getenv(swiftEngineLayerVariable))
}

// swiftEngineEntries is each cohere-swift binary in folder, by name, as the file it is: every regular file but the sums
// beside them and a partial write, a binary's or a sum's. A folder that isn't there holds none.
func swiftEngineEntries(folder string) (map[string]fs.FileInfo, error) {
	entries := map[string]fs.FileInfo{}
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
		if !entry.Type().IsRegular() || strings.Contains(name, ".sha256") || strings.Contains(name, ".partial-") {
			continue
		}
		information, informationError := entry.Info()
		if informationError != nil {
			return nil, informationError
		}
		entries[name] = information
	}
	return entries, nil
}

// swiftEngineFilled is the folder a cohere-swift built during the job is left in (fillSwiftEngineFolder): the job's
// layer, or with none the shared folder, and empty when the runner names neither.
func swiftEngineFilled() string {
	shared, layer := swiftEngineFolders()
	if layer != "" {
		return layer
	}
	return shared
}

// swiftEngineLayerBefore is the binaries in the folder a build is left in (swiftEngineFilled) before what during names,
// the tests or the self-check, nil when the runner names no folder.
func (job *integrateJobRun) swiftEngineLayerBefore(during string) map[string]fs.FileInfo {
	filled := swiftEngineFilled()
	if filled == "" {
		return nil
	}
	entries, entriesError := swiftEngineEntries(filled)
	if entriesError != nil {
		job.say("swift engine folder %s unread before %s: %v", filled, during, entriesError)
		return nil
	}
	return entries
}

// saySwiftEngines says each cohere-swift built during what during names, the tests or the self-check: a binary in the
// folder a build is left in (swiftEngineFilled) that wasn't there before, or another file under a name that was, with
// the seconds after started it was finished and, beside a layer, whether the shared folder holds its name. The file is
// asked and never its time: a build renames a new file in (fillSwiftEngineFolder), while an engine taken from the
// folder is marked used, which moves the time of the file that was there (last_used). A name built twice, once by each
// run of the tests, is said once, at its last write: the folder keeps one file a name. A job whose runner names no
// folder says so once each, and one that built none says that.
func (job *integrateJobRun) saySwiftEngines(before map[string]fs.FileInfo, started time.Time, during string) {
	shared, layer := swiftEngineFolders()
	filled := swiftEngineFilled()
	if filled == "" {
		job.say("swift engine not read: the runner names no shared folder and no layer")
		return
	}
	after, afterError := swiftEngineEntries(filled)
	if afterError != nil {
		job.say("swift engine folder %s unread after %s: %v", filled, during, afterError)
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
		engine := after[name]
		was, existed := before[name]
		if existed && os.SameFile(was, engine) {
			continue
		}
		built++
		_, inShared := held[name]
		holds := "the shared folder doesn't hold it"
		switch {
		// With no layer the build was left in the shared folder itself: over an entry of its name there before, one
		// the build found it couldn't use, or as a name the folder didn't hold.
		case layer == "" && existed:
			holds = "written again in the shared folder, over the one there before " + during
		case layer == "":
			holds = "left in the shared folder, which held none of its name before " + during
		case heldError != nil:
			holds = "the shared folder unread"
		case inShared:
			holds = "the shared folder holds it, so this build never looked or never matched"
		}
		job.say("swift engine built %s, finished %s into %s, %s", name,
			integrateJobSeconds(engine.ModTime().Sub(started)), during, holds)
	}
	if built == 0 {
		job.say("swift engine built none during %s: each came from the shared folder or the cache", during)
	}
}

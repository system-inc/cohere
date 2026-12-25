package program

import (
	"sort"
	"strings"
	"sync"
)

// InputRecorder notes every path the compiler read or looked for on disk during a build.
//
// It exists for the run cache, and the reason it observes rather than enumerates is that every
// hand-written list of a build's inputs turned out to be missing something. The program's source files
// are the obvious inputs. Less obvious: the tsconfig's extends chain, every package.json module
// resolution consulted, and every path resolution probed and failed to find, since creating one of those
// changes what an import resolves to. An in-place edit to a package.json beside the tsconfig moves no
// directory's mtime, so a cache that only watched program files and their directories would replay a
// stale verdict over a changed resolution. Recording at the filesystem boundary sees all of them
// because it sees whatever the compiler did, not what someone remembered it does.
//
// It wraps the real disk beneath the memoizing layer, so each path reaches it about once, and beneath
// the embedded lib overlay, so the bundled lib.*.d.ts files never appear here: they are part of the
// binary, and the binary is already in the run cache's key.
type InputRecorder struct {
	mutex sync.Mutex

	// existed maps each path the build touched to whether it was there. A path seen both ways keeps
	// true: something the run read is an input that must keep its signature.
	existed map[string]bool

	// written is every path the build wrote, which is an output rather than an input: recorded as an input it
	// would change on every run, and every following check would miss while the cache looked merely cold.
	written map[string]bool

	// depended is every path whose answer depended on more than its existence: a file read, a directory
	// listed, a path statted. Every other present path was only asked whether it is there, and only that
	// can change its answer (see Inputs).
	depended map[string]bool

	// sizes is the size each directory the build listed had just before it was first listed (SizeListed).
	sizes map[string]int64
}

// NewInputRecorder returns an empty recorder.
func NewInputRecorder() *InputRecorder {
	return &InputRecorder{
		existed:  map[string]bool{},
		written:  map[string]bool{},
		depended: map[string]bool{},
		sizes:    map[string]int64{},
	}
}

func (recorder *InputRecorder) note(path string, present bool, depended bool) {
	if recorder == nil || path == "" {
		return
	}
	trimmed := withoutTrailingSlash(path)
	recorder.mutex.Lock()
	recorder.existed[trimmed] = recorder.existed[trimmed] || present
	recorder.depended[trimmed] = recorder.depended[trimmed] || depended
	recorder.mutex.Unlock()
}

// noteListing notes the size directory had just before the build listed it. The first listing's is kept: whatever a
// later one saw, the build used the first as well.
func (recorder *InputRecorder) noteListing(directory string, size int64) {
	if recorder == nil {
		return
	}
	trimmed := withoutTrailingSlash(directory)
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	if _, isNoted := recorder.sizes[trimmed]; !isNoted {
		recorder.sizes[trimmed] = size
	}
}

// SizeListed is the size directory had just before the build first listed it, and whether it did.
func (recorder *InputRecorder) SizeListed(directory string) (int64, bool) {
	if recorder == nil {
		return 0, false
	}
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	size, isListed := recorder.sizes[withoutTrailingSlash(directory)]
	return size, isListed
}

// NoteDirectory notes a directory the run found there and asked nothing more of, such as one a rule's options name.
// It does nothing on a nil recorder, which is a run that records none.
func (recorder *InputRecorder) NoteDirectory(directory string) {
	recorder.note(directory, true, false)
}

// Inputs reports what the build depended on: paths that existed, and paths it looked for and did not
// find. Anything the build itself wrote is excluded. Sorted so two recordings of one tree compare equal.
//
// probed is the present paths the build only asked whether they exist, never read, listed or statted, a
// subset of present. Module resolution asks that of every directory from the project up to the root, on its
// way to a package.json or a node_modules, and the answer can only change by the path ceasing to be there.
// See RecordRunCache, which records such a directory for its existence alone.
//
// The same tree records the same inputs on every build (#zc57tqg). Which existence probes reach the disk
// depends on which of the parallel loaders asks first: on excalidraw, six builds of one tree each recorded the
// probe of a package's directory, such as node_modules/react-dom/, only sometimes, the times module resolution
// answered a second import of the package from its own cache by a path the first did not take. Every one of them
// had a path beneath it that every build read, its package.json among them. So a probe is left out when a
// present path lies beneath it: the descendant can only be there while the directory is, so its own record
// already catches the directory going away, and the probe adds nothing a check could fail on. What remains is
// the same set whichever loader went first. A path is recorded without a trailing slash, since the resolver asks
// for some directories both ways.
func (recorder *InputRecorder) Inputs() (present []string, absent []string, probed []string) {
	recorder.mutex.Lock()
	defer recorder.mutex.Unlock()
	var existenceOnly []string
	for path, existed := range recorder.existed {
		if recorder.written[path] {
			continue
		}
		switch {
		case !existed:
			absent = append(absent, path)
		case !recorder.depended[path]:
			existenceOnly = append(existenceOnly, path)
		default:
			present = append(present, path)
		}
	}
	// Every present path, probes included, can imply a probe above it.
	everyPresent := append(append([]string{}, present...), existenceOnly...)
	sort.Strings(everyPresent)
	for _, path := range existenceOnly {
		if hasPathBeneath(everyPresent, path) {
			continue
		}
		present = append(present, path)
		probed = append(probed, path)
	}
	sort.Strings(present)
	sort.Strings(absent)
	sort.Strings(probed)
	return present, absent, probed
}

// hasPathBeneath reports whether sorted holds a path inside directory.
func hasPathBeneath(sorted []string, directory string) bool {
	prefix := directory + "/"
	if directory == "/" {
		prefix = "/"
	}
	position := sort.SearchStrings(sorted, prefix)
	return position < len(sorted) && strings.HasPrefix(sorted[position], prefix) && sorted[position] != directory
}

// withoutTrailingSlash is path with any trailing slash removed, the root excepted.
func withoutTrailingSlash(path string) string {
	trimmed := path
	for len(trimmed) > 1 && strings.HasSuffix(trimmed, "/") {
		trimmed = trimmed[:len(trimmed)-1]
	}
	return trimmed
}

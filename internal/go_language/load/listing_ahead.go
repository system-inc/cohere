package load

import (
	"path/filepath"
	"slices"
)

// listingAhead is what was fingerprinted ahead of a listing that may be kept: every folder and module file a kept
// answer of its patterns is expected to name, each read before the packages were listed (#ybe1md5). A fingerprint read
// after the listing alone would hold a file the listing never saw, and the listing would be read as current from then
// on. Behind this one, whatever moves once it is read and stays moved moves the next run's fingerprint too, so that run
// lists again.
//
// What moves and is put back by the next run doesn't, so the same is read again once the listing has ended, and only an
// answer the two agree on is kept (Fingerprints.readsAgain). What neither tells is a change made and undone between
// them, or, in a module file, while the build list was read. Two of a listing's inputs are read elsewhere: the module
// files the build list comes of are read as go env answers, before it (moduleFilesMoved), and a go.work.sum, which
// decides no version, by each ask as it is (rewritableByGo).
type listingAhead struct {
	// fingerprints hold the reads, and held the bytes they read a held file from: the run's own for the lister in
	// process, which reads the same, and the disk's, with nothing held, for go list, which reads the disk alone.
	fingerprints *Fingerprints
	held         Held

	// shared are the run's reads the listing takes a directory's entries from, nil for go list, which takes none.
	shared *SharedReads

	// roots, directories and moduleFiles are what was read: a listing that names another was not read behind all of it
	// (covers).
	roots       map[string]bool
	directories map[string]bool
	moduleFiles map[string]bool

	// ended is when the listing did, which the second reading of what it is kept under comes after (keepListing).
	ended readMoment
}

// readAhead reads what a listing of patterns under goEnvironment, through held and shared, can be expected to name,
// through fingerprints, nil for ones of its own, each file held holds from its held bytes. That is each main module,
// each module replaced by a folder and each folder a pattern names, walked whole, and the module files of each. earlier
// is what the store kept last under the same key, empty for nothing: what it names is read too, so a folder no walk
// enters, as one below testdata that a package imports, is read ahead from the second listing on (keepListing).
func readAhead(
	goEnvironment *GoEnvironment,
	patterns []string,
	earlier keptListing,
	held Held,
	shared *SharedReads,
	fingerprints *Fingerprints,
) *listingAhead {
	through := fingerprints
	if through == nil {
		through = NewFingerprints()
	}
	workspace := goEnvironment.workspace
	graph := readModuleGraph(workspace, goEnvironment.reported)
	roots := setOf([]string{workspace}, graph.mains, graph.replaced, graph.matchedDirectories(workspace, patterns),
		earlier.Roots)
	moduleFiles := setOf(graph.files, workspaceModuleFiles(workspace), earlier.ModuleFiles)
	for root := range roots {
		for _, name := range moduleFileNames {
			moduleFiles[filepath.Join(root, filepath.FromSlash(name))] = true
		}
	}
	for file := range moduleFiles {
		if !rewritableByGo(file) {
			through.moduleFile(file)
		}
	}
	// Each walk's doubt and each folder's is the fingerprint's to tell, which reads the same ones (keepListing).
	directories, _ := fingerprintedDirectories(sortedKeys(roots), earlier.Directories, through)
	readDirectories(directories, held, through)
	packagesReadAheadHooks.called(workspace)
	return &listingAhead{
		fingerprints: through,
		held:         held,
		shared:       shared,
		roots:        roots,
		directories:  setOf(directories),
		moduleFiles:  moduleFiles,
	}
}

// covers reports whether everything kept names was read ahead of the listing, and ahead of the shared reads the listing
// took. Those can be older than the fingerprints: another build of the run may have listed a folder this one reads
// ahead, and the fingerprints start over when the run writes a file, where the shared reads go on.
func (ahead *listingAhead) covers(kept keptListing) bool {
	isUnread := func(read map[string]bool) func(string) bool {
		return func(path string) bool { return !read[path] }
	}
	if slices.ContainsFunc(kept.Roots, isUnread(ahead.roots)) ||
		slices.ContainsFunc(kept.ModuleFiles, isUnread(ahead.moduleFiles)) {
		return false
	}
	directories, _ := fingerprintedDirectories(kept.Roots, kept.Directories, ahead.fingerprints)
	return !slices.ContainsFunc(directories, func(directory string) bool {
		return !ahead.directories[directory] || !ahead.fingerprints.readBefore(ahead.shared, directory)
	})
}

// setOf is every member of lists.
func setOf(lists ...[]string) map[string]bool {
	members := map[string]bool{}
	for _, list := range lists {
		for _, member := range list {
			members[member] = true
		}
	}
	return members
}

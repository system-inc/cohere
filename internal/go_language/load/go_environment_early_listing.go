package load

import "slices"

// ListEarly lists patterns with go list now, as a load under the answer would list them when its lister state failed,
// so every load of the same patterns reads what it printed and starts no go command once the heap has grown (#sktb2y8).
// A vendored workspace is such a one: `go list -m -json all` refuses under vendor mode, so every load doubts and lists
// by go list. It lists nothing when the lister state answered, since the load may then list in process, nor when
// listings, the project's store, nil for none, keeps a listing under the key the load's kept-listing read looks up
// (cachedList) and the load would read it (keepsListings): the load reads that one as it always has, and when what it
// was read from has moved lists in the load, as it always has. The commands, their environment, their guard and the
// run's account they are recorded in are the ones the load would use (listPrinted, goListPrinter), only earlier, and
// untimed: the batch runs only outside `--timing`. What the first go list printed is decoded here only to learn what
// the roots' tests import, which the second lists by name. Called after FetchListerState, it reads what the lister's
// commands printed and starts neither. A second call lists nothing.
//
// Only a run that writes nothing before its first load lists here, and such a run writes no file the listing reads at
// all, so every load of it under the answer of the same patterns would run these same go commands over the same disk
// and read the same bytes: a lint reload's too.
func (goEnvironment *GoEnvironment) ListEarly(patterns []string, listings ListingReader) {
	_, failures := goEnvironment.listerState.fetch(goEnvironment, nil)
	if listerStateDoubt(failures) == "" {
		return
	}
	if listings != nil && keepsListings(goEnvironment) {
		if _, kept := listings.KeptListing(listingKey(goEnvironment, patterns)); kept {
			return
		}
	}
	early := goEnvironment.early
	early.lock.Lock()
	defer early.lock.Unlock()
	if early.listedEarly {
		return
	}
	run := goListPrinter(goEnvironment.guard, goEnvironment.workspace, goEnvironment.fullEnvironment, nil)
	var printed []printedList
	listed, listError := listPrinted(goEnvironment.workspace, patterns, func(asked []string) ([]byte, error) {
		output, runError := run(asked)
		printed = append(printed, printedList{patterns: slices.Clone(asked), output: output, listError: runError})
		return output, runError
	})
	early.printed = printed
	// A go list that failed listed nothing to fingerprint, and is never taken (unmoved): each load runs its own and
	// fails with its own words.
	if listError == nil {
		early.reads = listingReads(goEnvironment.workspace, goEnvironment.value("GOMODCACHE"),
			goEnvironment.value("GOROOT"), listed)
		// Read right after go list printed, so a file added before the load moves it (earlyListing.unmoved). From disk,
		// with no held bytes and no fingerprints: the answer's held reader is the description's map of what it read,
		// which the early batch runs beside it filling, and only a load may read, and the run's fingerprints are made
		// only once its pipeline is. The held bytes a load reads are the disk's as the description read them, so a
		// file the description read otherwise than this reads moves the fingerprint, and the load runs its own go list.
		early.fingerprint, early.certain = listingFingerprint(early.reads.Roots, early.reads.Directories,
			early.reads.ModuleFiles, nil, nil)
	}
	early.listedEarly = true
}

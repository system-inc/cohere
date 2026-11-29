package load

import "slices"

// ListEarly lists patterns with go list now, as a load under the answer would list them when its lister state failed,
// so every load of the same patterns reads what it printed and starts no go command once the heap has grown
// (#sktb2y8). A vendored workspace is such a one: `go list -m -json all` refuses under vendor mode, so every load
// doubts and lists by go list. It lists nothing when the lister state answered, since the load may then list in
// process, nor when listings, the project's store, nil for none, keeps a listing under the key the load's kept-listing
// read looks up (cachedList): the load reads that one as it always has, and when what it was read from has moved lists
// in the load, as it always has. The commands, their environment, their guard and the run's account they are recorded
// in are the ones the load would use (listPrinted, goListPrinter), only earlier, and untimed: the batch runs only
// outside `--timing`. What the first go list printed is decoded here only to learn what the roots' tests import, which
// the second lists by name. Called after FetchListerState, it reads what the lister's commands printed and starts
// neither. A second call lists nothing.
//
// Only a run that writes nothing before its first load lists here, and such a run writes no file the listing reads at
// all, so every load of it under the answer of the same patterns would run these same go commands over the same disk
// and read the same bytes: a lint reload's too.
func (goEnvironment *GoEnvironment) ListEarly(patterns []string, listings ListingReader) {
	_, failures := goEnvironment.listerState.fetch(goEnvironment, nil)
	if listerStateDoubt(failures) == "" {
		return
	}
	if listings != nil {
		if _, kept := listings.Kept(listingKey(goEnvironment, patterns)); kept {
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
	// Ignored: the listing and its error are each load's own to decode from the bytes kept, and a failed go list is
	// kept with its failure, which each load returns as its own.
	_, _ = listPrinted(goEnvironment.workspace, patterns, func(listed []string) ([]byte, error) {
		output, listError := run(listed)
		printed = append(printed, printedList{patterns: slices.Clone(listed), output: output, listError: listError})
		return output, listError
	})
	early.printed = printed
	early.listedEarly = true
}

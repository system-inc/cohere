package load

// ReadFoldersEarly reads, into fingerprints, the run's, the folders and module files of the listing listings keeps for
// a load of patterns under the answer, which the load judges that listing by (keptListing.isCurrent). The load then
// finds each read there, or waits for the one under way, and takes the listing as decoded here (takeDecoded), so the
// run's description, which leaves most cores idle once the files are read, has them read beside it (#q6fbag4): 0.17 s
// of a 1.28 s run over cohere's root with nothing changed. It decides nothing: the load judges the listing itself.
//
// It reads nothing where no listing is kept yet. Reading here what a new one is read behind (readAhead) too leaves a
// run over an empty store level, at cohere's root and at adamic, since its cores are busy to the end.
//
// held is what the load reads a file's bytes through. The answer's lister state is fetched first, as a load's is, so
// the module files are still read only once the build list is (moduleFilesMoved).
func (goEnvironment *GoEnvironment) ReadFoldersEarly(
	patterns []string,
	listings ListingReader,
	held Held,
	fingerprints *Fingerprints,
) {
	if !keepsListings(goEnvironment) {
		return
	}
	goEnvironment.FetchListerState(nil)
	key := listingKey(goEnvironment, patterns)
	// Ignored: the load asks it again of what this read.
	_ = fingerprints.decodesEarly(key).of(key, listings).isCurrent(held, fingerprints)
}

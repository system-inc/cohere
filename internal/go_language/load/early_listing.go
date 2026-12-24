package load

import (
	"crypto/sha256"
	"slices"
	"sync"
)

// earlyListing is what go list printed under one GoEnvironment, each command's bytes or failure in the order they ran,
// made in the run's early batch before its first load (ListEarly, #6tj6hxk), for every load under the same answer and
// patterns to read in place of running go list again (answering). The bytes are kept, never a decoded listing, so each
// load decodes packages of its own, as one that ran go list does.
type earlyListing struct {
	// listedEarly is set once ListEarly has listed, under lock, which every reader takes, since extra builds load at
	// once. printed, ahead, reads, fingerprint and certain are written once, before it is set, and only read after.
	lock        sync.Mutex
	listedEarly bool
	printed     []printedList

	// fingerprints are what ahead is read through, the host's for an extra build that reads the host's build list
	// (ShareModulesOf), so a vendored workspace's builds, which each list here, read the tree once between them. ahead
	// is what was read before go list listed.
	fingerprints *Fingerprints
	ahead        *listingAhead

	// reads are what the printed listing was read from, its roots, directories and module files (listingReads), and
	// fingerprint their listingFingerprint as ahead read it, certain when all of it was read, and read ahead: a load
	// takes the bytes only when the same fingerprint read again is the same and certain (unmoved), so a file added
	// between the batch and the load is listed by the load's own go list. A go list that failed has none, and is never
	// taken.
	reads       keptListing
	fingerprint [sha256.Size]byte
	certain     bool
}

// printedList is one go list the early batch ran: over patterns, what it printed, or how it failed, as runList gave
// them.
type printedList struct {
	patterns  []string
	output    []byte
	listError error
}

// taken reports whether a listing of patterns takes what the batch's go lists printed: the batch listed the same
// patterns, and nothing its listing read has moved since (unmoved, through held and fingerprints, the load's). A
// listing of others pays for no fingerprint. A nil early, an answer a test made by hand, is never taken.
func (early *earlyListing) taken(patterns []string, held Held, fingerprints *Fingerprints) bool {
	if early == nil {
		return false
	}
	early.lock.Lock()
	listedEarly := early.listedEarly
	printed := early.printed
	early.lock.Unlock()
	return listedEarly && len(printed) > 0 && slices.Equal(printed[0].patterns, patterns) &&
		early.unmoved(held, fingerprints)
}

// answering answers each go list of a listing that takes the batch's (taken) from what the batch's printed, in order,
// as long as each asks exactly what the batch's asked, and any after by goList. The batch's second go list asked what
// its first printed's tests import, read from the same bytes, so a listing that starts from them asks the same, and
// goList answers nothing.
func (early *earlyListing) answering(goList printList) printList {
	next := 0
	return func(listed []string) ([]byte, error) {
		if next < len(early.printed) && slices.Equal(early.printed[next].patterns, listed) {
			each := early.printed[next]
			next++
			return each.output, each.listError
		}
		// Once one go list asks other than the batch's did, every one after is run, as the load would run it.
		next = len(early.printed)
		return goList(listed)
	}
}

// unmoved reports whether what the batch's listing was read from fingerprints now, read through held and fingerprints,
// the load's own, as it did before go list listed it, both reads certain (#6tj6hxk). A listing a load keeps of the
// batch's bytes is kept under what the batch read ahead of them, so whatever moved as go list ran or after is listed
// by this load's own go list, or by the next run's.
func (early *earlyListing) unmoved(held Held, fingerprints *Fingerprints) bool {
	if !early.certain {
		return false
	}
	fingerprint, certain := listingFingerprint(early.reads.Roots, early.reads.Directories, early.reads.ModuleFiles,
		held, fingerprints)
	return certain && fingerprint == early.fingerprint
}

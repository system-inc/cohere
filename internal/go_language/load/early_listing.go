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
	// once. printed, reads, fingerprint and certain are written once, before it is set, and only read after.
	lock        sync.Mutex
	listedEarly bool
	printed     []printedList

	// reads are what the printed listing was read from, its roots, directories and module files (listingReads), and
	// fingerprint their listingFingerprint, read right after go list printed, certain when all of it was read: a load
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

// answering is goList, unless the early batch listed, when it answers each go list of the listing from what the
// batch's printed, in order, as long as each asks exactly what the batch's asked and nothing the batch's listing read
// has moved since (unmoved, through held and fingerprints, the load's), and goList answers any after. The first asks
// the listing's patterns, so a listing of others runs every go list of its own. The batch's second go list asked what
// its first printed's tests import, read from the same bytes, so a listing that starts from them asks the same: goList
// answers nothing of a listing of the batch's patterns. A nil early, an answer a test made by hand, answers by goList
// alone.
func (early *earlyListing) answering(goList printList, held Held, fingerprints *Fingerprints) printList {
	if early == nil {
		return goList
	}
	early.lock.Lock()
	listedEarly := early.listedEarly
	printed := early.printed
	early.lock.Unlock()
	if !listedEarly {
		return goList
	}
	next := 0
	return func(listed []string) ([]byte, error) {
		// Read only once the first go list asks the batch's patterns, so a load of others pays for no fingerprint.
		if next == 0 && len(printed) > 0 && slices.Equal(printed[0].patterns, listed) &&
			!early.unmoved(held, fingerprints) {
			next = len(printed)
		}
		if next < len(printed) && slices.Equal(printed[next].patterns, listed) {
			each := printed[next]
			next++
			return each.output, each.listError
		}
		// Once one go list asks other than the batch's did, every one after is run, as the load would run it.
		next = len(printed)
		return goList(listed)
	}
}

// unmoved reports whether what the batch's listing was read from fingerprints now as it did right after go list
// printed it, both reads certain, read through held and fingerprints, the load's own, as storedList's keepListing reads
// it next (#6tj6hxk). A listing a load keeps is then always one whose fingerprint was read after its bytes, as one it
// listed itself is. The one window left is between go list's own read and the fingerprint right after it, the one
// every load that runs go list has: what moves there is in the fingerprint and not the bytes, and keepListing refuses
// such a listing.
func (early *earlyListing) unmoved(held Held, fingerprints *Fingerprints) bool {
	if !early.certain {
		return false
	}
	fingerprint, certain := listingFingerprint(early.reads.Roots, early.reads.Directories, early.reads.ModuleFiles,
		held, fingerprints)
	return certain && fingerprint == early.fingerprint
}

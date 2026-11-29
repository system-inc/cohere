package load

import (
	"slices"
	"sync"
)

// earlyListing is what go list printed under one GoEnvironment, each command's bytes or failure in the order they ran,
// made in the run's early batch before its first load (ListEarly, #6tj6hxk), for every load under the same answer and
// patterns to read in place of running go list again (answering). The bytes are kept, never a decoded listing, so each
// load decodes packages of its own, as one that ran go list does.
type earlyListing struct {
	// listedEarly is set once ListEarly has listed, under lock, which every reader takes, since extra builds load at
	// once. printed is written once, before it is set, and only read after.
	lock        sync.Mutex
	listedEarly bool
	printed     []printedList
}

// printedList is one go list the early batch ran: over patterns, what it printed, or how it failed, as runList gave
// them.
type printedList struct {
	patterns  []string
	output    []byte
	listError error
}

// answering is goList, unless the early batch listed, when it answers each go list of the listing from what the
// batch's printed, in order, as long as each asks exactly what the batch's asked, and goList answers any after. The
// first asks the listing's patterns, so a listing of others runs every go list of its own. The batch's second go list
// asked what its first printed's tests import, read from the same bytes, so a listing that starts from them asks the
// same: goList answers nothing of a listing of the batch's patterns. A nil early, an answer a test made by hand,
// answers by goList alone.
func (early *earlyListing) answering(goList printList) printList {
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

package main

import (
	"fmt"
	"strings"
)

// keptLinksStanding is a proof's doubt of a checkout's files (writeCheckoutIndex): standing, each symbolic link it
// found where the commit holds a file, a directory or a submodule, named from the place with what the commit holds
// there (proveKeptEntries). A link the commit tracks as a link is its own, and one at a path it doesn't track is
// untracked, which the clean removes as a link, never following it.
type keptLinksStanding struct {
	standing []string
}

// Error is the doubt as the copy says it.
func (linked keptLinksStanding) Error() string {
	return fmt.Sprintf("%d symbolic link(s) stand where the merge tracks no link: %s", len(linked.standing),
		strings.Join(firstOf(linked.standing, keptTreeDoubtsSaid), ", "))
}

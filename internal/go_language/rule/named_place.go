package rule

import (
	"go/token"

	"golang.org/x/tools/go/analysis"
)

// namedPlace is the message of each related entry NamedPlace makes, which IsNamedPlace knows it by.
const namedPlace = "cohere: the finding's message names this place"

// NamedPlace is the related entry a rule gives a diagnostic whose message names the file or the line of position, for
// each such position that may be in another package, as a struct field embedded from one is. A finding is kept with its
// package and handed on while nothing the package can read of another moved, and where a declaration stands is nothing
// it reads, so a message that says where must say so here, or it is handed on naming a line that moved or a file the
// build being checked doesn't compile (#ep64eg1). Nobody is shown it.
func NamedPlace(position token.Pos) analysis.RelatedInformation {
	return analysis.RelatedInformation{Pos: position, End: position, Message: namedPlace}
}

// IsNamedPlace reports whether related is one of NamedPlace's.
func IsNamedPlace(related analysis.RelatedInformation) bool {
	return related.Message == namedPlace
}

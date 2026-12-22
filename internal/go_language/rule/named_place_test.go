package rule

import (
	"testing"

	"golang.org/x/tools/go/analysis"
)

// The place a message names is told from any other a finding relates, which its message says nothing of: only the first
// keeps the finding's package from being shared.
func TestOnlyANamedPlaceIsOne(test *testing.T) {
	test.Parallel()
	if named := NamedPlace(7); named.Pos != 7 || !IsNamedPlace(named) {
		test.Errorf("the place named at 7 is %+v, and known for one: %t", named, IsNamedPlace(named))
	}
	if IsNamedPlace(analysis.RelatedInformation{Pos: 7, Message: "the value is nil here"}) {
		test.Error("a place a finding relates in its own words is taken for one its message names")
	}
}

package driver

import (
	"slices"
	"testing"

	"github.com/system-inc/cohere/internal/edit"
	"github.com/system-inc/cohere/internal/settings"
)

// With every rule that landed in a file left out, the file is asked for with no rule's fixes at all, never by those
// rules' names: a rule that only proposes once theirs are gone would land in it, and an error it left would be taken
// for one no fix leaves. With one still in, the ones left out are named, those held already among them.
func TestAFileWithoutAnyLandingFixIsPlain(test *testing.T) {
	test.Parallel()
	applied := []edit.Proposal{
		{RuleName: "first"}, {RuleName: "second"}, {RuleName: "first"}, {RuleName: settings.UnusedDisable},
	}
	file := &guardedFile{
		made:  edit.SettledFile{Result: edit.FileResult{Applied: applied}},
		holds: []*typeHold{{rules: []string{"held"}}},
	}
	if landing := file.landing(); !slices.Equal(landing, []string{"first", "second"}) {
		test.Errorf("the rules that landed are %v, want first and second", landing)
	}
	if variant := file.without([]string{"second", "first"}); !variant.plain {
		test.Errorf("with every landing rule left out the file is asked for without %v, want it plain", variant.leftOut)
	}
	variant := file.without([]string{"second"})
	if variant.plain || !slices.Equal(variant.leftOut, []string{"held", "second"}) {
		test.Errorf("with one rule left out the file is asked for without %v, plain %t, want held and second",
			variant.leftOut, variant.plain)
	}
	if variant := file.without(nil); variant.plain || !slices.Equal(variant.leftOut, []string{"held"}) {
		test.Errorf("with nothing left out the file is asked for without %v, plain %t, want held alone",
			variant.leftOut, variant.plain)
	}
	file.whole = true
	if variant := file.without(nil); !variant.plain {
		test.Errorf("a file held whole is asked for without %v, want it plain", variant.leftOut)
	}
}

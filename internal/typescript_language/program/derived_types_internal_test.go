package program

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A derived rule rests on shapes when it says so and never otherwise: one that states nothing is keyed on contents, as
// one that states contents is, so a claim nobody made can't replay a finding over a comment the rule reads.
func TestADerivedRuleRestsOnShapesOnlyWhenItSaysSo(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		traits rule.Traits
		want   derivedTypes
	}{
		"reads no types": {rule.Traits{TypeReach: rule.TypeReachShapes}, derivedReadsNoTypes},
		"on shapes": {
			rule.Traits{NeedsTypeChecker: true, TypeReach: rule.TypeReachShapes}, derivedReadsShapes,
		},
		"on contents": {
			rule.Traits{NeedsTypeChecker: true, TypeReach: rule.TypeReachContents}, derivedReadsContents,
		},
		"says nothing": {rule.Traits{NeedsTypeChecker: true}, derivedReadsContents},
		"reads how imports resolve and says nothing": {
			rule.Traits{ProgramReads: rule.ReadsModuleResolution}, derivedReadsContents,
		},
	} {
		if got := derivedTypesOf(rule.Entry{Traits: row.traits}); got != row.want {
			test.Errorf("a rule that %s rests on %d, want %d", name, got, row.want)
		}
	}
}

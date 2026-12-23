package registry

import (
	"testing"

	"github.com/system-inc/cohere/internal/text"
	hir "github.com/system-inc/cohere/internal/typescript_language/ecmascript/high_level_intermediate_representation"
	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// Every rule that reads types says what its cached findings rest on (rule.Rule.TypeReach): the shapes of the files its
// file imports, or their contents with what it reads there that a shape leaves out. One that said nothing was keyed on
// contents without a word, and four of those that landed in one evening made one edit cost half again what it had
// (#b9t0ryq).
func TestEveryTypeAwareRuleStatesItsReach(test *testing.T) {
	test.Parallel()
	typeAware := 0
	for _, entry := range All() {
		if readsTypes(entry.Traits) {
			typeAware++
		}
		if refusal := reachRefusal(entry.Traits); refusal != "" {
			test.Errorf("rule %q %s", entry.Name, refusal)
		}
	}
	if typeAware == 0 {
		test.Fatal("no registered rule reads types, so this held nothing")
	}
}

// The React Compiler's verdict asks each default-on validator rule about the function, so a rule on shapes that asks
// for a verdict rests on what every one of them reads. The guard on shapes scans each of them as a rule of its own, and
// takes it from here that they all rest on shapes.
func TestEveryCompilationValidatorRestsOnShapes(test *testing.T) {
	test.Parallel()
	reaches := map[string]rule.TypeReach{}
	for _, entry := range All() {
		if entry.NeedsTypeChecker {
			reaches[entry.Name] = entry.TypeReach
		}
	}
	validators := hir.CompilationValidators()
	if len(validators) == 0 {
		test.Fatal("the verdict asks no validator, so this held nothing")
	}
	for _, validator := range validators {
		if reach, readsTypes := reaches[validator.Rule]; readsTypes && reach != rule.TypeReachShapes {
			test.Errorf("%s answers the React Compiler's verdict and rests on %q, so the rules that ask for a verdict "+
				"can't rest on shapes", validator.Rule, reach)
		}
	}
}

// The check refuses a type-aware rule that says nothing, one on contents with no reason, and a reason where none is
// asked for, and passes the rest.
func TestAReachIsRefusedUntilItIsStated(test *testing.T) {
	test.Parallel()
	for name, row := range map[string]struct {
		traits    rule.Traits
		isRefused bool
	}{
		"a type-aware rule that says nothing": {rule.Traits{NeedsTypeChecker: true}, true},
		"one that reads how imports resolve and says nothing": {
			rule.Traits{ProgramReads: rule.ReadsModuleResolution}, true,
		},
		"on contents with no reason": {
			rule.Traits{NeedsTypeChecker: true, TypeReach: rule.TypeReachContents}, true,
		},
		"on contents with a blank reason": {
			rule.Traits{NeedsTypeChecker: true, TypeReach: rule.TypeReachContents, TypeReachReason: " "}, true,
		},
		"a reach nobody declared": {rule.Traits{NeedsTypeChecker: true, TypeReach: "Shape"}, true},
		"a rule that reads no types and states a reach nobody declared": {rule.Traits{TypeReach: "Shape"}, true},
		"on contents and why": {
			rule.Traits{NeedsTypeChecker: true, TypeReach: rule.TypeReachContents, TypeReachReason: "text"}, false,
		},
		"on shapes": {rule.Traits{NeedsTypeChecker: true, TypeReach: rule.TypeReachShapes}, false},
		"on shapes with a reason for contents": {
			rule.Traits{NeedsTypeChecker: true, TypeReach: rule.TypeReachShapes, TypeReachReason: "reads text"}, true,
		},
		"a rule that reads no types": {rule.Traits{}, false},
	} {
		if refusal := reachRefusal(row.traits); (refusal != "") != row.isRefused {
			test.Errorf("%s: refused with %q, want refused %t", name, refusal, row.isRefused)
		}
	}
}

// readsTypes is whether a rule's findings can move with a file its file imports, as the findings cache asks it
// (program.CacheClasses).
func readsTypes(traits rule.Traits) bool {
	return traits.NeedsTypeChecker || traits.ProgramReads&rule.ReadsModuleResolution != 0
}

// reachRefusal is what is wrong with how a rule states its reach, empty when nothing is.
func reachRefusal(traits rule.Traits) string {
	switch {
	case traits.TypeReach != rule.TypeReachUnstated && traits.TypeReach != rule.TypeReachContents &&
		traits.TypeReach != rule.TypeReachShapes:
		return "states a TypeReach nothing knows, `" + string(traits.TypeReach) + "`, which the cache reads as " +
			"contents; write rule.TypeReachShapes or rule.TypeReachContents"
	case readsTypes(traits) && traits.TypeReach == rule.TypeReachUnstated:
		return "reads types and doesn't say what its cached findings rest on, so an edit runs it again on every file " +
			"that imports the edited one; add `TypeReach: rule.TypeReachShapes` and a row in shapesClaimRows, or " +
			"`TypeReach: rule.TypeReachContents` with what it reads of another file that a shape leaves out in " +
			"TypeReachReason"
	case traits.TypeReach == rule.TypeReachContents && text.TrimWhitespace(traits.TypeReachReason) == "":
		return "rests on contents and doesn't say why; name what it reads of another file that a shape leaves out, a " +
			"comment, its text or a place in it, in TypeReachReason, or claim rule.TypeReachShapes"
	case traits.TypeReach != rule.TypeReachContents && traits.TypeReachReason != "":
		return "gives a reason for resting on contents and doesn't rest on them; take TypeReachReason out"
	}
	return ""
}

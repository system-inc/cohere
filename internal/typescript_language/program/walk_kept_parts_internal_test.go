package program

import (
	"crypto/sha256"
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule"
)

// A rule that arrives under a second value of its options, as in a folder with settings of its own, is handed no parts
// there. A file's part is kept under one value, and one read under the other would be another rule's.
func TestARuleKeepsPartsUnderOneValueOfItsOptions(test *testing.T) {
	test.Parallel()
	type options struct{ Depth int }
	subject := rule.Rule[options]{
		Name: "test/kept",
		AnswerKept: func(rule.Context, rule.Given[options], []byte) ([sha256.Size]byte, bool) {
			return [sha256.Size]byte{}, false
		},
	}
	parts := &walkKeptParts{
		reuse: &FindingsReuse{loadParts: func() *KeptPartsSection { return nil }},
		rules: map[string]*keptRuleParts{},
	}
	first := rule.Bind(subject, rule.Configured(options{Depth: 1}))
	second := rule.Bind(subject, rule.Configured(options{Depth: 2}))
	if parts.of(first, "1") == nil || parts.handed(first) == nil {
		test.Error("the rule has no parts under its first options")
	}
	if parts.of(second, "2") != nil || parts.handed(second) != nil {
		test.Error("the rule has parts under its second options, which were kept for its first")
	}
	if again := rule.Bind(subject, rule.Configured(options{Depth: 1})); parts.of(again, "1") != parts.of(first, "1") {
		test.Error("the rule bound again under its first options has parts of its own")
	}
}

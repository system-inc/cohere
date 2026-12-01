package tailwind

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// classFindingCase is one literal and the source text each of a rule's findings in it covers, in the
// order they are reported.
//
// The cases were measured on upstream 4.11.0 under ESLint with typescript-eslint's parser, Tailwind
// 4.3.3 and the public theme as the entry point: lintClasses reports each class at its own range, so a
// covered text is the class. A literal whose source is not its decoded value is the one place this
// differs on purpose. Upstream reads the raw source and splits `"px-2\u0020flex-shrink-0"` as the one
// class `px-2\u0020flex-shrink-0`, where cohere decodes it to two; the decoded classes have no source
// ranges of their own, so the finding covers the literal's whole content.
type classFindingCase struct {
	name    string
	source  string
	covered []string
}

// expectFindingsCover fails unless the findings, in order, cover exactly the texts given.
func expectFindingsCover(test *testing.T, result rule_testing.Result, covered []string) {
	test.Helper()
	text := result.SourceFile.Text()
	got := make([]string, 0, len(result.Diagnostics))
	for _, diagnostic := range result.Diagnostics {
		got = append(got, text[diagnostic.Range.Pos():diagnostic.Range.End()])
	}
	if len(got) != len(covered) {
		test.Fatalf("findings cover %q, want %q", got, covered)
	}
	for index := range got {
		if got[index] != covered[index] {
			test.Errorf("finding %d covers %q, want %q", index, got[index], covered[index])
		}
	}
}

package nexus

import (
	"testing"

	"github.com/system-inc/cohere/internal/typescript_language/rule_testing"
)

// The shapes the rule's doc recommends pass, so the doc stays true (#9sr12gh): a rethrow of the binding after an
// opener, which is the rethrow on every path, and a cleanup that must run before anything goes on up, a bug among
// them, written as a catch that rethrows nested inside a boundary that opens with the bug check. The twin of each
// that hands nothing on, an opener followed by a cleanup alone, still reports, so the silence is the shape's.
func TestCorrectnessRequireNarrowCatchAllowsTheDocumentedShapes(test *testing.T) {
	test.Parallel()
	nestedCleanup := narrowCatchNexusImport + narrowCatchWorldImport + `
export function save(order: string): void {
    try {
        try {
            write(order);
        }
        catch(error) {
            cleanup();
            throw error;
        }
    }
    catch(error) {
        rethrowIfBug(error);
        throw new HttpError(error);
    }
}
`
	for _, testCase := range []struct {
		name     string
		source   string
		reported bool
	}{
		{"an opener, then a rethrow of the binding", narrowCatchNexusImport + narrowCatchLoad("error",
			"rethrowIfBug(error);\nthrow error;\n"), false},
		{"control, an opener, then a cleanup alone", narrowCatchNexusImport + narrowCatchLoad("error",
			"rethrowIfBug(error);\ncleanup();\nreturn undefined;\n"), true},
		{"a cleanup that rethrows, nested inside a boundary", nestedCleanup, false},
	} {
		test.Run(testCase.name, func(test *testing.T) {
			test.Parallel()
			result := runNarrowCatch(test, narrowCatchFiles(testCase.source, nil), narrowCatchSubject)
			if testCase.reported {
				rule_testing.ExpectFindings(test, result, "catchTakesAll")
				return
			}
			rule_testing.ExpectClean(test, result)
		})
	}
}
